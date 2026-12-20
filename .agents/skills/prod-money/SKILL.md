---
name: prod-money
description: >-
  Understand and troubleshoot channel reconciliation / profit-loss accounting
  (对账 / 盈亏 / 渠道亏损 / 上游成本 / 切库后核对). Use whenever the user asks
  why channels show negative profit, how reconciliation works, how to verify
  upstream cost after a database switch or first launch, or how to fix false
  losses. Covers the profit formula, Sub2API and New API upstream sources,
  snapshot/status rules, known accounting pitfalls, database query recipes and
  first-launch / post-release checklists. Read-only by default; never expose
  upstream keys or tokens.
---

# 渠道对账与盈亏排查（prod-money）

## 触发条件

用户提到以下任意场景时先加载本技能：

- 对账、盈亏、渠道利润、渠道亏损、负值、上游成本、成本对不上
- 刚切换数据库 / 首次上线对账功能后核对数据
- 怀疑某渠道“空渠道却亏损”“历史全是假利润”“利润虚高”

## 硬性约定

1. **先确认核对的是哪个环境**：
   - **线上正式**：通常无法直连数据库，统一按 `prod-access` 技能的方式走本地 SOCKS5 代理 + `curl.exe` + 管理 JWT 调接口（见下节）
   - **本地 / 测试库**：不同端口/容器可能连不同数据库（例如 3347 实例连 `new_api_test_20261215`，3348 连 `songsong_billing`）。先看用户指定，或检查对应容器的数据库连接配置；不要默认查本地 SQLite `new-api/data/one-api.db`（本地文件可能过期、缺新表）
2. **先只读排查**：默认只做查询和分析，不擅自改数据、不改代码；需要重算/修复时先说明方案再动手。
3. **不泄露敏感信息**：查询结果里不要输出完整上游 Key、Token；只保留 masked 值或指纹。
4. **PowerShell 5 引号坑**：SQL 里含双引号（如 `"group"`）时，用 here-string 通过管道传给 `docker exec -i`：
   ```powershell
   $sql = @'
   select id,name,status,"group",base_url from channels order by id;
   '@
   $sql | docker exec -i <pg容器名> psql -U <用户> -d <库名>
   ```
5. **结论要区分三类**：真实价格倒挂、记账口径问题（假亏损/假利润）、数据断档或缺失。

## 线上访问方式（无法直连数据库时，默认）

线上正式环境沿用 `prod-access` 技能的约定，**不要直连、不要用浏览器/WebFetch 访问线上**。

### 代理与鉴权

- 线上地址：`https://songsongai.com`
- 必须走本地 SOCKS5 代理：`127.0.0.1:7071`（端口以用户最新说明为准）
- 统一用 `curl.exe` + `--socks5-hostname 127.0.0.1:7071`；PowerShell 5 下 `curl.exe` 不要加 `--http2`
- 鉴权：`Authorization: Bearer <dashboard JWT>`，有效期约 15 分钟
- 返回 `AUTH_TOKEN_EXPIRED` / `401`：直接向用户要新 Token，不要猜密码、不要反复重试旧 Token
- Token 不写入代码、规则或文档；响应存成工作区根目录的 `prod_*.json`，排查完立即删除，回复里不泄露完整 Token

### 标准调用模板

```powershell
$h = "Authorization: Bearer <用户提供的 JWT>"
curl.exe -s -m 30 --socks5-hostname 127.0.0.1:7071 -H $h `
  "https://songsongai.com/api/channel/reconciliation/daily?date=2026-12-18" `
  -o D:\MyWorkspace-idea\songsong\prod_money_daily.json `
  -w "http=%{http_code} size=%{size_download}`n"
Get-Content D:\MyWorkspace-idea\songsong\prod_money_daily.json -Raw
```

- 先看 `http=` 状态码，再解析响应文件；成功响应通常是 `{ "success": true, "data": ... }`
- 用 PowerShell `ConvertFrom-Json` 筛选字段，例如：
  ```powershell
  $r = Get-Content D:\MyWorkspace-idea\songsong\prod_money_daily.json -Raw | ConvertFrom-Json
  $r.data.summary
  $r.data.channels | Where-Object { $_.profit -lt 0 } |
    Select-Object channel_id, channel_name, local_cost, upstream_cost, profit, status, reason
  ```

### 对账相关接口（均为 `/api/channel/reconciliation/*`）

只读查询（需要管理员 JWT，权限 `ChannelRead`）：

| 方法 | 路径 | 参数 | 用途 |
| --- | --- | --- | --- |
| GET | `/daily` | `date=YYYY-MM-DD`（缺省今天） | 某天台账：汇总 + 每渠道本地/上游/利润/状态/原因 |
| GET | `/history` | `start_date`、`end_date` | 区间每日汇总（缺失日期会按需回补，最长 90 天） |
| GET | `/range` | `start_date`、`end_date` | 区间按渠道汇总，含 `duplicate_key_groups` 重复 Key 分组 |
| GET | `/coverage` | `start_date`、`end_date` | 区间内哪些天已有台账（只读，不触发重算） |
| GET | `/differences` | `start_date`、`end_date`、`threshold` | 待处理差异行（利润超阈值或上游缺失），含人工调整字段 |
| GET | `/status` | 无 | 抄表定时任务健康度：间隔、上次运行/状态/错误、下次运行、近期失败数 |
| GET | `/breakdown` | `start_date`、`end_date`、`dimension=model\|user\|group`、`channel_id`（可选） | 按模型/用户/分组拆分本地消费并分摊上游成本 |
| GET | `/keys` | `channel_id` | 某渠道用过的上游 Key 指纹轨迹（含 masked、首次/末次出现、是否当前） |
| GET | `/export` | `start_date`、`end_date` | 导出 CSV 台账 |

写操作（需要 `ChannelOperate` 权限，会触发重算或改数据，**排查时不要主动调用**）：

| 方法 | 路径 | 参数/请求体 | 用途 |
| --- | --- | --- | --- |
| POST | `/daily/refresh` | `date=YYYY-MM-DD` | 立即重算某天并落库 |
| POST | `/range/refresh` | `start_date`、`end_date` | 重算并覆盖区间台账 |
| POST | `/differences` | JSON：`date`、`channel_id` 必填；可带 `reason_category`、`note`、`manual_upstream_cost`、`clear_manual_cost`、`handled` | 保存人工调整（原因分类/备注/手工上游成本/已处理） |

补充说明：

- 这些接口都挂在 `/api/channel` 路由组下，需管理员 JWT；不是 root 才能调（写操作要对应权限）
- 线上排查优先用只读接口：`/daily` 看当天，`/range` 看区间和重复 Key，`/differences` 看待处理项，`/status` 看抄表是否正常
- 拿到接口 JSON 后，判断口径和结论的方法与下文“排查流程”完全一致

## 对账核心逻辑（通俗版）

**利润 = 本地消费（收入）− 上游成本**

### 1. 本地消费

- 来源：本地 `logs` 表里 `type = 2`（消费日志）的 `quota`，按渠道、按天汇总
- 换算美元：`quota / QuotaPerUnit`（默认 `500000`）
- 代码：`model/log.go` 的 `SumUsedQuotaByChannelRange`

### 2. 上游成本（按上游类型分两种）

**Sub2API 上游**

- 调 `/v1/usage?start_date=...&end_date=...&days=...&timezone=...`
- 上游的 `daily_usage` 只认 `days`：永远返回“截止今天、最近 days 天”的滚动窗口（按 `timezone` 算今天），`start_date` / `end_date` 只作用于 `model_stats`
- new-api 查区间 `[start, end]` 时按 `days = 今天 - start + 1`（最长 90）请求，再按请求日期从 `daily_usage` 取桶；窗口内没有桶的日期和超出 90 天的日期都标 `unavailable`，不再记 0 和 `exact`
- 兜底逻辑（`service/channel_reconcile_upstream.go`）：
  - `daily_usage` 为空且查的是今天 → 用 `usage.today.actual_cost`
  - `daily_usage` 为空且不是今天 → 用 `model_stats.actual_cost` 求和作为整段总量兜底（按 `start_date` / `end_date` 过滤，不拆到每天）
- 只要 `daily_usage` 非空，就按请求日期内的桶求和，`model_stats` / `usage.total` 不参与

**New API 上游**

- 调 `/api/status` 拿 `quota_per_unit`，调 `/api/usage/token/` 拿 token 的累计 `total_used`
- 上游只给累计值，所以靠定时**抄表快照**算差值：
  `当天上游成本 = 当天结束快照读数 − 当天开始快照读数`，再除以上游 `quota_per_unit`
- 抄表：默认 30 分钟一次，23:45–次日 10:00 加密到 5 分钟；记录累计用量、余额、汇率、Key 指纹
- 遇 429：同 host 暂停请求（最长 30 分钟）
- 今天数据有 60 秒刷新节流；快照保留约 400 天
- 换 Key 时累计值会下降：从最新重置点重算，并标记为估算

### 3. 每天账单状态

| 状态 | 含义 |
| --- | --- |
| `exact` | Sub2API 请求日期在滚动窗口内且取到该日期的每日桶；或 New API 首尾快照都落在日界线 10 分钟内 |
| `estimated` | New API 快照离日界线较远，或当天缺起始快照只能从首个快照开始估，或换 Key 重算 |
| `unavailable` | 缺 Key、识别不了上游类型、请求失败、Sub2API 日期无桶或超出 90 天窗口、缺起始/结束快照；今天会尽量用已有快照兜底估算 |

- 只有“上游成本已知”的行才计入汇总；`unavailable` 只统计本地消费、不计利润
- 人工调整（原因分类、备注、手工上游成本、已处理）重算时保留；填了手工上游成本时，利润按 `本地 − 手工成本` 算，优先级最高
- 范围对账：今日 / 本周 / 本月 / 自定义，最长 90 天；已存在的日期会先提示是否重新核对

### 4. 重复 Key 检测

- `detectDuplicateReconcileKeys` 会把所有渠道（不限启用状态；已删除的渠道用 `channel_reconcile_key_history` 里的指纹）按上游 Key 分组，返回共用同一 Key 的渠道
- **读路径会去重分摊**：同一天内共用 Key 的上游成本只算一次（取成员中最大读数），按本地消费占比分摊，尾差给最后一条；本地消费全为 0 时由第一条承担。存储的原始读数不变，分摊只在返回时计算

## 已知问题点（重点排查清单）

按“最容易造成误判”排序：

1. **Sub2API 历史日期上游成本被记成 0 的假利润（已修复）**
   - 根因：Sub2API 的 `daily_usage` 只返回截止今天的滚动窗口；旧代码按区间跨度传 `days`，查历史日期时取不到桶却记 0 且标 `exact`
   - 现已按“距今天数”传 `days`；缺桶或超出 90 天标 `unavailable`；已 finalize 的日期重算拿不到数时保留原读数
   - 若仍看到历史日 Sub2API 上游 0 + `exact`，先确认线上是否已是新版本
2. **多条渠道共用同一把上游 Key（重复记账）**
   - 每条渠道各自读整把 Key 用量，同一笔上游成本被算多次
   - 没有流量的僵尸渠道会显示“本地 0 / 上游一大笔”的纯假亏损，并可能把整体利润拉负
   - 处理前先看 `channel_reconcile_key_history` 的指纹和 `base_url`，再对照渠道是否有本地消费日志
3. **本地消费为 0 且有上游成本的渠道被判亏损**
   - 汇总时只要 `profit < 0` 就计入 `loss_channels`，不区分本地是否为 0、状态是否 `estimated`
   - 僵尸渠道、重复 Key 渠道会因此把“亏损渠道数”撑大
4. **New API 首次上线 / 切库当天缺基线**
   - 当天没有午夜快照，只能从当天第一个快照开始估 → 上游成本少算 → 利润虚高
   - 切库当天本地日志可能缺一段，而上游按整天给数 → 利润偏差
   - 刚上线时 New API 渠道多为 `estimated` 或 `unavailable`，属正常，需等完整一天再看
5. **Sub2API 无日期桶时 `model_stats` 兜底**
   - `model_stats` 按 `start_date` / `end_date` 过滤，只用于整段总量兜底，不拆到每天
   - 单日查询时等价于当天总量；多日区间无桶时每日账仍标 `unavailable`
6. **真实价格倒挂**
   - 本地售价（分组倍率、模型倍率）低于上游成本，是真实亏损，不是记账问题
   - 表现：本地有真实流量、上游成本合理、利润稳定为负；需要调价或停用
7. **上游类型识别失败 / 缺 Key**
   - 显示 `unavailable`，原因可在 `reason` 字段看到
   - 自动探测：先探 `/api/status` 的 `quota_per_unit` 判 New API，再探 `/v1/usage` 判 Sub2API

## 排查流程

1. **确认环境与入口**：
   - 线上正式：按上文“线上访问方式”，先调 `/api/channel/reconciliation/daily`、`/range`、`/status` 拿数据
   - 本地 / 测试库：按用户指定的端口/容器找到实际连接的库，再用下方 SQL 查表
2. **看当天汇总**（线上用 `/daily` 的 `data.summary`；连库时用 SQL）：
   ```sql
   select date, count(*) as channels,
          round(sum(local_cost),2) as local,
          round(sum(upstream_cost),2) as upstream,
          round(sum(profit),2) as profit
   from channel_reconcile_daily
   where date = 'YYYY-MM-DD'
   group by date;
   ```
3. **看状态分布**：
   ```sql
   select status, count(*), round(sum(local_cost),2) as local,
          round(sum(upstream_cost),2) as upstream, round(sum(profit),2) as profit
   from channel_reconcile_daily
   where date = 'YYYY-MM-DD'
   group by status;
   ```
4. **找负利润渠道**：
   ```sql
   select channel_id, channel_name, upstream_type, local_cost, upstream_cost, profit, status, reason
   from channel_reconcile_daily
   where date = 'YYYY-MM-DD' and profit < 0
   order by profit;
   ```
5. **查可疑渠道细节**：
   - 本地是否有消费日志（`logs` 表 `type=2`，`created_at` 是 Unix 秒）
   - 上游 Key 是否与其他渠道重复：`channel_reconcile_key_history`（`channel_id, fingerprint, key_masked, base_url`）与 `channels`
   - 快照情况：`channel_reconcile_snapshots`（`channel_id, captured_at, upstream_total_used_quota, quota_per_unit, balance_usd, raw_data`）
   - 对历史日期看 `raw_data` 里 `daily_usage_count`、`daily_usage_total`，判断 Sub2API 是否只给了今天桶
6. **区分结论**：
   - 空渠道 + 上游大额 + 与其他渠道同 Key → 重复记账，剔除/停用后重算
   - 历史日 Sub2API 全 `exact` 且上游 0 → 假利润，应标为不可用
   - 本地有真实流量 + 上游合理 + 稳定为负 → 真实倒挂，核对分组倍率/模型定价
   - 当天 New API 大面积 `estimated/unavailable` → 缺基线，等次日或补快照
7. **不要混库**：不同库的渠道 ID 含义不同，结论只对当前库成立

## 常用表与字段（能直连数据库时使用）

线上正式拿不到库时，用接口返回字段对照：`/daily` 的 `channels[]` 对应下表的台账字段，`/range` 的 `duplicate_key_groups` 对应重复 Key 分组，`/keys` 对应 `channel_reconcile_key_history`。

- `channel_reconcile_daily`：`date, channel_id, channel_name, channel_type, upstream_type, local_cost, upstream_cost, profit, status, reason, reason_category, note, manual_upstream_cost, handled_at, upstream_balance, finalized_at`
- `channel_reconcile_snapshots`：`channel_id, captured_at, upstream_total_used_quota, quota_per_unit, balance_usd, raw_data`
- `channel_reconcile_key_history`：`channel_id, fingerprint, key_masked, first_seen_at, last_seen_at`
- `channels`：`id, name, type, status, weight, priority, "group", models, base_url, key`
- `logs`：`type = 2` 为消费；`created_at` 为 Unix 秒，按 `Asia/Shanghai` 换算
- 分组倍率在 `options` 表（`GroupRatio`、`GroupGroupRatio` 等），没有独立的 groups 表

## 首次上线避坑

1. **提前一天开启抄表**：让 New API 渠道在首个完整日之前就有午夜快照
2. **只算上线当天、不回补历史**：历史日无快照/无日期桶时不要显示 0 成本，直接标 `unavailable`
3. **上线前清理重复 Key 和僵尸渠道**：停用不用的渠道，避免同一 Key 重复记账
4. **上线前做价格校验**：重点核对分组倍率和模型售价，先找出低于上游成本的渠道
5. **切库尽量放在 0 点**：避免当天本地日志断档而上游按整天计
6. **首日当观察期**：明确首日数据是估算，次日再看完整结论

## 发版后负值修复

1. **先止血**：停用僵尸渠道 / 排除重复 Key 的渠道，避免继续重复记账
2. **再修口径**：
   - Sub2API 按距今天数传 `days` 覆盖请求日期；拿不到日期桶或超出 90 天标 `unavailable`，不要记 0 和 `exact`
   - 同 Key 渠道：去重或分摊上游成本，至少不计入“亏损渠道”
   - `loss_channels` 只统计本地消费 > 0 且上游状态可用的行
   - 首日 / 日志断档日标为观察期或 `estimated`，不直接判亏损
3. **处理历史假数据**：把历史日 Sub2API 的 0 成本 `exact` 行改为 `unavailable`，或重算覆盖旧台账
4. **核对真实倒挂渠道**：对确实售价低于成本的渠道调价或停用
5. **重算覆盖**：对受影响日期触发重算（重算会保留人工备注、原因分类和手工成本，手工成本优先）
