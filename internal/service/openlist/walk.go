package openlist

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"

	"github.com/AmbitiousJun/go-emby2openlist/v2/internal/util/logs"
)

// ErrWalkEOF 标记分页遍历结束
var ErrWalkEOF = errors.New("walk EOF")

// Walker 分页遍历接口
type Walker[T any] struct {

	// curPage 当前页
	curPage int

	// Next 获取下一页数据
	Next func() (T, error)
}

// walkWaiter 用于当客户端需要请求 openlist 时, 暂时阻塞所有 walk 操作
var (
	walkWaiterMu = sync.Mutex{}
	walkWaiter   = sync.NewCond(&walkWaiterMu)
)

// waitForMainComplete 阻塞等待代理/客户端优先请求降到繁忙阈值以下
func waitForMainComplete() {
	if !ProxyBusy() {
		return
	}
	logs.Info("优先处理代理请求, openlist 目录树 walk 暂停...")
	_ = WaitProxyBelowBusy(context.Background())
	logs.Info("openlist 目录树 walk 继续运行")
}

// FetchFsList 请求 openlist "/api/fs/list" 接口, 支持分页
//
// 传入 path 与接口的 path 作用一致
func WalkFsList(path string, perPage int, refresh bool) *Walker[FsList] {
	w := Walker[FsList]{curPage: 1}

	w.Next = func() (FsList, error) {
		if w.curPage < 1 {
			return FsList{}, ErrWalkEOF
		}
		waitForMainComplete()

		var res FsList
		err := Fetch("/api/fs/list", http.MethodPost, nil, map[string]any{
			"refresh":  refresh,
			"password": "",
			"path":     path,
			"page":     w.curPage,
			"per_page": perPage,
		}, &res, true)
		if err != nil {
			return FsList{}, fmt.Errorf("FsList 请求失败: %w", err)
		}
		w.curPage++

		if len(res.Content) == 0 {
			w.curPage = -1
			return FsList{}, ErrWalkEOF
		}

		return res, nil
	}

	return &w
}
