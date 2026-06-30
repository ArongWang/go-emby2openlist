<div align="center">
  <img height="150px" src="./assets/logo.png" alt="logo" />
  <h1>go-emby2openlist</h1>
  <p>Go 语言编写的 Emby + OpenList 网盘直链反向代理，深度适配阿里云盘转码播放。</p>
</div>

<div align="center">
  <a href="https://github.com/AmbitiousJun/go-emby2openlist/tree/v2.8.0"><img src="https://img.shields.io/github/v/tag/AmbitiousJun/go-emby2openlist" alt="version" /></a>
  <a href="https://hub.docker.com/r/ambitiousjun/go-emby2openlist/tags"><img src="https://img.shields.io/docker/image-size/ambitiousjun/go-emby2openlist/v2.8.0" alt="docker size" /></a>
  <a href="https://github.com/AmbitiousJun/go-emby2openlist"><img src="https://img.shields.io/github/stars/AmbitiousJun/go-emby2openlist" alt="stars" /></a>
  <a href="https://github.com/AmbitiousJun/go-emby2openlist"><img src="https://img.shields.io/github/license/AmbitiousJun/go-emby2openlist" alt="license" /></a>
</div>

---

## 目录

- [关于本仓库](#关于本仓库)
- [本仓库更新说明](#本仓库更新说明)
- [工作原理](#工作原理)
- [功能特性](#功能特性)
- [管理控制台](#管理控制台)
- [客户端兼容性](#客户端兼容性)
- [环境准备](#环境准备)
- [部署安装](#部署安装)
- [SSL 配置](#ssl-配置)
- [自定义 Web 脚本与样式](#自定义-web-脚本与样式)
- [OpenList 本地目录树](#openlist-本地目录树)
- [开放 API](#开放-api)

---

## 关于本仓库

本仓库基于上游项目 [AmbitiousJun/go-emby2openlist](https://github.com/AmbitiousJun/go-emby2openlist) **v2.8.0** 维护，在保留原有功能的基础上，针对高并发播放与目录树同步场景做了性能优化和稳定性修复。

| 项目 | 地址 |
| --- | --- |
| 上游项目 | https://github.com/AmbitiousJun/go-emby2openlist |
| 本仓库 (GitHub) | https://github.com/ArongWang/go-emby2openlist |
| 本仓库 (Gitee) | https://gitee.com/arongwang_admin/go-emby2openlist |

> 若你需要功能更完善的通用方案，可参考 [bpking1/embyExternalUrl](https://github.com/bpking1/embyExternalUrl)。

---

## 本仓库更新说明

相比上游 v2.8.0，本仓库主要变更如下。

### 性能优化

| 优化项 | 说明 |
| --- | --- |
| PlaybackInfo 路径缓存 | 使用 singleflight 去重，TTL 10 分钟，减少重复解析 |
| 异步缓存写入 | 固定 worker pool 异步写 body 缓存，避免阻塞请求 |
| 302 重定向缓存 | 独立于 body 缓存的轻量重定向缓存，容量满时批量淘汰 |
| 目录树空闲同步 | API 负载较低时（5 秒窗口）优先推进目录树同步 |
| 流式响应不缓存 | 限制 respCacheWriter，跳过流式 ProxyOrigin 响应，降低 OOM 风险 |
| OpenList API 优先级 | 仅统计客户端 fs API 调用，静态资源不计入同步优先级 |

### 稳定性修复

- **代理路径判断**：修复 Emby Web 静态资源被误判为需走 OpenList 代理的问题，仅对挂载路径 / 映射路径下的媒体文件走直链
- **目录树 Walk 容错**：InitSnapshot 时单个目录 Walk 失败不再导致进程退出，跳过失败目录继续同步
- **路径前缀匹配**：增加分隔符感知，避免 `/movie` 误匹配 `/movies` 等兄弟路径
- **m3u8 并发**：修复 preMaintain 在 channel 淘汰时 WaitGroup 计数异常
- **连接池泄漏**：排空中间重定向响应 body，避免 HTTP 连接无法复用

### 继承自 v2.8.0 的功能

- **ge2o Web 管理控制台**：配置查看、日志实时查看、目录树手动更新
- Emby 首页快捷入口按钮（可在配置中关闭）

---

## 工作原理

### 传统挂载模式

```
客户端 → Emby → 磁盘挂载 (rclone/cd2) → OpenList → 网盘
```

视频数据经服务器中转，播放速度受限于服务器上行带宽与性能。

### 直链反代模式

```
API 请求：  客户端 → 反代 → Emby 源服务器 → 返回（可缓存）
视频播放：  客户端 → 反代 → OpenList → 网盘直链 → 客户端直连网盘
```

播放阶段客户端直接从网盘拉流，不再消耗服务器流量；加载速度取决于网盘会员与客户端性能。

---

## 功能特性

- OpenList 网盘原画 / Strm 直链播放
- 阿里云盘转码直链播放（不消耗三方流量包）
- OpenList 本地目录树生成（Strm / 虚拟文件 / 音乐虚拟文件）
- WebSocket 代理、客户端防转码（转容器）
- 缓存中间件（大接口、直链、字幕）
- 自定义 Web JS / CSS 注入
- ge2o Web 管理控制台

**转码直链说明**

| 项目 | 说明 |
| --- | --- |
| 三方流量包 | 不消耗 |
| 非会员限速 | 需自行测试 |
| 多音轨 | 仅默认音轨 |
| 内封字幕 | 会丢失；转码字幕会写入 PlaybackInfo |

![转码示例](assets/2024-08-31-17-15-53.jpg)

**字幕缓存说明**

- 字幕缓存固定 30 天
- 首次播放带字幕视频时，Emby 可能从本地挂载文件提取字幕（较慢，消耗服务器流量）
- 建议使用第三方播放器（如 MX Player、Fileball）可规避此问题

**缓存时间**

| 类型 | 时长 |
| --- | --- |
| 直链 | 10 分钟（兼容阿里云盘） |
| 字幕 | 30 天 |
| PlaybackInfo（转码） | 12 小时 |

---

## 管理控制台

v2.8.0 起内置 ge2o Web 管理台，部署后访问 `http://服务器IP:8095` 即可使用。

| 页面 | 功能 |
| --- | --- |
| 首页 | 快速导航、项目信息 |
| 日志 | WebSocket 实时查看服务日志 |
| 目录树 API | 可视化调用本地目录树更新接口 |
| 设置 | 查看当前配置 |

**相关配置**（`config.yml` → `ge2o`）：

```yaml
ge2o:
  api-secret: my-secret          # 开放 API 密钥，必填
  web:
    disable: false               # 设为 true 禁用 Web 管理台
    disable-emby-btn: false      # 设为 true 隐藏 Emby 首页快捷按钮
```

---

## 客户端兼容性

| 客户端 | 版本 | 原画 | 阿里转码 | 备注 |
| --- | --- | --- | --- | --- |
| Gemby | v2.6.4 | ✅ | ✅ | — |
| Emby Web | 4.8.8.0 | ✅ | ✅ | 转码字幕偶发挂载失败 |
| Emby for Android | 3.4.23 | ✅ | ✅ | — |
| Emby for AndroidTV | 2.0.95g | ✅ | ✅ | 调进度可能触发限频；无法挂载字幕 |
| Fileball | — | ✅ | ✅ | — |
| Infuse | — | ✅ | ❌ | 缓存设为「不缓存」可避免限频 |
| VidHub | ≤ 1.0.7 | ✅ | ✅ | — |
| Stream Music | 1.3.8 | ✅ | — | — |
| Emby for Kodi Next Gen | 11.1.13 | ✅ | ✅ | 需开启 prores 转码；无法挂载字幕 |
| Emby for iOS / macOS | — | ❓ | ❓ | 未充分测试 |

---

## 环境准备

1. 已有 Emby、OpenList 服务
2. Emby 媒体库路径与 OpenList 挂载路径可对应（前缀不一致可通过 `path.emby2openlist` 映射）
3. 中间挂载服务将网盘挂载到本地磁盘（推荐 [CloudDrive2](https://www.clouddrive2.com/) 或 [rclone](https://rclone.org/)）
   - 阿里云盘推荐 CD2，缓存大小设为极小值（如 1MB）以减少刮削流量
   - ⚠️ 不建议通过 OpenList WebDAV 挂载，Token 失效会导致 Emby 元数据丢失
4. 已安装 Docker（源码构建还需 Git）

---

## 部署安装

### 方式一：源码构建

```shell
git clone https://github.com/ArongWang/go-emby2openlist.git
cd go-emby2openlist
cp config-example.yml config.yml
# 编辑 config.yml，参照下方路径映射示例
docker-compose up -d --build
```

访问 `http://服务器IP:8095` 验证服务。自定义端口时修改 `docker-compose.yml` 中的端口映射即可。

![路径映射示例](assets/2024-09-05-17-20-23.png)

**常用命令**

```shell
# 查看日志
docker logs -f go-emby2openlist -n 1000

# 修改配置后重启
docker-compose restart

# 更新版本
docker-compose down && git pull && docker-compose up -d --build

# 清理旧镜像
docker image prune -f
```

> 首次部署可参考[核心配置说明](https://github.com/AmbitiousJun/go-emby2openlist/issues/108#issuecomment-2928599051)先跑通，再按需补充其他项。更新后请对比 `config-example.yml` 是否有新增配置。

### 方式二：使用官方镜像

在目录下准备 `config.yml` 和 `docker-compose.yml`：

```yaml
version: "3.1"
services:
  go-emby2openlist:
    image: ambitiousjun/go-emby2openlist:v2.8.0
    environment:
      - TZ=Asia/Shanghai
      - GIN_MODE=release
    container_name: go-emby2openlist
    restart: always
    volumes:
      - ./config.yml:/app/config.yml
      - ./ssl:/app/ssl
      - ./custom-js:/app/custom-js
      - ./custom-css:/app/custom-css
      - ./lib:/app/lib
      - ./openlist-local-tree:/app/openlist-local-tree
    ports:
      - 8095:8095
      - 8094:8094
```

```shell
docker-compose up -d
```

> 本仓库的性能优化需自行构建镜像；官方镜像为上游 v2.8.0 原版。

---

## SSL 配置

1. 将证书与私钥放入 `ssl/` 目录
2. 在 `config.yml` 的 `ssl` 节配置文件名

容器内端口固定：HTTP `8095`，HTTPS `8094`。自定义对外端口时在 `docker-compose.yml` 中修改映射即可。

---

## 自定义 Web 脚本与样式

| 类型 | 目录 | 格式 |
| --- | --- | --- |
| JS 脚本 | `custom-js/` | `.js` 文件，或写入远程 URL |
| CSS 样式 | `custom-css/` | `.css` 文件，或写入远程 URL |

放入文件后重启服务生效。多文件请统一使用 UTF-8 编码。

**常用脚本示例**

| 功能 | 链接 |
| --- | --- |
| 外部播放器按钮 | [ExternalPlayers.js](https://emby-external-url.7o7o.cc/embyWebAddExternalUrl/embyLaunchPotplayer.js) |
| 首页轮播图 | [emby-swiper.js](https://raw.githubusercontent.com/newday-life/emby-web-mod/refs/heads/main/emby-swiper/emby-swiper.js) |
| 键盘音量控制 | [audio-keyboard.js](https://github.com/AmbitiousJun/emby-css-js/blob/main/custom-js/audio-keyboard.js) |

---

## OpenList 本地目录树

监控 OpenList 目录变更，在本地生成对应目录结构供 Emby 扫描入库，支持 Strm、虚拟文件、音乐虚拟文件三种模式。

> ⚠️ 开启 ffmpeg 元数据提取存在风控风险，请谨慎使用。

### 快速启用

1. 配置 `openlist.local-tree-gen`（见 `config-example.yml`）
2. 映射容器目录 `/app/openlist-local-tree` 和 `/app/lib` 到宿主机
3. 将宿主机目录树路径挂载到 Emby 容器并扫描入库

### 三种生成模式

**1. Strm 文件** — 速度快，无 ffmpeg

```yaml
openlist:
  local-tree-gen:
    enable: true
    strm-containers: mp4,mkv,mp3,flac
```

**2. 虚拟文件** — 生成同名空文件，默认时长 3 小时

```yaml
openlist:
  local-tree-gen:
    enable: true
    virtual-containers: mp4,mkv
    ffmpeg-enable: true   # 可选，解析真实时长（有风控风险）
```

**3. 音乐虚拟文件** — 提取标签与时长，必须开启 ffmpeg

```yaml
openlist:
  local-tree-gen:
    enable: true
    ffmpeg-enable: true
    music-containers: mp3,flac
```

### 其他配置项

| 配置项 | 说明 | 示例 |
| --- | --- | --- |
| `auto-remove-max-count` | 批量删除上限，建议为总文件数的 3/4 | `6000` |
| `refresh-interval` | 刷新间隔（分钟） | `60` |
| `scan-prefixes` | 扫描前缀，空则全量 | `/电影` |
| `allow-containers` | 容器白名单 | `ass,srt,sub` |

> ffmpeg 不包含在 Docker 镜像中。首次开启 `ffmpeg-enable` 后程序会自动下载，请勿中断容器。

---

## 开放 API

### 手动更新本地目录树

```
POST /ge2o/openlist/local_tree/update
Content-Type: application/json
```

**请求体**

```json
{
  "secret": "my-secret",
  "prefix": "/音乐1/陈楚生",
  "refresh": false
}
```

| 参数 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `secret` | string | ✅ | 与 `ge2o.api-secret` 一致 |
| `prefix` | string | | 路径前缀，须为完整子目录（如 `/A/B (2026)` 而非 `/A/B`） |
| `refresh` | boolean | | 是否强制刷新 OpenList 数据，默认 `false` |

**响应**

HTTP 200，通过 body 判断结果：

```json
{ "success": false, "message": "密钥错误" }
```

也可在 Web 管理台的「目录树 API」页面可视化调用。

---

## Star History

<a href="https://star-history.com/#AmbitiousJun/go-emby2openlist&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=AmbitiousJun/go-emby2openlist&type=Date&theme=dark" />
    <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=AmbitiousJun/go-emby2openlist&type=Date" />
    <img alt="Star History Chart" src="https://api.star-history.com/svg?repos=AmbitiousJun/go-emby2openlist&type=Date" />
  </picture>
</a>
