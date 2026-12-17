-- ============================================================
-- File      : 000001_init.sql
-- Proyek    : ContentHub
-- Deskripsi : Skema awal PostgreSQL (Token Vault, Pustaka Konten, Drive Cache, Audit DSL, Analitik)
-- Dibuat    : scaffoldev v0.2.0, 2026-12-16
-- ============================================================

CREATE EXTENSION IF NOT EXISTS "pgcrypto";

-- 1. Enum Types
CREATE TYPE platform_type AS ENUM ('youtube', 'instagram', 'tiktok', 'linkedin', 'x', 'threads');

CREATE TYPE content_status AS ENUM (
  'idea',
  'drafting_dsl',
  'validation_passed',
  'production',
  'ui_check',
  'scheduled',
  'published',
  'analyzed',
  'failed'
);

CREATE TYPE validation_severity AS ENUM ('HARD_RULE', 'GUIDELINE');
CREATE TYPE sentiment_label AS ENUM ('positive', 'neutral', 'negative');

-- 2. Workspaces & Multi-Account Token Vault (AES-256-GCM)
CREATE TABLE workspaces (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  name VARCHAR(120) NOT NULL,
  drive_root_folder_id VARCHAR(128),
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE social_accounts (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
  platform platform_type NOT NULL,
  account_handle VARCHAR(120) NOT NULL,
  external_account_id VARCHAR(128) NOT NULL,
  encrypted_access_token TEXT NOT NULL,
  encrypted_refresh_token TEXT,
  token_expires_at TIMESTAMPTZ,
  daily_upload_limit INT NOT NULL DEFAULT 5,
  is_active BOOLEAN NOT NULL DEFAULT TRUE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  UNIQUE (workspace_id, platform, external_account_id)
);

-- 3. Pustaka Konten (Series -> MasterContent -> PlatformVariant) & Drive Metadata Cache
CREATE TABLE series (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
  name VARCHAR(150) NOT NULL,
  description TEXT,
  drive_folder_id VARCHAR(128),
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE master_contents (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
  series_id UUID REFERENCES series(id) ON DELETE SET NULL,
  parent_content_id UUID REFERENCES master_contents(id) ON DELETE SET NULL,
  title VARCHAR(200) NOT NULL,
  content_type VARCHAR(50) NOT NULL DEFAULT 'education',
  hook_type VARCHAR(60),
  script_dsl TEXT NOT NULL DEFAULT '',
  status content_status NOT NULL DEFAULT 'idea',
  drive_folder_id VARCHAR(128),
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE drive_assets (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  master_content_id UUID NOT NULL REFERENCES master_contents(id) ON DELETE CASCADE,
  drive_file_id VARCHAR(128) NOT NULL UNIQUE,
  file_name VARCHAR(255) NOT NULL,
  asset_role VARCHAR(50) NOT NULL,
  mime_type VARCHAR(100) NOT NULL,
  file_size_bytes BIGINT,
  thumbnail_url TEXT,
  checksum_md5 VARCHAR(64),
  last_synced_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE platform_variants (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  master_content_id UUID NOT NULL REFERENCES master_contents(id) ON DELETE CASCADE,
  social_account_id UUID NOT NULL REFERENCES social_accounts(id) ON DELETE CASCADE,
  drive_asset_id UUID REFERENCES drive_assets(id) ON DELETE SET NULL,
  caption TEXT,
  hashtags TEXT[],
  scheduled_at TIMESTAMPTZ,
  published_at TIMESTAMPTZ,
  external_post_id VARCHAR(128),
  external_post_url TEXT,
  status content_status NOT NULL DEFAULT 'drafting_dsl',
  last_error TEXT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 4. DSL & UI Validation Logs (Evidence-Linked & Auditable)
CREATE TABLE validation_runs (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  master_content_id UUID NOT NULL REFERENCES master_contents(id) ON DELETE CASCADE,
  validator_type VARCHAR(20) NOT NULL,
  ruleset_version VARCHAR(30) NOT NULL,
  score INT NOT NULL CHECK (score >= 0 AND score <= 100),
  passed BOOLEAN NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE validation_issues (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  validation_run_id UUID NOT NULL REFERENCES validation_runs(id) ON DELETE CASCADE,
  rule_id VARCHAR(50) NOT NULL,
  severity validation_severity NOT NULL,
  line_start INT,
  line_end INT,
  message TEXT NOT NULL,
  citation TEXT NOT NULL,
  reference_path VARCHAR(255) NOT NULL
);

-- 5. Analytics Snapshots & Comments Sentiment
CREATE TABLE analytics_snapshots (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  platform_variant_id UUID NOT NULL REFERENCES platform_variants(id) ON DELETE CASCADE,
  captured_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  views BIGINT NOT NULL DEFAULT 0,
  likes BIGINT NOT NULL DEFAULT 0,
  comments_count BIGINT NOT NULL DEFAULT 0,
  shares BIGINT NOT NULL DEFAULT 0,
  saves BIGINT NOT NULL DEFAULT 0,
  retention_1s NUMERIC(5,2),
  retention_3s NUMERIC(5,2),
  retention_midpoint NUMERIC(5,2),
  completion_rate NUMERIC(5,2),
  avg_watch_time_sec NUMERIC(8,2)
);

CREATE TABLE social_comments (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  platform_variant_id UUID NOT NULL REFERENCES platform_variants(id) ON DELETE CASCADE,
  external_comment_id VARCHAR(128) NOT NULL,
  author_name VARCHAR(150),
  body TEXT NOT NULL,
  sentiment sentiment_label NOT NULL DEFAULT 'neutral',
  sentiment_confidence NUMERIC(4,3),
  flagged_for_dsl_review BOOLEAN NOT NULL DEFAULT FALSE,
  commented_at TIMESTAMPTZ,
  UNIQUE (platform_variant_id, external_comment_id)
);

CREATE INDEX idx_master_contents_workspace_status ON master_contents(workspace_id, status);
CREATE INDEX idx_platform_variants_schedule ON platform_variants(status, scheduled_at) WHERE status = 'scheduled';
CREATE INDEX idx_analytics_variant_time ON analytics_snapshots(platform_variant_id, captured_at DESC);
CREATE INDEX idx_comments_variant_sentiment ON social_comments(platform_variant_id, sentiment);
