---
name: prod-access
description: >-
  Access and troubleshoot the productive songsong site (https://songsongai.com)
  through the local SOCKS5 proxy at 127.0.0.1:7071. Use by default whenever the
  user asks to investigate, reproduce, verify, or fetch data from production /
  线上 / songsongai.com / online logs or APIs. Covers proxy usage with curl.exe,
  dashboard JWT auth and expiry handling, common production API endpoints, and
  cleanup of temporary response files. Never use direct requests or a browser
  against songsongai.com because Cloudflare returns 403.
---

# 线上程序访问与排查（songsongai.com）

## 触发条件（默认使用）

用户提及以下任意场景时，**先加载本技能并默认按此方式访问线上**，不要直连、不要用浏览器/WebFetch 硬闯：

- 排查线上问题、线上现象、线上日志、线上数据、线上页面
- 提到 `https://songsongai.com` 或任何线上接口
- 验证线上部署效果、对比线上和本地行为

## 硬性约定

1. **线上地址**：`https://songsongai.com`
2. **必须走本地 SOCKS5 代理**：`127.0.0.1:7071`（用户提供，端口可能变化以用户最新说明为准）
3. **不要直连**：不经过代理访问会被 Cloudflare 拦截，返回 `403` 的 `Attention Required! | Cloudflare` 页面
4. **不要用浏览器/WebFetch**：同样会被 Cloudflare 403 拦截；线上接口排查统一用 `curl.exe`
5. **不要在仓库里保存用户 Token**：Token 只放在当前命令的变量/参数里，临时响应文件用完删除，不写入代码、规则或文档
6. **PowerShell 5 注意**：本机 `curl.exe` 不支持 `--http2`，不要加该参数
7. 若管理接口返回 `AUTH_TOKEN_EXPIRED` / `401`，说明用户给的 dashboard JWT 已过期（约 15 分钟有效），直接请用户再发一个新的 Token，不要猜测账号密码

## 标准访问方式（PowerShell）

```powershell
$h = "Authorization: Bearer <用户提供的 JWT>"
curl.exe -s -m 30 --socks5-hostname 127.0.0.1:7071 -H $h "https://songsongai.com/api/status" -o D:\MyWorkspace-idea\songsong\prod_tmp.json -w "http=%{http_code} size=%{size_download}`n"
Get-Content D:\MyWorkspace-idea\songsong\prod_tmp.json -Raw
```

公开接口可不带 Token：

```powershell
curl.exe -s -m 30 --socks5-hostname 127.0.0.1:7071 "https://songsongai.com/api/status"
```

- `--socks5-hostname` 让域名在代理端解析，避免本地 DNS 问题
- 先用 `-w "http=%{http_code} size=%{size_download}"` 看状态码，再读响应文件
- 响应文件建议放工作区根目录并带 `prod_` 前缀，**排查完立即删除**，不要留在仓库里

## 鉴权说明

- 管理/登录接口使用 dashboard JWT：`Authorization: Bearer <jwt>`，有效期约 15 分钟
- JWT 解码后可看 `exp`（Unix 秒），换算为 `Asia/Shanghai` 时间判断是否过期
- 遇到 `{"code":"AUTH_TOKEN_EXPIRED",...}`：直接向用户索要新 Token，再继续排查
- 不要复用旧的、过期的 Token 反复重试

## 常用线上接口

公开（通常无需 Token）：

- `GET /api/status`：服务状态与系统配置
- `GET /api/status/channels?days=7`：渠道状态监控公开数据（`days` 支持 7/15/30）
- `GET /api/pricing`：线上模型定价、分组、端点类型
- `GET /api/pelican`：鹈鹕测智数据（需登录，普通用户 JWT 也可）

管理接口（需管理员/root JWT）：

- `GET /api/channel/pelican`：鹈鹕分组与渠道配置
- `GET /api/channel-status/config`：渠道监控配置（monitored_groups、轮询间隔）
- `GET /api/channel-status/probe/logs?limit=20`：渠道监控探测日志（含 error_message、token 名、状态码、延迟）
- `GET /api/channel-status/config/logs?limit=100`：监控配置修改记录
- `GET /api/channel/?p=0&page_size=100`：渠道列表（含 status、models、pelican_models、other_info）
- `GET /api/token/?p=0&page_size=100`：当前登录用户的 API 令牌列表
- `GET /api/user/self`：当前登录用户信息（role、quota 等）

## 排查流程

1. **先确认能访问**：调公开接口或带 Token 调目标接口，确认 `http=200` 且不是 Cloudflare HTML
2. **拉取原始数据**：把接口响应保存为临时 JSON，用 PowerShell `ConvertFrom-Json` 筛选关键字段（状态、错误信息、模型名、时间戳）
3. **时间转换**：线上 Unix 时间戳按 `Asia/Shanghai`（UTC+8）转换后再和用户描述对照
4. **对照本地代码**：用 `Grep` 在 `d:/MyWorkspace-idea/songsong/new-api` 查找对应逻辑和报错文案
5. **注意部署差异**：如果线上返回的报错文案在本地仓库所有分支都搜不到，说明**线上代码版本与本地不一致**，要明确告知用户，不要拿本地代码硬套
6. **清理**：删除所有 `prod_*.json` 临时文件，回复中不泄露完整 Token

## 排错经验

- Cloudflare 403 HTML（`Sorry, you have been blocked`）：没走代理或代理不可用；改用 `--socks5-hostname 127.0.0.1:7071`
- `AUTH_TOKEN_EXPIRED`：Token 过期，找用户要新 Token
- `401 Unauthorized, not logged in and no access token provided`：请求没带 `Authorization` 头或 Token 格式不对
- 线上错误信息与本地文案不一致：优先怀疑线上部署版本不是当前本地分支
