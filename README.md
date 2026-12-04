# guo

红果短剧片库的 Gin HTTP API，封装 [`github.com/beilunyang/openhongguo`](https://github.com/beilunyang/openhongguo) SDK。

所有请求以匿名设备身份发出：首次调用时注册一台设备并写入 `anonymous.json`，之后复用该档案。不涉及账号。

## 快速开始

```bash
# 依赖 Go 1.26+
go mod download

# 在线播放依赖服务端 ffmpeg（解密 CENC 并转封装 HLS）
ffmpeg -version

# 默认读取 ./anonymous.json，监听 :8080
go run .

# 自定义档案与监听地址
PROFILE=/var/lib/guo/anonymous.json ADDR=:9090 go run .

# 编译当前平台
make build
./dist/guo-$(go env GOOS)-$(go env GOARCH)

# 交叉编译 macOS / Linux × amd64 / arm64
make all

# 查看全部目标
make help
```

首次请求会创建/更新设备档案，请确保运行用户对该文件有写权限。

## Web 界面

启动后打开 <http://localhost:8080/>：

- **发现**：切换书城频道，分页加载推荐内容。
- **搜索**：输入联想、猜你想搜、热搜榜、搜索热词、分类 tab 与筛选条件。
- **筛选**：按类型、题材、设定、背景、推荐、受众、时间动态组合筛选。
- **上新**：按日期查看上新日历，支持日历日期快捷切换。
- **详情**：短剧信息、分集列表、相关推荐、多季切换。
- **播放**：Shaka Player 在线播放；服务端解密并转封装为 HLS，支持清晰度切换、流地址与内容密钥复制。

页面 `web/index.html` 与 Shaka Player（`web/shaka-player.compiled.js`，v5.3.6）通过 `go:embed` 打进二进制，无需单独部署静态资源。

### 环境变量

| 变量 | 默认值 | 说明 |
|---|---|---|
| `PROFILE` | `anonymous.json` | 匿名设备档案路径 |
| `ADDR` | `:8080` | HTTP 监听地址 |
| `GIN_MODE` | `debug` | 设为 `release` 可关闭 Gin 调试输出 |

## 统一响应

成功（HTTP 200）：

```json
{"data": { }}
```

失败：

```json
{
  "error": {
    "code": "RATE_LIMITED",
    "message": "openhongguo: rate limited",
    "retryable": true,
    "retry_after_ms": 1500
  }
}
```

`code` 与 SDK 各语言绑定保持一致，可直接按它分支。

### 错误码与 HTTP 状态

| code | HTTP | 含义 |
|---|---|---|
| `INVALID_PARAM` | 400 | 本服务的参数校验失败 |
| `INVALID_OPTIONS` / `PARAM_INVALID` | 400 | SDK 判定参数无效 |
| `AUTHENTICATION_REQUIRED` | 401 | 内容需要登录 |
| `CHALLENGE_REQUIRED` | 403 | 服务端要求验证码/验证 |
| `CONTENT_UNAVAILABLE` / `ALBUM_UNAVAILABLE` / `END_OF_LIST` | 404 | 内容不存在、已下架或列表到头 |
| `DRM_PROTECTED` / `NOT_PROTECTED` | 422 | 加密状态与请求不符 |
| `RATE_LIMITED` | 429 | 被限流，按 `retry_after_ms` 退避 |
| `SIGNER_UNAVAILABLE` / `ANONYMOUS_LIMITED` / `DEVICE_REJECTED` | 503 | 签名器不可用、匿名响应为空或设备被拒 |
| `TRANSPORT` / `SIGNATURE_REJECTED` | 502 | 网络失败或签名被拒 |
| `CANCELLED` | 499 | 客户端取消 |
| `DEADLINE_EXCEEDED` | 504 | 请求超时 |
| `UNKNOWN` | 500 | 未分类错误（含上游响应解析失败） |

`retryable` 表示原样重发是否可能成功；`retry_after_ms` 来自服务端封禁窗口，没有时为 `0`。

## 接口

路径参数 `{series_id}`、`{episode_id}`、`{album_id}`、`{user_id}` 必须是 4–25 位数字。游标是上一页响应里的 `cursor` / `next_offset`，原样回传。

### 发现与搜索

| 方法 | 路径 | 参数 | SDK 方法 |
|---|---|---|---|
| GET | `/api/discover` | `channel`、`cursor` | `Discover` |
| GET | `/api/discover/all` | `channel`、`cursor`、`pages` | `DiscoverPager` |
| GET | `/api/search` | `q`（必填）、`tab`、`cursor`、`page_size`、`filter` | `Search` |
| GET | `/api/search/all` | 同上 + `pages` | `SearchPager` |
| GET | `/api/search/suggest` | `prefix`（必填） | `Suggest` |
| GET | `/api/search/hot` | 无 | `HotSearch` |
| GET | `/api/search/cues` | 无 | `SearchCues` |
| GET | `/api/new-releases` | `date`（`YYYYMMDD`）、`cursor` | `NewReleases` |

- `channel`：`推荐`（默认）、`漫剧`、`真人剧`、`找剧`、`首页真人剧`、`首页漫剧`、`电影`、`听书`、`小说`、`社区`、`漫画`、`大视听`、`经典`、`知识`；也接受 `recommend` / `motion` / `live`。
- `tab`：`短剧`（默认，等价综合）、`综合`、`剧集`、`视频`、`讨论`、`小说`、`用户`、`听书`。
- `filter` 可重复，仅用于综合 tab：`content_type_short_play`（真人剧）、`content_type_dynamic_comic`（漫剧）、`content_type_ai_dynamic_comic`（AI剧）、`content_type_long_video`（影视剧）、`search_range_unread`（未看过）。
- `page_size` 缺省由服务端决定（通常 20），上限 200。
- `pages` 缺省 5，范围 1–50。

`/all` 接口在一次请求里连续调用 `Pager.Next` 最多 `pages` 次，返回跨页去重后的条目：

```json
{"data": {"items": [], "has_more": true, "pages": 2}}
```

> SDK 的 Pager 去重状态不可序列化，因此 `/all` 是无状态聚合；需要从断点继续时，分页增量继续用非 `/all` 接口。

### 短剧与分集

| 方法 | 路径 | 参数 | SDK 方法 |
|---|---|---|---|
| GET | `/api/series/batch` | `ids`（逗号分隔，最多 100 个） | `GetSeriesBatch` |
| GET | `/api/series/{series_id}` | 无 | `GetSeries` |
| GET | `/api/series/{series_id}/episodes` | `cursor`、`page_size` | `ListEpisodes` |
| GET | `/api/series/{series_id}/danmaku` | `episode_id`（必填）、`cursor` 或 `start_ms`、`page_size` | `ListDanmaku` |
| GET | `/api/series/{series_id}/seasons` | 无 | `Seasons` |
| GET | `/api/series/{series_id}/recommend` | 无 | `SeriesRecommend` |
| GET | `/api/albums/{album_id}` | 无 | `GetAlbum` |

- 弹幕 `cursor` 与 `start_ms` 不能同时使用；`start_ms` 为播放时间（毫秒）。
- 弹幕按播放时间分段，某页可能为空但 `has_more` 仍为 `true`，需继续翻到 `false`。

### 榜单与分类

| 方法 | 路径 | 参数 | SDK 方法 |
|---|---|---|---|
| GET | `/api/rank/short` | `content`、`board`、`cursor` | `ShortRank` |
| GET | `/api/rank/filter/panel` | `genre` | `ShortFilterPanel` |
| GET | `/api/rank/filter` | `selection`（可重复）、`cursor` | `ShortFilter` |
| GET | `/api/rank/rows` | `cell_id`、`offset` | `RankRows` |
| GET | `/api/rank/groups` | 无 | `RankGroups` |
| GET | `/api/rank/activity` | `activity_id`、`rank_list_id` | `Ranking` |
| GET | `/api/categories/{category_id}` | 无 | `Categories` |
| GET | `/api/categories/{category_id}/landing` | `tab`、`cursor`、`filter`（可重复） | `CategoryLanding` |

- `genre`：`short_play`、`comic_series`、`ai_series`，空表示全部。
- `selection` 格式为 `键:值`，例如 `selection=genre:comic_series`；可选键：`category_dim_epoch`、`online_time`、`gender`、`category_dim_role`、`genre`、`creation_status`、`sort`、`category_dim_theme`。
- 分类落地页 `tab`：`8`（全部，默认）、`1`（男生）、`0`（女生）。
- 分类落地页 `filter` 格式为 `键:值`，每组一个值；可选键：`book_status`、`sort_by`、`sub_category`、`word_type`。
- `Ranking` 的 `activity_id` / `rank_list_id` 留空即使用 App 内置默认值；`RankRows` 的 `cell_id` 留空即使用默认 cell。

### 演员

| 方法 | 路径 | 参数 | SDK 方法 |
|---|---|---|---|
| GET | `/api/persons/{user_id}` | 无 | `Person` |
| GET | `/api/persons/{user_id}/works` | `cursor` | `PersonWorks` |

`user_id` 是账号 ID（演员榜上的 `user_id`），不是演员 ID。

### 播放与设备

| 方法 | 路径 | 参数 | SDK 方法 |
|---|---|---|---|
| GET | `/api/playback/{episode_id}` | 无 | `ResolvePlayback` + `ContentKey` |
| GET | `/api/hls/{episode_id}/{quality}/index.m3u8` | `quality` 如 `720p` | 解密并转封装 HLS |
| GET | `/api/hls/{episode_id}/{quality}/{file}` | `index.m3u8` 内的相对资源 | 提供 HLS 分片 |
| POST | `/api/device/reset` | 无 | `ResetDevice` |

`/api/hls` 是播放代理：服务端解析播放模型并取得内容密钥，调用 `ffmpeg` 解密，再用 `-c copy` 转封装为 fMP4 HLS。首次请求某个 `episode_id + quality` 需要数秒生成，结果缓存在临时目录（2 小时后清理）；同一清晰度的并发请求只触发一次 `ffmpeg`。`ffmpeg` 不在 `PATH` 时返回 `FFMPEG_UNAVAILABLE`（503），生成失败返回 `FFMPEG_FAILED`（502）。

播放响应：

```json
{
  "data": {
    "playback": {
      "episode_id": "7697465535398677529",
      "duration_seconds": 120,
      "protected": true,
      "streams": [
        {
          "definition": "1080p",
          "codec": "h264",
          "bitrate": 2000000,
          "url": "https://…",
          "backup_url": "https://…",
          "protected": true,
          "encryption": "cenc-aes-ctr"
        }
      ]
    },
    "content_key": {"key": "195c21c7dd8de75cb71be08dfa4ae6f3"}
  }
}
```

- `playback.key_material` 永不序列化。
- 加密分集自动派生 `content_key`；派生失败时仍返回 `playback`，并附带 `content_key_error`（同一错误结构）。
- 未加密分集不带 `content_key`。
- `POST /api/device/reset` 丢弃当前匿名设备并注册新设备，返回 `{"data":{"reset":true}}`；之后的请求使用新设备。

## 示例

```bash
# 推荐频道
curl 'http://127.0.0.1:8080/api/discover'

# 搜索并筛选真人剧
curl -G 'http://127.0.0.1:8080/api/search' \
  --data-urlencode 'q=全球死考' \
  --data-urlencode 'filter=content_type_short_play'

# 聚合两页搜索结果并去重
curl -G 'http://127.0.0.1:8080/api/search/all' \
  --data-urlencode 'q=全球死考' \
  --data-urlencode 'pages=2'

# 短剧详情与分集
curl 'http://127.0.0.1:8080/api/series/7697459724635098174'
curl 'http://127.0.0.1:8080/api/series/7697459724635098174/episodes'

# 播放地址与内容密钥
curl 'http://127.0.0.1:8080/api/playback/7697465535398677529'

# 短剧筛选
curl -G 'http://127.0.0.1:8080/api/rank/filter' \
  --data-urlencode 'selection=genre:comic_series'

# 重置匿名设备
curl -X POST 'http://127.0.0.1:8080/api/device/reset'
```

## 说明

- 本服务无鉴权，默认监听所有网卡；部署到公网前请置于反向代理/防火墙之后。
- 在线播放需要服务端安装 `ffmpeg`；Web 界面通过 Shaka Player 加载 `/api/hls` 生成的 HLS。
- HLS 代理输出的是解密后的内容，缓存目录（系统临时目录下的 `guo-hls-*`）保留约 2 小时，请限制主机访问权限。
- 解密使用的 `ffmpeg` 通过命令行参数接收内容密钥，多用户主机上可能出现在进程列表中。
- `content_key` 是明文内容密钥，仅在受保护分集上返回，请按敏感数据对待。
- 服务端可能限流或拒绝匿名设备；对应 429 / 503，可按响应中的 `retry_after_ms` 退避，必要时调用 `/api/device/reset`。
- `GET /healthz` 返回 `{"status":"ok"}`，不触发任何上游请求。
