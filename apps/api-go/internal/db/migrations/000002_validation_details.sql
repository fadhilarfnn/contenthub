-- ============================================================
-- File      : 000002_validation_details.sql
-- Proyek    : ContentHub
-- Deskripsi : Tambah kolom audit detail Rust DSL & seed workspace lokal default (idempoten)
-- Dibuat    : scaffoldev v0.2.0, 2026-12-16
-- ============================================================

ALTER TABLE validation_issues
  ADD COLUMN IF NOT EXISTS rule_name VARCHAR(200) NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS verification_status VARCHAR(20) NOT NULL DEFAULT 'Verified',
  ADD COLUMN IF NOT EXISTS measured_detail TEXT;

INSERT INTO workspaces (id, name)
VALUES ('00000000-0000-0000-0000-000000000001', 'ContentHub Default Workspace')
ON CONFLICT (id) DO NOTHING;

CREATE INDEX IF NOT EXISTS idx_series_workspace_created ON series(workspace_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_validation_runs_content_created ON validation_runs(master_content_id, created_at DESC);
