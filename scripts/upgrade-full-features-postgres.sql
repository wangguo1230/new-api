-- songsong 完整升级脚本（PostgreSQL 13+，已在 PG 18.7 上验证）
-- 升级内容：鹈鹕测智 / 渠道状态监控 / 渠道对账（每日台账、差异处理、Key 轮换留痕）/ TG 通知通道
-- 基线库：db_new-api_20261215080048（38 张表，无 pelican / channel_test / channel_reconcile 相关表）
-- 说明：本脚本以代码模型（GORM AutoMigrate）为准，所有语句幂等，可重复执行；
--       执行后应用启动时 AutoMigrate 会再校验一次，不会产生结构冲突。
--       TG 通知通道只使用 users.setting 里的 JSON 配置（telegram_bot_token / telegram_chat_id），
--       以及已存在的 users.telegram_id、external_identity_claims 表，本脚本无需新增字段。
-- 执行前请先备份数据库：pg_dump -U <user> -d <db> > backup.sql

BEGIN;

-- ---------------------------------------------------------------------------
-- 1. channels：鹈鹕测智遗留字段
--    新版调度已改为按用户分组（pelican_group_configs），这四个字段仅用于兼容和历史迁移
-- ---------------------------------------------------------------------------
ALTER TABLE channels ADD COLUMN IF NOT EXISTS pelican_enabled boolean DEFAULT false;
ALTER TABLE channels ADD COLUMN IF NOT EXISTS pelican_interval_minutes bigint DEFAULT 1440;
ALTER TABLE channels ADD COLUMN IF NOT EXISTS pelican_next_at bigint DEFAULT 0;
ALTER TABLE channels ADD COLUMN IF NOT EXISTS pelican_models text DEFAULT '';

-- ---------------------------------------------------------------------------
-- 2. 鹈鹕测智：每个渠道 + 模型的最近 7 次测试作品
--    PostgreSQL 下 svg 为 text（MySQL 才是 mediumtext）
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS pelican_artworks (
  id bigserial PRIMARY KEY,
  channel_id bigint,
  model_name varchar(255),
  status varchar(32),
  svg text,
  duration_ms bigint,
  created_at bigint
);
CREATE INDEX IF NOT EXISTS idx_pelican_artwork_lookup
  ON pelican_artworks (channel_id, model_name, created_at);

-- ---------------------------------------------------------------------------
-- 3. 鹈鹕测智：按用户分组的测试周期配置
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS pelican_group_configs (
  "group" varchar(64) PRIMARY KEY,
  enabled boolean,
  interval_minutes bigint DEFAULT 1440,
  next_at bigint DEFAULT 0
);

-- ---------------------------------------------------------------------------
-- 4. 鹈鹕测智：通知管理员与通知通道（email / webhook / telegram 等）
--    固定只有一行，id = 1
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS pelican_notify_configs (
  id bigserial PRIMARY KEY,
  admin_ids text,
  notify_types text
);

-- ---------------------------------------------------------------------------
-- 5. 渠道状态监控：渠道探活采样（保留 30 天）
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS channel_test_samples (
  id bigserial PRIMARY KEY,
  channel_id bigint NOT NULL,
  tested_at bigint NOT NULL,
  succeeded boolean NOT NULL,
  latency_ms bigint NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_channel_test_samples_tested_at
  ON channel_test_samples (tested_at);

-- ---------------------------------------------------------------------------
-- 6. 渠道对账：上游用量快照
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS channel_reconcile_snapshots (
  id bigserial PRIMARY KEY,
  channel_id bigint,
  upstream_type varchar(32),
  captured_at bigint,
  balance_usd numeric,
  upstream_total_used_quota numeric,
  quota_per_unit numeric,
  raw_data text
);
CREATE INDEX IF NOT EXISTS idx_channel_captured
  ON channel_reconcile_snapshots (channel_id, captured_at);

-- ---------------------------------------------------------------------------
-- 7. 渠道对账：每日台账（每个渠道每天一行）
--    local_cost = 本地用户消费（USD）
--    upstream_cost = 上游实际消费（USD）
--    profit = local_cost - upstream_cost
--    status = exact / estimated / unavailable
--    差异处理字段：reason_category / note / manual_upstream_cost / handled_at
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS channel_reconcile_daily (
  id bigserial PRIMARY KEY,
  date varchar(10) NOT NULL,
  channel_id bigint NOT NULL,
  channel_name varchar(255),
  channel_type bigint,
  upstream_type varchar(32),
  local_cost numeric,
  upstream_cost numeric,
  profit numeric,
  upstream_balance numeric,
  status varchar(32),
  reason text,
  finalized_at bigint,
  reason_category varchar(32),
  note text,
  manual_upstream_cost numeric,
  handled_at bigint,
  created_at bigint,
  updated_at bigint
);
-- 兼容旧版 v2 脚本或早期实例的幂等补齐
ALTER TABLE channel_reconcile_daily
  ADD COLUMN IF NOT EXISTS reason_category varchar(32),
  ADD COLUMN IF NOT EXISTS note text,
  ADD COLUMN IF NOT EXISTS manual_upstream_cost numeric,
  ADD COLUMN IF NOT EXISTS handled_at bigint;
CREATE UNIQUE INDEX IF NOT EXISTS idx_channel_reconcile_daily_date_channel
  ON channel_reconcile_daily (date, channel_id);
CREATE INDEX IF NOT EXISTS idx_channel_reconcile_daily_date
  ON channel_reconcile_daily (date);

-- ---------------------------------------------------------------------------
-- 8. 渠道对账：上游密钥轮换留痕
--    fingerprint = sha256 前 8 字节 hex（16 位），不含明文
--    key_masked  = 掩码后的密钥，仅用于人工识别
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS channel_reconcile_key_history (
  id bigserial PRIMARY KEY,
  channel_id bigint NOT NULL,
  fingerprint varchar(32) NOT NULL,
  key_masked varchar(64),
  first_seen_at bigint,
  last_seen_at bigint
);
-- 与模型索引名保持一致；若旧版 v2 脚本已执行过，先建标准索引再移除旧索引
CREATE UNIQUE INDEX IF NOT EXISTS idx_channel_reconcile_key
  ON channel_reconcile_key_history (channel_id, fingerprint);
CREATE INDEX IF NOT EXISTS idx_channel_reconcile_key_first_seen
  ON channel_reconcile_key_history (first_seen_at);
DROP INDEX IF EXISTS idx_channel_reconcile_key_history_channel_fp;
-- 旧版 v2 脚本把 fingerprint 建成了 varchar(64)，统一为模型的 varchar(32)
ALTER TABLE channel_reconcile_key_history
  ALTER COLUMN fingerprint TYPE varchar(32);

COMMIT;
