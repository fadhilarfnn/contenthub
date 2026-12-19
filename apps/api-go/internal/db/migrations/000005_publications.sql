-- ============================================================
-- File      : 000005_publications.sql
-- Proyek    : ContentHub (apps/api-go/internal/db/migrations)
-- Deskripsi : Tabel publikasi media asinkron (spike Instagram Reels) dengan
--             indeks unik parsial untuk mencegah dobel unggah aktif per aset & platform.
-- ============================================================

CREATE TABLE IF NOT EXISTS publications (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    master_content_id UUID NOT NULL REFERENCES master_contents(id) ON DELETE CASCADE,
    drive_asset_id UUID NOT NULL REFERENCES drive_assets(id) ON DELETE CASCADE,
    platform TEXT NOT NULL CHECK (platform IN ('instagram')),
    status TEXT NOT NULL CHECK (status IN ('queued', 'processing', 'published', 'failed')),
    container_id TEXT,
    media_id TEXT,
    error_code TEXT,
    error_message TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_publications_active_asset_platform
    ON publications(drive_asset_id, platform)
    WHERE status IN ('queued', 'processing');

CREATE INDEX IF NOT EXISTS idx_publications_content_created
    ON publications(master_content_id, created_at DESC);
