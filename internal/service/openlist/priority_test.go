package openlist_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/AmbitiousJun/go-emby2openlist/v2/internal/service/openlist"
)

func TestWaitIdleFor(t *testing.T) {
	openlist.AcquireProxy()
	go func() {
		time.Sleep(200 * time.Millisecond)
		openlist.ReleaseProxy()
	}()

	start := time.Now()
	err := openlist.WaitIdleFor(context.Background(), 100*time.Millisecond)
	if err != nil {
		t.Fatalf("WaitIdleFor() error = %v", err)
	}
	if elapsed := time.Since(start); elapsed < 300*time.Millisecond {
		t.Fatalf("WaitIdleFor() finished too early: %v", elapsed)
	}
}

func TestProxyBusyThreshold(t *testing.T) {
	if openlist.ProxyBusy() {
		t.Fatalf("初始状态不应繁忙")
	}

	// 占用到阈值以下, 视为相对空闲
	for i := 0; i < openlist.ProxyBusyThreshold-1; i++ {
		openlist.AcquireProxy()
	}
	if openlist.ProxyBusy() {
		t.Fatalf("活跃数 %d 低于阈值 %d, 不应判定为繁忙", openlist.ProxyBusyThreshold-1, openlist.ProxyBusyThreshold)
	}

	// 达到阈值, 判定为繁忙
	openlist.AcquireProxy()
	if !openlist.ProxyBusy() {
		t.Fatalf("活跃数达到阈值 %d, 应判定为繁忙", openlist.ProxyBusyThreshold)
	}

	// 释放后恢复
	for i := 0; i < openlist.ProxyBusyThreshold; i++ {
		openlist.ReleaseProxy()
	}
	if openlist.ProxyBusy() {
		t.Fatalf("全部释放后不应繁忙")
	}
}

func TestWaitRelativeIdleForBelowThreshold(t *testing.T) {
	// 活跃数低于阈值即视为相对空闲, 等待满一个窗口后返回
	for i := 0; i < openlist.ProxyBusyThreshold-1; i++ {
		openlist.AcquireProxy()
	}
	defer func() {
		for i := 0; i < openlist.ProxyBusyThreshold-1; i++ {
			openlist.ReleaseProxy()
		}
	}()

	start := time.Now()
	if err := openlist.WaitRelativeIdleFor(context.Background(), 100*time.Millisecond); err != nil {
		t.Fatalf("WaitRelativeIdleFor() error = %v", err)
	}
	if elapsed := time.Since(start); elapsed < 100*time.Millisecond {
		t.Fatalf("WaitRelativeIdleFor() 过早返回: %v", elapsed)
	}
}

func TestWaitRelativeIdleForWaitsWhenBusy(t *testing.T) {
	// 占用到阈值 (繁忙)
	for i := 0; i < openlist.ProxyBusyThreshold; i++ {
		openlist.AcquireProxy()
	}

	// 200ms 后释放一个, 降到阈值以下
	go func() {
		time.Sleep(200 * time.Millisecond)
		openlist.ReleaseProxy()
	}()
	defer func() {
		for i := 0; i < openlist.ProxyBusyThreshold-1; i++ {
			openlist.ReleaseProxy()
		}
	}()

	start := time.Now()
	if err := openlist.WaitRelativeIdleFor(context.Background(), 100*time.Millisecond); err != nil {
		t.Fatalf("WaitRelativeIdleFor() error = %v", err)
	}
	// 至少等待 繁忙清除(200ms) + 空闲窗口(100ms)
	if elapsed := time.Since(start); elapsed < 300*time.Millisecond {
		t.Fatalf("WaitRelativeIdleFor() 在繁忙期间过早返回: %v", elapsed)
	}
}

func TestWaitProxyIdleConcurrent(t *testing.T) {
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		openlist.AcquireProxy()
		time.Sleep(100 * time.Millisecond)
		openlist.ReleaseProxy()
	}()

	if err := openlist.WaitProxyIdle(context.Background()); err != nil {
		t.Fatalf("WaitProxyIdle() error = %v", err)
	}
	wg.Wait()
}
