# ADR-0001: Arsitektur Monorepo Poliglot & Kontrak Deterministik ContentHub

- **Status:** Accepted
- **Tanggal:** 2026-12-16
- **Konteks:** Phase 0 Foundation Initialization

## Keputusan
ContentHub dibangun sebagai monorepo dengan batas modul ketat (*strict module boundaries*):
1. **`contracts/`** menyimpan sumber kebenaran tunggal untuk API (`openapi.yaml`) dan aturan validasi berbasis data (`dsl-rules/*.json`) yang merujuk langsung ke `docs/references/INDEX.md`.
2. **`packages/dsl-rust/`** mengisolasi logika parser & evaluator naskah DSL sebagai *pure functions* bebas I/O jaringan/database sehingga dapat dikompilasi ke WebAssembly (WASM) untuk validasi instan di browser dan binary/library untuk validasi akhir di backend.
3. **`apps/api-go/`** menangani HTTP API stateless (`cmd/api`) dan antrean pekerja konkuren (`cmd/worker` via Redis/Asynq), enkripsi token OAuth AES-256-GCM (`internal/crypto`), sinkronisasi metadata Google Drive (`internal/drive`), penjadwalan berjeda acak (`internal/scheduler`), serta adaptor lintas platform (`internal/adapter`).
4. **`services/media-worker-py/`** menangani komputasi media berat (pemeriksaan frame *UI Safe Zone* via FFmpeg/OpenCV dan analisis sentimen komentar IndoBERT) secara terisolasi tanpa akses langsung ke PostgreSQL.
5. **`apps/web/`** (beserta aplikasi preview interaktif di root workspace untuk lingkungan pengembangan live port 3000) mengikuti standar desain **`scafoldev` (`data-utility`)** dari `https://github.com/rasyiq03/web-dev-skills`.

## Konsekuensi
- Penambahan aturan pedagogi atau spesifikasi *safe zone* baru cukup dilakukan pada `contracts/dsl-rules/*.json` setelah verifikasi sumber di `docs/references/INDEX.md`, tanpa memodifikasi kode parser inti.
- Penambahan platform sosial media baru cukup mengimplementasikan `SocialPlatformAdapter` tanpa menyentuh *scheduler* utama (ortogonalitas).
