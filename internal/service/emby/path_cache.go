package emby

import (
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sync/singleflight"
)

const (
	embyPathCacheTTL = 10 * time.Minute

	// embyPathCacheMaxNum Emby Path 缓存最大条数, 超出后触发一次过期清理
	embyPathCacheMaxNum = 16384
)

type embyPathCacheEntry struct {
	path    string
	expired int64
}

var (
	embyPathCache      sync.Map
	embyPathCacheCount atomic.Int64
	// embyPathSF 合并同一 key 的并发回源请求, 避免冷启动时对 PlaybackInfo 的请求风暴
	embyPathSF singleflight.Group
)

func embyPathCacheKey(itemInfo ItemInfo) string {
	return itemInfo.Id + "|" + itemInfo.MsInfo.OriginId + "|" + itemInfo.ApiKey
}

// getEmbyFileLocalPathCached 带缓存地获取 Emby 媒体 Path，减少高并发下对 PlaybackInfo 的重复请求
func getEmbyFileLocalPathCached(itemInfo ItemInfo) (string, error) {
	key := embyPathCacheKey(itemInfo)
	if v, ok := embyPathCache.Load(key); ok {
		entry := v.(embyPathCacheEntry)
		if time.Now().UnixMilli() < entry.expired {
			return entry.path, nil
		}
		if _, loaded := embyPathCache.LoadAndDelete(key); loaded {
			embyPathCacheCount.Add(-1)
		}
	}

	// 使用 singleflight 合并同 key 的并发请求, 只有一个 goroutine 真正回源
	v, err, _ := embyPathSF.Do(key, func() (any, error) {
		// 双重检查: 可能在等待期间已被其它请求填充
		if cv, ok := embyPathCache.Load(key); ok {
			entry := cv.(embyPathCacheEntry)
			if time.Now().UnixMilli() < entry.expired {
				return entry.path, nil
			}
		}

		path, err := getEmbyFileLocalPath(itemInfo)
		if err != nil {
			return "", err
		}

		if _, loaded := embyPathCache.LoadOrStore(key, embyPathCacheEntry{
			path:    path,
			expired: time.Now().Add(embyPathCacheTTL).UnixMilli(),
		}); !loaded {
			embyPathCacheCount.Add(1)
			trimEmbyPathCacheIfNeeded()
		} else {
			embyPathCache.Store(key, embyPathCacheEntry{
				path:    path,
				expired: time.Now().Add(embyPathCacheTTL).UnixMilli(),
			})
		}
		return path, nil
	})
	if err != nil {
		return "", err
	}
	return v.(string), nil
}

// trimEmbyPathCacheIfNeeded 当缓存条数超过上限时, 清理掉已过期的条目
func trimEmbyPathCacheIfNeeded() {
	if embyPathCacheCount.Load() <= embyPathCacheMaxNum {
		return
	}
	now := time.Now().UnixMilli()
	embyPathCache.Range(func(key, value any) bool {
		entry := value.(embyPathCacheEntry)
		if now >= entry.expired {
			if _, loaded := embyPathCache.LoadAndDelete(key); loaded {
				embyPathCacheCount.Add(-1)
			}
		}
		return true
	})
}
