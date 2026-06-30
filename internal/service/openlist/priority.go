package openlist

import (
	"context"
	"sync/atomic"
	"time"
)

const (
	// DefaultIdleBeforeSync 目录树同步前需连续「相对空闲」的默认时长
	DefaultIdleBeforeSync = 5 * time.Second

	idlePollInterval = 200 * time.Millisecond

	// ProxyBusyThreshold 客户端 openlist API (fs/list|get|other) 并发达到该阈值时,
	// 目录树 walk/同步让路; 静态资源回源、PlaybackInfo 等 HTTP 请求不计入
	ProxyBusyThreshold = 3
)

// proxyActiveCount 进行中的客户端 openlist API 请求数 (fs/list / fs/get / fs/other)
var proxyActiveCount int32

// AcquireProxy 标记一次客户端 openlist API 请求开始 (由 FetchFsList/Get/Other 调用)
func AcquireProxy() {
	atomic.AddInt32(&proxyActiveCount, 1)
}

// ReleaseProxy 标记一次客户端 openlist API 请求结束
func ReleaseProxy() {
	for {
		cur := atomic.LoadInt32(&proxyActiveCount)
		if cur <= 0 {
			return
		}
		if atomic.CompareAndSwapInt32(&proxyActiveCount, cur, cur-1) {
			if cur-1 == 0 {
				walkWaiterMu.Lock()
				walkWaiter.Broadcast()
				walkWaiterMu.Unlock()
			}
			return
		}
	}
}

// ProxyActive 当前是否存在进行中的优先请求
func ProxyActive() bool {
	return atomic.LoadInt32(&proxyActiveCount) > 0
}

// ProxyBusy 当前活跃优先请求数是否达到繁忙阈值 (相对空闲判定)
func ProxyBusy() bool {
	return atomic.LoadInt32(&proxyActiveCount) >= ProxyBusyThreshold
}

// WaitProxyBelowBusy 阻塞直到活跃优先请求数低于繁忙阈值
func WaitProxyBelowBusy(ctx context.Context) error {
	for ProxyBusy() {
		if err := ctx.Err(); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(idlePollInterval):
		}
	}
	return nil
}

// WaitRelativeIdleFor 等待连续 idleDuration 时间内活跃请求数持续低于繁忙阈值
//
// 与 WaitIdleFor 的区别在于: 这里只要求「相对空闲」(低于阈值), 而非完全空闲,
// 从而在持续有零星代理请求的服务器上, 目录树同步仍能推进
func WaitRelativeIdleFor(ctx context.Context, idleDuration time.Duration) error {
	if idleDuration <= 0 {
		idleDuration = DefaultIdleBeforeSync
	}
	var quietUntil time.Time
	for {
		if ProxyBusy() {
			quietUntil = time.Time{}
			if err := WaitProxyBelowBusy(ctx); err != nil {
				return err
			}
			continue
		}
		if quietUntil.IsZero() {
			quietUntil = time.Now().Add(idleDuration)
		}
		if !time.Now().Before(quietUntil) {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(idlePollInterval):
		}
	}
}

// WaitProxyIdle 阻塞直到当前没有进行中的优先请求
func WaitProxyIdle(ctx context.Context) error {
	for ProxyActive() {
		if err := ctx.Err(); err != nil {
			return err
		}
		waitForProxyRelease(ctx)
	}
	return nil
}

// WaitIdleFor 等待连续 idleDuration 时间内无优先请求
func WaitIdleFor(ctx context.Context, idleDuration time.Duration) error {
	if idleDuration <= 0 {
		idleDuration = DefaultIdleBeforeSync
	}
	var quietUntil time.Time
	for {
		if ProxyActive() {
			quietUntil = time.Time{}
			if err := WaitProxyIdle(ctx); err != nil {
				return err
			}
			continue
		}
		if quietUntil.IsZero() {
			quietUntil = time.Now().Add(idleDuration)
		}
		if !time.Now().Before(quietUntil) {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(idlePollInterval):
		}
	}
}

func waitForProxyRelease(ctx context.Context) {
	for ProxyActive() {
		if err := ctx.Err(); err != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(idlePollInterval):
		}
	}
}
