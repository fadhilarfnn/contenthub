# Definisi Status Progres Konten (Dashboard Phase 4)

Dokumen ini menetapkan definisi deterministik untuk **status progres turunan** setiap `MasterContent` pada endpoint read-only `GET /api/v1/dashboard/summary` (kontrak `contracts/openapi.yaml` v1.3.0).

## 1. Sumber Data & Keputusan Tanpa Migrasi SQL

Seluruh metrik dashboard diturunkan **langsung dari skema PostgreSQL yang sudah ada** tanpa menambah kolom atau tabel baru:

- `series`: `id`, `workspace_id`, `name`
- `master_contents`: `id`, `workspace_id`, `series_id`, `title`, `content_type`, `current_validation_run_id`, `updated_at`
- `validation_runs`: `id`, `score`, `passed` (dihubungkan **hanya** melalui `mc.current_validation_run_id`, bukan riwayat lama)
- `drive_assets`: `master_content_id`, `mime_type`

Kolom `master_contents.status` (enum alur kerja Kanban) tetap dipertahankan untuk kompatibilitas editor, namun ringkasan dashboard **tidak** bergantung padanya agar status progres tidak bisa menyimpang dari bukti validasi dan aset video riil.

## 2. Empat Status Turunan (Saling Lepas & Lengkap)

Setiap naskah (`master_contents`) masuk ke tepat satu dari empat status berikut:

| Status Turunan | Label UI | Kondisi SQL / Domain |
| :--- | :--- | :--- |
| `draft` | Draft | `mc.current_validation_run_id IS NULL` (atau baris `validation_runs` yang dirujuk tidak ada) |
| `perlu_perbaikan` | Perlu Perbaikan | `vr.id IS NOT NULL AND vr.passed = FALSE` |
| `tervalidasi` | Tervalidasi | `vr.id IS NOT NULL AND vr.passed = TRUE AND video_asset_count = 0` |
| `siap_unggah` | Siap Unggah | `vr.id IS NOT NULL AND vr.passed = TRUE AND video_asset_count >= 1` |

Dengan `video_asset_count = COUNT(*) FROM drive_assets da WHERE da.master_content_id = mc.id AND LOWER(da.mime_type) LIKE 'video/%'`.

## 3. Keputusan Aman untuk Kasus Ambigu

1. **Naskah diedit setelah pernah divalidasi (skor lama tidak berlaku):**
   - Ketika `script_dsl` atau `content_type` diubah lewat `PATCH /api/v1/contents/{id}`, server mengosongkan `current_validation_run_id` menjadi `NULL`.
   - Dashboard **hanya** membaca `validation_runs` yang dirujuk `current_validation_run_id`. Akibatnya:
     - Naskah yang telah diedit otomatis kembali berstatus `draft` (bukan `tervalidasi` / `siap_unggah`).
     - Skor validasi lama **diabaikan** dari perhitungan `average_validation_score` dan `active_validated_count`.
2. **Aset non-video di `drive_assets`:**
   - Hanya baris dengan `LOWER(mime_type) LIKE 'video/%'` yang dihitung ke `video_asset_count`. Hal ini mencegah aset non-video (mis. `script_md` atau `thumbnail` di masa depan) membuat naskah dianggap `siap_unggah`.
   - Naskah yang sudah memiliki video Drive tetapi validasinya gagal atau sudah diedit tetap berstatus `perlu_perbaikan` atau `draft`, bukan `siap_unggah`.
3. **Seri kosong, naskah tanpa seri, dan rata-rata skor saat data kosong:**
   - Daftar `by_series` menampilkan seluruh seri di workspace (termasuk seri dengan `0` naskah melalui `LEFT JOIN`).
   - Jika terdapat minimal 1 naskah dengan `series_id IS NULL`, naskah tersebut dikelompokkan ke baris `"Tanpa Seri"` (`series_id: null`) agar jumlah seluruh baris `by_series` selalu sama dengan `total_contents`.
   - Jika `active_validated_count = 0`, `average_validation_score` dikembalikan sebagai `null` (bukan `0`) agar tidak menimbulkan kesan palsu bahwa rata-rata skor adalah 0/100.
