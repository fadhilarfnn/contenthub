# AGENT.md — ContentHub Architecture & Engineering Rules

## 1. Tujuan Sistem
Aplikasi Content Management multi-akun dan multi-platform dengan:
- **Dashboard analitik berbasis bukti** (*Micro-Retention Checkpoints*, *Hook Performance Matrix*, *Content Series Benchmark*, *Sentiment-to-Retention Gap*).
- **Pustaka Konten** (`Series` -> `MasterContent` -> `PlatformVariant`) dengan dukungan *repurposing pipeline* (`parent_content_id`).
- **Google Drive sebagai storage aset utama** (hanya metadata, `file_id`, `mime_type`, dan `thumbnail_url` yang disimpan di PostgreSQL).
- **DSL Validator deterministik** (memuat aturan pedagogi Richard E. Mayer, *Hook Stack* 0–3 detik, dan *Platform Safe Zone*) dengan *citation metadata* yang dapat diaudit.
- **Automation Worker** (*batch upload* terjadwal dengan *staggered delay*, manajemen komentar, dan klasifikasi sentimen lokal).

## 2. Arsitektur & Batas Modul (Strict Boundaries)
- **Single Source of Truth API:** Semua perubahan endpoint di backend (Express `server.ts`, `server/` maupun Go `apps/api-go/`) WAJIB memperbarui `contracts/openapi.yaml` terlebih dahulu, lalu menyinkronkan tipe di `apps/web/src/lib/api/openapi.types.ts`. Dilarang menulis tipe request/response manual yang menyimpang dari kontrak OpenAPI.
- **Unified Runtime (`npm run dev` & `npm run dev:go`):** Perintah `npm run dev` (`tsx server.ts`) menyalakan frontend Vite + React dan REST API Express secara bersamaan di port `3000`. Perintah `npm run dev:go` (`scripts/dev-go.mjs`) menyalakan backend Go (`apps/api-go/cmd/api`) di port `8080` dan frontend Vite di port `3000` dengan proxy `/api` dan `/healthz` ke Go (`VITE_API_PROXY_TARGET`). Backend Express tetap dipertahankan.
- **DSL Logic Isolation (WASM & Rust CLI):** Semua parsing dan evaluasi naskah berasal dari `packages/dsl-rust` yang dikompilasi ke WebAssembly (`apps/web/src/lib/wasm/contenthub_dsl_bg.wasm`) untuk browser/Express (`server/dslWasm.ts`) serta binary CLI `contenthub-dsl-cli` untuk backend Go (`apps/api-go/internal/dsl/runner.go`). Dilarang menulis ulang aturan validasi di Go maupun TypeScript.
- **Ruleset as Data:** Dilarang melakukan *hardcode* aturan validasi, bobot, batas piksel, atau sitasi di dalam file `.rs`, `.ts`, `.go`, atau `.py`. Semua aturan wajib dibaca langsung dari `contracts/dsl-rules/*.json`.
- **PostgreSQL Online & Migrasi Otomatis:** Koneksi database menggunakan variabel lingkungan `DATABASE_URL` (PostgreSQL online) melalui `server/db.ts` (Express) maupun `apps/api-go/internal/db` (Go) dengan query terparameterisasi 100% dan menjalankan file migrasi SQL eksisting (`apps/api-go/internal/db/migrations/*.sql`) secara idempoten. Bila `DATABASE_URL` belum diatur atau database tidak terjangkau, server tetap hidup dan mengembalikan HTTP `503` (`DATABASE_UNAVAILABLE`) agar antarmuka web serta Validator WASM lokal tetap dapat dibuka.
- **Direktori Referensi/Tahap Lanjut (`apps/api-go/cmd/worker`, `services/media-worker-py/`):** Tetap dipertahankan sebagai cetak biru arsitektur worker/adapter multi-platform (Token Vault AES-256-GCM, `SocialPlatformAdapter`, Asynq queue, pemeriksaan frame video) tanpa dijalankan pada runtime dev/produksi utama saat ini.

## 3. Aturan Keamanan & Storage
- **Autentikasi Google & Fail-Closed Access Control:**
  - Login aplikasi menggunakan **Google Identity Services** (tombol *Sign in with Google*, mode popup). Server membaca `GOOGLE_CLIENT_ID` dari env dan mengirimkannya ke frontend lewat endpoint publik `GET /api/auth/config`.
  - Verifikasi ID token Google dilakukan di server (`server/auth.ts`) menggunakan `google-auth-library` (memeriksa tanda tangan kriptografis, `aud`, `iss`, `exp`, serta mewajibkan `email_verified === true`).
  - Hanya email yang tercantum di env `ALLOWED_EMAILS` (dipisah koma, abaikan spasi dan huruf besar/kecil) yang diizinkan masuk dengan hak akses setara; email lain ditolak dengan HTTP `403` (`"Email ini belum terdaftar"`).
  - Sesi disimpan dalam cookie bertanda tangan HMAC-SHA256 menggunakan env `SESSION_SECRET` dengan atribut `HttpOnly`, `Secure`, `SameSite=None`, dan masa berlaku terbatas. Seluruh permintaan pengubah data (`POST`, `PUT`, `PATCH`, `DELETE`) dilindungi dari CSRF melalui validasi `Origin` + header `X-CSRF-Token` yang terikat pada sesi.
  - Seluruh endpoint `/api/v1/*` wajib terautentikasi di server (mengembalikan HTTP `401` bila belum login). Jika salah satu dari `GOOGLE_CLIENT_ID`, `ALLOWED_EMAILS`, atau `SESSION_SECRET` kosong, sistem wajib **fail closed** (menolak akses tanpa nilai default, tanpa bypass dev, dan tidak pernah mencetak nilai secret).
- **Token Vault:** Semua OAuth `access_token` dan `refresh_token` akun sosial media dan Google Drive WAJIB dienkripsi dengan **AES-256-GCM** sebelum disimpan ke PostgreSQL.
- **Google Drive Read-Only Integration (`apps/api-go/internal/drive`):**
  - Klien Google Drive di backend Go (`apps/api-go/internal/drive/client.go`) bersifat **baca saja** menggunakan kredensial service account dari env `GOOGLE_APPLICATION_CREDENTIALS` dengan scope `https://www.googleapis.com/auth/drive.readonly`, dibatasi pada folder env `GOOGLE_DRIVE_FOLDER_ID`.
  - `GET /api/v1/drive/files` hanya mengambil metadata video (`id`, `name`, `size_bytes`, `mime_type`, `modified_time`) di dalam `GOOGLE_DRIVE_FOLDER_ID` tanpa mengunduh file video.
  - `POST /api/v1/contents/{id}/assets` wajib memverifikasi langsung ke Google Drive API bahwa file yang ditautkan berada di dalam `GOOGLE_DRIVE_FOLDER_ID` (`parents` memuat `GOOGLE_DRIVE_FOLDER_ID`) dan bertipe `video/*` (menolak file di luar folder dengan HTTP `403` `DRIVE_FILE_OUTSIDE_FOLDER` dan file non-video dengan HTTP `400` `DRIVE_NON_VIDEO_FILE`), lalu menyimpan metadata terverifikasi ke `drive_assets` dengan *optimistic locking* berbasis `version` (`409` `VERSION_CONFLICT` / `ASSET_ALREADY_LINKED`).
  - **Fail Closed:** Jika `GOOGLE_APPLICATION_CREDENTIALS` atau `GOOGLE_DRIVE_FOLDER_ID` kosong, atau file kunci JSON tidak terbaca/tidak valid, endpoint Drive mengembalikan HTTP `503` (`DRIVE_NOT_CONFIGURED`) tanpa membocorkan isi kunci ke log atau respons, sementara server dan fitur lain tetap berjalan.
  - Bagian UI **"Video Drive"** pada detail naskah Pustaka Konten memuat aset tertaut dari PostgreSQL (`GET /api/v1/contents/{id}/assets`), hanya memanggil `GET /api/v1/drive/files` saat tombol **Pilih dari Drive** diklik, dan tidak pernah menampilkan kunci, token, atau ID folder Google Drive.
- **Dashboard Progres Konten (Phase 4 Awal — Read-Only):**
  - Endpoint `GET /api/v1/dashboard/summary` (kontrak `contracts/openapi.yaml` v1.3.0, wajib login, GET tanpa CSRF) di backend Go (`apps/api-go/internal/library/repository.go`) mengeksekusi **satu query agregat CTE** tanpa N+1 dan tanpa migrasi SQL baru.
  - Status progres tiap naskah diturunkan secara deterministik menjadi `draft`, `perlu_perbaikan`, `tervalidasi`, atau `siap_unggah` berdasarkan `mc.current_validation_run_id`, `validation_runs.passed`, dan jumlah aset `drive_assets` bertipe `video/*` (lihat `docs/dashboard-progress-status.md`). Skor validasi lama yang sudah tidak berlaku diabaikan dari rata-rata skor.
  - Halaman **Dashboard Progres** (`src/components/DashboardSection.tsx`) menjadi tampilan awal setelah login dan menautkan daftar 5 naskah terakhir diubah langsung ke detail naskah di Pustaka Konten.
- **Multi-Akun Sosial Media & Unggah Instagram Reels (Kontrak OpenAPI v1.5.0):**
  - Dokumentasi riset resmi Meta (host `graph.facebook.com/v22.0`, resumable upload `rupload.facebook.com`, batas ukuran/durasi Reels, dan kode error) berada di `docs/instagram-publishing.md`.
  - Paket `apps/api-go/internal/secrets` mengenkripsi token akun sosial media dengan **AES-256-GCM** (stdlib Go, nonce acak 12 byte per enkripsi) memakai kunci base64 tepat 32 byte dari env `TOKEN_ENCRYPTION_KEY` (**fail closed** `503 SOCIAL_ACCOUNTS_NOT_CONFIGURED` bila kosong atau tidak valid).
  - Migrasi SQL `000006_social_accounts_and_publications.sql` menyesuaikan tabel `social_accounts` (`display_name`, `token_ciphertext BYTEA`, `token_nonce BYTEA`, `status`: `'active'|'disabled'`, `UNIQUE(platform, external_account_id)`) dan menambahkan FK `social_account_id` pada `publications` dengan indeks unik aktif per `(drive_asset_id, platform, social_account_id)` agar satu video dapat diunggah ke beberapa akun berbeda.
  - Endpoint manajemen akun (wajib login; mutasi wajib CSRF, token tidak pernah dikembalikan atau dicatat di log): `GET /api/v1/social-accounts`, `POST /api/v1/social-accounts` (validasi langsung via `GET {id}?fields=username` ke Instagram sebelum menyimpan terenkripsi), dan `DELETE /api/v1/social-accounts/{id}` (set `disabled` dan kosongkan token; publikasi lama tetap tersimpan).
  - `apps/api-go/internal/instagram` tidak lagi membaca env `INSTAGRAM_TEST_*`; kredensial (`AccountID` + `AccessToken`) dikirim per panggilan setelah didekripsi di memori saat unggah berlangsung. Token dikirim lewat HTTP header (`Authorization: Bearer` / `Authorization: OAuth`), dan video di-stream langsung dari Google Drive (`alt=media`) ke `rupload.facebook.com` tanpa ditulis ke disk.
  - Endpoint `POST /api/v1/contents/{id}/publications` mewajibkan `account_id` (UUID), menolak naskah yang belum berstatus `siap_unggah` (`409 CONTENT_NOT_READY_TO_PUBLISH`), akun tidak ditemukan (`404 SOCIAL_ACCOUNT_NOT_FOUND`), akun nonaktif (`409 SOCIAL_ACCOUNT_DISABLED`), aset non-video (`400 INVALID_ASSET_TYPE`), aset milik naskah lain (`404 ASSET_NOT_FOUND`), serta dobel unggah aktif pada akun yang sama (`409 PUBLICATION_ALREADY_ACTIVE`), dan mengembalikan `202 Accepted` untuk dipantau lewat `GET /api/v1/publications/{id}`.
  - Saat server startup, `FailStaleActivePublications` menandai baris `publications` berstatus `queued`/`processing` yang `updated_at`-nya lebih tua dari 15 menit menjadi `failed` dengan `error_code = INTERRUPTED`.
  - Frontend menyediakan tab **"Akun Sosial"** (`src/components/SocialAccountsSection.tsx`) untuk menambah/menghapus akun Instagram (token dikosongkan dari state setelah simpan) dan dropdown pilih akun aktif pada form unggah di bagian **"Video Drive"** (`src/components/DriveAssetsSection.tsx`).
- **Staggered Upload:** *Batch upload* ke multi-akun wajib menyertakan jeda acak (*staggered delay* 15–45 menit) yang dikonfigurasi di `internal/scheduler/` untuk menghindari *rate-limit* atau *spam flag*.

## 4. Konvensi Kualitas Kode per Bahasa
- **TypeScript (Frontend & Express Backend):** Mode `strict: true` (`tsc --noEmit` tanpa `any` implisit). Backend Express (`server/`) wajib memisahkan autentikasi & proteksi CSRF (`auth.ts`), validasi domain (`validation.ts`), jembatan WASM (`dslWasm.ts`), koneksi/migrasi DB (`db.ts`), repository SQL terparameterisasi (`repository.ts`), dan router HTTP (`app.ts`).
- **Rust:** Pertahankan `packages/dsl-rust` bebas dari I/O jaringan atau koneksi database (*pure function*) agar hasil kompilasi WASM di `apps/web/src/lib/wasm/` berjalan identik di Node.js maupun browser.
- **Go / Python:** Kode backend Go di `apps/api-go/` wajib mematuhi *explicit error wrapping*, validasi input ketat sesuai kontrak OpenAPI, dan pemisahan interface agar pengujian otomatis tidak menyentuh `DATABASE_URL` atau Google Drive API produksi. Modul Python (`services/media-worker-py/`) bila diaktifkan tetap mematuhi batas isolasi tanpa akses langsung antar-service.

## 5. Evidence-First & Autonomous Source Verification
- **No Unverified Claims:** Dilarang menulis aturan validasi (`contracts/dsl-rules/*.json`), rumus metrik analitik, atau spesifikasi batas platform (*safe zone*, *rate limit*, OAuth scope) berdasarkan asumsi/memori internal semata.
- **Auto-Fetch & Download Protocol:** Jika sebuah aturan, rumus, atau spesifikasi teknis belum memiliki rujukan yang jelas di `docs/references/`:
  1. Agent WAJIB mencari sumber primer yang kredibel (dokumentasi resmi platform, jurnal/buku ilmiah peer-reviewed, atau standar industri).
  2. Unduh/simpan dokumen referensi (PDF resmi, aset overlay resmi, atau markdown hasil ekstraksi dokumentasi primer) ke dalam `docs/references/papers/` atau `docs/references/platform-specs/`.
  3. Catat metadata lengkapnya di `docs/references/INDEX.md` (Ref ID, Kategori, Judul, Penulis/Organisasi, Tahun, URL Asli, File Lokal, Tanggal Akses, Status Verifikasi, dan pemakaian di codebase).
  4. Jika sumber primer tidak dapat diakses/diunduh secara penuh tanpa otentikasi interaktif, agent WAJIB menandai aturan/parameter tersebut sebagai `[UNVERIFIED]` di `docs/references/INDEX.md` serta metadata aturan terkait.
- **Citation Mapping:** Setiap entri aturan di `contracts/dsl-rules/*.json` wajib menyertakan field `citation` dan `reference_path` yang mengarah ke file di `docs/references/`.

## 6. Clean Code & Software Engineering Literature Standards
Setiap kode yang dihasilkan di seluruh monorepo (`apps/`, `packages/`, `services/`) WAJIB mematuhi prinsip rekayasa perangkat lunak standar berikut:
- **Robert C. Martin — *Clean Code* & *Clean Architecture***
  - **Penamaan Deskriptif:** Nama fungsi, variabel, dan tipe harus mencerminkan *intent* bisnis tanpa singkatan ambigu.
  - **Small & Single-Responsibility Functions:** Satu fungsi mengerjakan satu tugas utama (*Do One Thing*) dan ringkas tanpa *deep nesting* (gunakan *early return / guard clauses*).
  - **Dependency Rule:** Dependensi selalu mengarah ke dalam (lapisan domain/core logic tidak boleh bergantung langsung pada framework HTTP, database driver, atau SDK pihak ketiga).
- **Martin Fowler — *Refactoring: Improving the Design of Existing Code***
  - Hindari duplikasi logika (*DRY*) pada batas yang masuk akal, dan pecah fungsi panjang (*Long Function*) atau parameter berlebihan (*Long Parameter List*) menjadi struct/DTO yang eksplisit.
- **John Ousterhout — *A Philosophy of Software Design***
  - Rancang *deep modules*: antarmuka (interface/API) sesederhana mungkin, sementara kompleksitas teknis (enkripsi AES-256-GCM, *staggered jitter*, retry, caching Drive) disembunyikan rapi di dalam implementasi modul.
- **Andrew Hunt & David Thomas — *The Pragmatic Programmer***
  - Terapkan **Orthogonality**: perubahan pada satu `SocialPlatformAdapter` (misal TikTok) tidak boleh memengaruhi adapter lain atau *core scheduler*.
- **Error Handling & Testability:**
  - Tidak ada *silent failure* atau blok `catch` kosong.
  - Setiap *business logic* inti wajib disertai *unit test* deterministik yang menguji *happy path*, *boundary cases*, dan *error cases*.

## 7. Required Agent Skill & Scaffolding Standard
- **Primary Skill:** Agent WAJIB menggunakan skill **`scafoldev`** (`scaffoldev` v0.2.0: `web-build` & `web-design`) dari repositori resmi **`https://github.com/rasyiq03/web-dev-skills`** sebagai standar utama untuk proses *scaffolding* proyek, pembuatan struktur direktori/modul baru, pencatatan keputusan desain (`.ScaffolDev/`), dan *boilerplate generation* di monorepo ini.
- **Kepatuhan Eksekusi:**
  1. Sebelum membuat struktur folder, modul backend/frontend, atau file konfigurasi baru, muat dan ikuti instruksi serta konvensi dari skill **`scafoldev`** (`https://github.com/rasyiq03/web-dev-skills`).
  2. Jika skill `scafoldev` belum terpasang di environment lokal agent, agent WAJIB mengambilnya dari `https://github.com/rasyiq03/web-dev-skills` (dan menautkannya ke `.agents/skills/` atau melaporkan langkah instalasinya) sebelum memulai *scaffolding*.
  3. Pastikan seluruh hasil *scaffolding* tetap mematuhi batas arsitektur pada Bagian 2 (`AGENT.md`), standar *Evidence-First* (Bagian 5), dan *Clean Code* (Bagian 6).
