package cache

import (
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// MaxRedirectCacheNum 跳转直链缓存最大条数
	MaxRedirectCacheNum = 16384
)

// redirectEntry 302 跳转直链轻量缓存项（仅保存 Location，不占用 body 配额）
type redirectEntry struct {
	code     int
	location string
	expired  int64
	cacheKey string
}

var (
	redirectCache      sync.Map
	redirectCacheCount atomic.Int64
)

// getRedirectCache 获取跳转直链缓存
func getRedirectCache(cacheKey string) (*redirectEntry, bool) {
	if cacheKey == "" {
		return nil, false
	}
	v, ok := redirectCache.Load(cacheKey)
	if !ok {
		return nil, false
	}
	entry := v.(*redirectEntry)
	if time.Now().UnixMilli() > entry.expired {
		deleteRedirectCache(cacheKey)
		return nil, false
	}
	return entry, true
}

// putRedirectCache 写入跳转直链缓存
func putRedirectCache(cacheKey string, code int, location string, expiredMillis int64) {
	if cacheKey == "" || location == "" {
		return
	}
	if expiredMillis <= time.Now().UnixMilli() {
		return
	}

	entry := &redirectEntry{
		code:     code,
		location: location,
		expired:  expiredMillis,
		cacheKey: cacheKey,
	}

	if _, loaded := redirectCache.LoadOrStore(cacheKey, entry); loaded {
		redirectCache.Store(cacheKey, entry)
	} else {
		redirectCacheCount.Add(1)
	}

	trimRedirectCacheIfNeeded()
}

func deleteRedirectCache(cacheKey string) {
	if _, loaded := redirectCache.LoadAndDelete(cacheKey); loaded {
		redirectCacheCount.Add(-1)
	}
}

// redirectTrimTarget 触发淘汰时, 一次性将缓存裁剪到该条数 (上限的 90%),
// 以批量淘汰代替逐条扫描, 降低容量临界点的扫描频率
const redirectTrimTarget = MaxRedirectCacheNum * 9 / 10

func trimRedirectCacheIfNeeded() {
	if redirectCacheCount.Load() <= MaxRedirectCacheNum {
		return
	}

	// 单次扫描收集所有条目, 按过期时间升序裁剪最旧的一批
	type keyExpire struct {
		key     string
		expired int64
	}
	entries := make([]keyExpire, 0, MaxRedirectCacheNum)
	redirectCache.Range(func(key, value any) bool {
		entry := value.(*redirectEntry)
		entries = append(entries, keyExpire{key: key.(string), expired: entry.expired})
		return true
	})

	removeCnt := len(entries) - redirectTrimTarget
	if removeCnt <= 0 {
		return
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].expired < entries[j].expired
	})
	for i := 0; i < removeCnt && i < len(entries); i++ {
		deleteRedirectCache(entries[i].key)
	}
}

// cleanRedirectCache 清理过期跳转缓存
func cleanRedirectCache() {
	now := time.Now().UnixMilli()
	redirectCache.Range(func(key, value any) bool {
		entry := value.(*redirectEntry)
		if now > entry.expired {
			deleteRedirectCache(key.(string))
		}
		return true
	})
}
