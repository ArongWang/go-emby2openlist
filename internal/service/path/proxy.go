package path

import (
	"github.com/AmbitiousJun/go-emby2openlist/v2/internal/config"
	"github.com/AmbitiousJun/go-emby2openlist/v2/internal/util/urls"
)

// NeedsOpenlistProxy 判断媒体路径是否需要走 openlist 直链代理
//
// 本地媒体、远程 strm、以及不在 mount-path / emby2openlist 映射范围内的路径返回 false,
// 交还 Emby 原逻辑处理
func NeedsOpenlistProxy(embyPath string) bool {
	embyPath = urls.Unescape(embyPath)
	embyPath = urls.TransferSlash(embyPath)

	if config.C.Emby.IsLocalMediaPath(embyPath) {
		return false
	}
	if urls.IsRemote(embyPath) {
		return false
	}
	return config.C.Path.MatchesOpenlistProxy(embyPath)
}
