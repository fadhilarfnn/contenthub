-- ============================================================
-- File      : 000004_master_contents_version.sql
-- Proyek    : ContentHub
-- Deskripsi : Tambah kolom version untuk optimistic locking pada master_contents
--             agar lost update antar-user ditolak dengan HTTP 409
-- Dibuat    : scaffoldev v0.2.0, 2026-12-17
-- ============================================================

ALTER TABLE master_contents
  ADD COLUMN IF NOT EXISTS version INTEGER NOT NULL DEFAULT 1;
