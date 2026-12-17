-- ============================================================
-- File      : 000003_current_validation_run.sql
-- Proyek    : ContentHub
-- Deskripsi : Lacak validation_run aktif untuk versi script_dsl & content_type saat ini
--             agar perubahan naskah/skema tidak menampilkan skor validasi lama
-- Dibuat    : scaffoldev v0.2.0, 2026-12-16
-- ============================================================

ALTER TABLE master_contents
  ADD COLUMN IF NOT EXISTS current_validation_run_id UUID REFERENCES validation_runs(id) ON DELETE SET NULL;

UPDATE master_contents mc
SET current_validation_run_id = vr.id
FROM (
  SELECT DISTINCT ON (master_content_id) id, master_content_id, created_at
  FROM validation_runs
  ORDER BY master_content_id, created_at DESC
) vr
WHERE mc.id = vr.master_content_id
  AND mc.current_validation_run_id IS NULL
  AND mc.updated_at <= vr.created_at + INTERVAL '2 seconds';
