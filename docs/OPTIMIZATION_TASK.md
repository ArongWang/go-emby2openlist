# 高并发直链代理内存优化 — 任务文档

> 版本：v1.0  
> 适用项目：go-emby2openlist  
> 目标：降低高并发 stream 直链代理下的内存峰值，跳过无需代理的 Emby 路径

---

## 一、背景与目标

### 问题

- 多路同时播放时，每次 cache miss 都会重复请求 Emby `PlaybackInfo` + Openlist `fs/get`
- 302 直链跳转与普通 JSON 响应共用 body 缓存通道，高并发时 goroutine 与队列压力大
- Emby 上挂载了多个库，部分路径不需要走 openlist，仍会尝试代理 / `Range()` 回退

### 三项优化（本次已实现）

| 编号 | 优化项 | 文件 |
|------|--------|------|
| OPT-1 | Emby Path 本地缓存（10min TTL） | `internal/service/emby/path_cache.go` |
| OPT-2 | putCache 固定 worker 池（4 worker + 512 队列） | `internal/web/cache/worker.go` |
| OPT-3 | 302 直链轻量缓存（仅 Location，16384 条上限） | `internal/web/cache/redirect_cache.go` |
| OPT-4 | 非代理路径提前回源 | `internal/service/path/proxy.go` + `redirect.go` |

---

## 二、分步骤任务清单

### 阶段 0：环境准备

- [ ] 确认 `config.yml` 中 `emby.mount-path` 与 `path.emby2openlist` 配置正确
- [ ] 确认 `cache.enable: true`
- [ ] 记录容器内存限制（建议 ≥512MB，大目录树建议 1GB）

**提示词（给 AI / 协作者）：**

```
阅读 config.yml 中的 emby.mount-path、path.emby2openlist、local-media-roots，
列出哪些路径前缀会走 openlist 直链，哪些会回源 Emby。
```

---

### 阶段 1：OPT-1 Emby Path 缓存

**目标**：同一 `itemId + MediaSourceId + apiKey` 在 10 分钟内不重复打 Emby PlaybackInfo。

**实现要点：**

- `getEmbyFileLocalPathCached(itemInfo)` 替代 `getEmbyFileLocalPath`
- 缓存 key：`itemId|OriginId|apiKey`
- TTL：`10 * time.Minute`

**验证步骤：**

1. 播放同一视频，观察日志：第二次 stream 请求不应再出现 Emby PlaybackInfo 网络调用（可通过 Emby 访问日志确认）
2. 10 分钟后再次播放，应重新请求 Emby

**提示词：**

```
在 internal/service/emby/redirect.go 中，
将所有 getEmbyFileLocalPath 替换为 getEmbyFileLocalPathCached，
并确认缓存 key 包含 itemId、MediaSourceId、apiKey，TTL 10 分钟。
```

**边界：**

- MediaSourceId 变化（换音轨/码率）→ 不同 key，行为正确
- apiKey 不同用户 → 不同 key，行为正确
- 缓存的是 Emby Path 字符串，不含 openlist 直链

---

### 阶段 2：OPT-2 putCache Worker 池

**目标**：避免每个 HTTP 响应 `go putCache()` 起一个 goroutine。

**实现要点：**

- 4 个固定 worker 消费 `cacheJobChan`（缓冲 512）
- 队列满时丢弃最旧任务，不阻塞请求 goroutine
- `putCacheDirect` 负责写入 `preCacheChan`（逻辑与原 putCache 一致）

**验证步骤：**

1. 压测 200 并发 PlaybackInfo 请求
2. `go tool pprof goroutine` 观察 goroutine 数是否稳定（不应线性涨到 200+）

**提示词：**

```
将 internal/web/cache/cache.go 中的 go putCache 改为 enqueueCache，
用 4 个固定 worker 异步写入 preCacheChan，队列满时丢弃最旧任务。
```

**边界：**

- 队列满时可能丢失部分**非关键**缓存写入，不影响正确性，仅影响命中率
- PlaybackInfo 大 JSON 仍受 MaxCacheSize 100MB 限制

---

### 阶段 3：OPT-3 302 直链轻量缓存

**目标**：stream 302 响应只缓存 `Location` URL，不占 body 100MB 配额。

**实现要点：**

- 读取顺序：`getCache` → `getRedirectCache` → 执行 handler
- 写入：若响应为 302 且 `Location` 非空 → `putRedirectCache`，跳过 body 缓存
- 上限 16384 条，定时 `cleanRedirectCache`
- TTL 仍由 handler 设置的 `Expired` 头决定（直链默认 10 分钟）

**验证步骤：**

1. 首次播放某视频 → 日志出现 openlist 请求 + 302
2. 10 分钟内再次请求同一 stream → 无 openlist 请求，直接 302
3. 不同视频 → 独立 cache key

**提示词：**

```
为 302 跳转响应实现独立 redirectCache（只存 Location），
在 RequestCacher 命中时直接 c.Redirect，写入时不走 putCache body 通道。
```

**边界：**

- 仅缓存带 `Expired` 头且非 `-1` 的可缓存路由（stream/download 等白名单）
- strm 远程路径 302 同样适用
- 错误响应（4xx/5xx）不写入

---

### 阶段 4：OPT-4 非代理路径提前回源

**目标**：Emby 上其他库（不在 mount-path / emby2openlist 范围内）直接 `ProxyOrigin`，不打 openlist。

**判断逻辑（`path.NeedsOpenlistProxy`）：**

| 条件 | 行为 |
|------|------|
| `local-media-roots` 前缀 | 回源 |
| 远程 URL（strm） | 走 strm 分支，不走 openlist |
| `mount-path` 前缀 | 走 openlist |
| `emby2openlist` 映射前缀 | 走 openlist |
| 其他 | **ProxyOrigin 回源** |

**验证步骤：**

1. 播放 openlist 库内媒体 → 仍 302 到网盘直链
2. 播放其他库媒体 → 日志 `路径无需 openlist 代理, 回源处理`，无 openlist 请求
3. 本地库 `/data/local` → 仍走 original 回源

**提示词：**

```
实现 path.NeedsOpenlistProxy(embyPath)，
在 Redirect2OpenlistLink 获取 embyPath 后、请求 openlist 前，
若返回 false 则 ProxyOrigin 回源，不再调用 FetchResource 或 Range()。
```

**边界：**

- 若 mount-path 配置错误，会导致应代理的路径被回源 → **务必核对 config**
- `ProxyOriginalResource` 同样增加了该判断

---

### 阶段 5：集成测试与回归

**功能回归清单：**

| 场景 | 预期 |
|------|------|
| openlist 库电影播放 | 302 网盘直链，正常播放 |
| strm 文件 | 302 到 strm 映射地址 |
| 本地媒体库 | 回源 Emby original |
| 其他 Emby 库 | ProxyOrigin 回源 |
| 字幕请求 | 仍 ProxyOrigin |
| 转码 m3u8 | 不受影响 |
| PlaybackInfo | 大 JSON 仍走 body 缓存 |
| cache.enable=false | 中间件不生效，功能仍正常 |

**压测提示词：**

```
用 ab 或 hey 对 /videos/{id}/stream 并发 100 请求，
对比优化前后：Emby PlaybackInfo QPS、进程 RSS、goroutine 数量。
```

**内存观察命令：**

```bash
# goroutine
go tool pprof http://localhost:60360/debug/pprof/goroutine

# heap
go tool pprof -http=:6060 http://localhost:60360/debug/pprof/heap

# 容器 OOM
docker inspect go-emby2openlist --format '{{.State.OOMKilled}}'
```

---

### 阶段 6：部署

```bash
docker compose build --no-cache
docker compose up -d
docker logs -f go-emby2openlist
```

---

## 三、代码完成度检查表

| 检查项 | 状态 | 说明 |
|--------|------|------|
| OPT-1 path 缓存 | ✅ | `path_cache.go` + redirect 调用 |
| OPT-2 worker 池 | ✅ | `worker.go` + `holder.go` |
| OPT-3 redirect 缓存 | ✅ | `redirect_cache.go` + `cache.go` 读写 |
| OPT-4 路径跳过 | ✅ | `proxy.go` + `config/path.go` |
| 单元测试 | ✅ | `proxy_test.go`、`redirect_cache_test.go` |
| 不影响 strm/本地/转码 | ✅ | 判断在 openlist 分支之前 |
| 与目录树优先调度兼容 | ✅ | 独立模块，无冲突 |

---

## 四、代码边界与风险

### 不会影响的功能

- Emby 回源代理（ProxyOrigin）
- 字幕、图片、WebSocket
- PlaybackInfo / Items 大 JSON 缓存
- m3u8 转码代理
- 目录树空闲同步（proxy 优先调度）

### 已知边界

1. **Path 缓存不感知 Emby 端文件移动** — 最多 10 分钟旧 path，可接受
2. **Worker 队列满丢弃任务** — 仅降低缓存命中率，不丢请求
3. **Redirect 缓存 16384 条** — 超出按过期时间淘汰最旧
4. **NeedsOpenlistProxy 依赖配置** — mount-path 配错会导致误回源或误代理
5. **内部 localhost 自请求** — fetchFullPlaybackInfo 仍走 HTTP，会计入 proxy 优先计数

### 未纳入本次范围

- `findVideoPreviewInfos` goroutine 风暴
- PlaybackInfo path 与 stream redirect 缓存合并
- `idle-before-sync` 可配置化

---

## 五、一键复盘提示词（给 AI）

```
请审查 go-emby2openlist 以下文件的实现完整性与并发边界：

1. internal/service/emby/path_cache.go
2. internal/web/cache/worker.go
3. internal/web/cache/redirect_cache.go
4. internal/service/path/proxy.go
5. internal/service/emby/redirect.go
6. internal/web/cache/cache.go

重点检查：
- 高并发 stream 302 是否仍会导致 OOM
- NeedsOpenlistProxy 是否会误杀应代理的路径
- worker 池满时是否阻塞请求
- redirect 缓存与 body 缓存是否重复写入
```

---

## 六、配置参考（当前用户环境）

```yaml
emby:
  mount-path: /wevdav          # openlist 挂载前缀
  local-media-roots:
    - /data/local              # 直接回源
    - /data/other

path:
  emby2openlist:
    - /webdav:/                # 映射前缀

cache:
  enable: true
```

**匹配规则示例：**

- `/wevdav/电影/x.mkv` → openlist 代理 ✅
- `/webdav/音乐/x.flac` → openlist 代理 ✅（映射前缀）
- `/data/local/x.mp4` → 本地回源 ✅
- `/mnt/other/x.mp4` → Emby 回源 ✅（不在代理范围）
