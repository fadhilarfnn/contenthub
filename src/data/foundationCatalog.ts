/* ============================================================
 * File      : foundationCatalog.ts
 * Proyek    : ContentHub
 * Deskripsi : Katalog terstruktur docs/references/INDEX.md, contracts/openapi.yaml, & sampel DSL
 * Dibuat    : scaffoldev v0.2.0, 2026-12-16
 * ============================================================ */

import type { VerificationStatus } from '../../apps/web/src/lib/api/openapi.types';

export interface ReferenceCatalogEntry {
  refId: string;
  category: 'Pedagogi' | 'UI Safe Zone' | 'Retensi & Hook';
  title: string;
  authorOrOrg: string;
  year: string;
  sourceUrl: string;
  localPath: string;
  accessedAt: string;
  status: VerificationStatus;
  verificationNotes: string;
  usedIn: string[];
}

export interface OpenApiEndpointItem {
  method: 'GET' | 'POST' | 'PATCH' | 'DELETE';
  path: string;
  tag: 'Auth' | 'Accounts' | 'Library' | 'Validator' | 'Scheduler' | 'Analytics';
  operationId: string;
  summary: string;
  executionBoundary: string;
  responseCode: string;
  schemaRef: string;
}

export interface MonorepoModuleSpec {
  path: string;
  stack: string;
  boundaryRole: string;
  keyFiles: string[];
  cleanCodePrinciple: string;
}

export interface DslScriptPreset {
  id: string;
  label: string;
  contentType: 'education' | 'general' | 'viral';
  description: string;
  script: string;
}

export const REFERENCE_CATALOG: ReferenceCatalogEntry[] = [
  {
    refId: 'REF-EDU-01',
    category: 'Pedagogi',
    title: 'Multimedia Learning (2nd ed.) — Coherence, Signaling, Redundancy, Contiguity & Segmenting',
    authorOrOrg: 'Richard E. Mayer — Cambridge University Press (ISBN 978-0-521-73535-3)',
    year: '2009',
    sourceUrl: 'https://assets.cambridge.org/97805217/35353/frontmatter/9780521735353_frontmatter.pdf',
    localPath: 'docs/references/papers/mayer-2009-multimedia-learning.md',
    accessedAt: '2026-12-16',
    status: 'Verified',
    verificationNotes:
      'PDF frontmatter resmi Cambridge University Press diunduh langsung ke docs/references/papers/mayer-2009-frontmatter.pdf.',
    usedIn: ['contracts/dsl-rules/education.rules.json (RULE-EDU-001..006)'],
  },
  {
    refId: 'REF-UI-01',
    category: 'UI Safe Zone',
    title: 'TikTok Auction In-Feed Ads — Official Standard Version LTR Safe Zone Overlay',
    authorOrOrg: 'TikTok For Business Help Center',
    year: '2026',
    sourceUrl: 'https://ads.tiktok.com/resources/help/article/tiktok-auction-in-feed-ads',
    localPath: 'docs/references/platform-specs/tiktok-safe-zone.md',
    accessedAt: '2026-12-16',
    status: 'Verified',
    verificationNotes:
      'Diekstrak langsung dari kanal alfa Feed.png resmi (2880x5120 -> 1080x1920): Top 240px (12.5%), Bottom 660px (34.38%), Left 120px (11.11%), Right 300px (27.78%).',
    usedIn: ['contracts/dsl-rules/safe-zone.rules.json (RULE-SAFE-TT-001, RULE-SAFE-TT-002)'],
  },
  {
    refId: 'REF-UI-02',
    category: 'UI Safe Zone',
    title: 'About Video Ad Specs — Universal Safe Zones for Vertical Video Ads on YouTube',
    authorOrOrg: 'Google Ads Help / YouTube Help',
    year: '2026',
    sourceUrl: 'https://support.google.com/google-ads/answer/13547298?hl=en',
    localPath: 'docs/references/platform-specs/youtube-shorts-safe-zone.md',
    accessedAt: '2026-12-16',
    status: 'Verified',
    verificationNotes:
      'Diekstrak langsung dari youtubesafezoneoverlay_vertical_final.png resmi (1080x1920): Top 288px (15.0%), Bottom 672px (35.0%), Left 48px (4.44%), Right 192px (17.78%).',
    usedIn: ['contracts/dsl-rules/safe-zone.rules.json (RULE-SAFE-YT-001, RULE-SAFE-YT-002)'],
  },
  {
    refId: 'REF-UI-03',
    category: 'UI Safe Zone',
    title: 'About Text Overlays and the Safe Zone for Ads on Facebook and Instagram (9:16 Reels)',
    authorOrOrg: 'Meta Business Help Centre',
    year: '2026',
    sourceUrl: 'https://www.facebook.com/business/help/980593475366490',
    localPath: 'docs/references/platform-specs/instagram-reels-safe-zone.md',
    accessedAt: '2026-12-16',
    status: '[UNVERIFIED]',
    verificationNotes:
      'Resolusi 1080x1920 & aturan 40% bottom free untuk disclaimer (768px) terverifikasi langsung (RULE-SAFE-IG-001). Estimasi margin standar 14% top / 35% bottom / 6% sides ditandai [UNVERIFIED] karena overlay kuning hanya muncul interaktif di dalam Meta Ads Manager terotentikasi.',
    usedIn: ['contracts/dsl-rules/safe-zone.rules.json (RULE-SAFE-IG-001 Verified, RULE-SAFE-IG-002 [UNVERIFIED])'],
  },
  {
    refId: 'REF-HOOK-01',
    category: 'Retensi & Hook',
    title: 'About the ABCDs of Effective Video Ads & YouTube Shorts (Attention & Direction)',
    authorOrOrg: 'Google / Kantar — Google Ads Help & Think with Google',
    year: '2026',
    sourceUrl: 'https://support.google.com/google-ads/answer/14783551?hl=en',
    localPath: 'docs/references/papers/short-form-hook-retention.md',
    accessedAt: '2026-12-16',
    status: 'Verified',
    verificationNotes:
      'Panduan resmi Google ABCD memverifikasi kewajiban pembuka langsung (Attention) dengan tight framing + audio cue serta arahan penutup (Direction/CTA).',
    usedIn: ['contracts/dsl-rules/hook-stack.rules.json (RULE-HOOK-001, RULE-HOOK-002)'],
  },
  {
    refId: 'REF-HOOK-02',
    category: 'Retensi & Hook',
    title: 'Creative Best Practices for Top-Performing Ads (Opening 3–6s Attention Window)',
    authorOrOrg: 'TikTok For Business Marketing Science',
    year: '2026',
    sourceUrl: 'https://ads.tiktok.com/business/en/blog/creative-best-practices-top-performing-ads',
    localPath: 'docs/references/papers/short-form-hook-retention.md',
    accessedAt: '2026-12-16',
    status: 'Verified',
    verificationNotes:
      'Riset resmi TikTok Marketing Science mengonfirmasi jendela krusial 3–6 detik pertama dengan pemicu audio dan visual simultan.',
    usedIn: ['contracts/dsl-rules/hook-stack.rules.json (RULE-HOOK-003)'],
  },
  {
    refId: 'REF-HOOK-03',
    category: 'Retensi & Hook',
    title: 'Micro-Retention Sub-Window Decomposition (0.0–0.5s / 0.5–1.5s / 1.5–3.0s & Headline Density)',
    authorOrOrg: 'Heuristik Produksi Internal (Sintesis ABCD & TikTok 3s Hook)',
    year: '2026',
    sourceUrl: 'docs/references/papers/short-form-hook-retention.md',
    localPath: 'docs/references/papers/short-form-hook-retention.md',
    accessedAt: '2026-12-16',
    status: '[UNVERIFIED]',
    verificationNotes:
      'Pembagian sub-detik 0.5s/1.5s/3.0s dan batas teks layar <=12 kata ditandai [UNVERIFIED] sebagai GUIDELINE untuk diuji empiris lewat Hook Performance Matrix.',
    usedIn: ['contracts/dsl-rules/hook-stack.rules.json (RULE-HOOK-004, RULE-HOOK-005)'],
  },
];

export const OPENAPI_ENDPOINTS: OpenApiEndpointItem[] = [
  {
    method: 'GET',
    path: '/api/auth/config',
    tag: 'Auth',
    operationId: 'getAuthConfig',
    summary: 'Ambil Google Client ID publik dari env GOOGLE_CLIENT_ID (fail closed bila env auth belum lengkap).',
    executionBoundary: 'server/auth.ts (Public Config)',
    responseCode: '200 OK',
    schemaRef: 'AuthConfigResponse',
  },
  {
    method: 'POST',
    path: '/api/auth/google',
    tag: 'Auth',
    operationId: 'signInWithGoogle',
    summary: 'Verifikasi ID token Google (google-auth-library) + cek ALLOWED_EMAILS, lalu terbitkan cookie sesi HttpOnly Secure.',
    executionBoundary: 'server/auth.ts (OAuth2Client + HMAC-SHA256)',
    responseCode: '200 OK',
    schemaRef: 'AuthSessionResponse',
  },
  {
    method: 'GET',
    path: '/api/auth/me',
    tag: 'Auth',
    operationId: 'getCurrentAuthSession',
    summary: 'Verifikasi cookie sesi aktif dan kembalikan profil pengguna + csrf_token sesi.',
    executionBoundary: 'server/auth.ts (Session Guard)',
    responseCode: '200 OK',
    schemaRef: 'AuthSessionResponse',
  },
  {
    method: 'POST',
    path: '/api/auth/logout',
    tag: 'Auth',
    operationId: 'logoutSession',
    summary: 'Hapus cookie sesi aktif dengan validasi CSRF.',
    executionBoundary: 'server/auth.ts (Session Clear + CSRF)',
    responseCode: '200 OK',
    schemaRef: '{ ok: boolean }',
  },
  {
    method: 'GET',
    path: '/accounts',
    tag: 'Accounts',
    operationId: 'listSocialAccounts',
    summary: 'Ambil daftar akun sosial media dalam workspace beserta status token & limit upload harian.',
    executionBoundary: 'apps/api-go (Stateless PostgreSQL Read)',
    responseCode: '200 OK',
    schemaRef: 'SocialAccount[]',
  },
  {
    method: 'GET',
    path: '/oauth/{platform}/authorize',
    tag: 'Accounts',
    operationId: 'getOAuthAuthorizeUrl',
    summary: 'Bangkitkan URL OAuth2 CSRF-protected untuk Google Drive, YouTube, Instagram, atau TikTok.',
    executionBoundary: 'apps/api-go (Stateless OAuth Guard)',
    responseCode: '200 OK',
    schemaRef: '{ authorize_url, state }',
  },
  {
    method: 'GET',
    path: '/oauth/{platform}/callback',
    tag: 'Accounts',
    operationId: 'handleOAuthCallback',
    summary: 'Tukar kode OAuth2 dan enkripsi access/refresh token dengan AES-256-GCM sebelum simpan.',
    executionBoundary: 'apps/api-go/internal/crypto (TokenVault)',
    responseCode: '200 OK',
    schemaRef: 'SocialAccount',
  },
  {
    method: 'DELETE',
    path: '/accounts/{id}',
    tag: 'Accounts',
    operationId: 'disconnectSocialAccount',
    summary: 'Putuskan akun sosial media dan bersihkan ciphertext token dari vault PostgreSQL.',
    executionBoundary: 'apps/api-go (TokenVault Revoke)',
    responseCode: '204 No Content',
    schemaRef: 'void',
  },
  {
    method: 'GET',
    path: '/dashboard/summary',
    tag: 'Library',
    operationId: 'getDashboardSummary',
    summary: 'Ambil ringkasan progres konten read-only (status turunan, per seri, 5 terakhir diubah, & rata-rata skor validasi aktif).',
    executionBoundary: 'apps/api-go (Single CTE Aggregate Query)',
    responseCode: '200 OK',
    schemaRef: 'DashboardSummaryResponse',
  },
  {
    method: 'GET',
    path: '/series',
    tag: 'Library',
    operationId: 'listSeries',
    summary: 'Ambil daftar pengelompokan Seri Konten pada Pustaka Konten.',
    executionBoundary: 'server/ Express API (PostgreSQL DATABASE_URL)',
    responseCode: '200 OK',
    schemaRef: 'ContentSeries[]',
  },
  {
    method: 'POST',
    path: '/series',
    tag: 'Library',
    operationId: 'createSeries',
    summary: 'Buat Seri Konten baru dan simpan ke PostgreSQL melalui DATABASE_URL.',
    executionBoundary: 'server/ Express API (PostgreSQL series)',
    responseCode: '201 Created',
    schemaRef: 'ContentSeries',
  },
  {
    method: 'GET',
    path: '/contents',
    tag: 'Library',
    operationId: 'listMasterContents',
    summary: 'Baca MasterContent dari PostgreSQL tanpa memanggil Google Drive files.list secara langsung.',
    executionBoundary: 'server/ Express API (PostgreSQL master_contents)',
    responseCode: '200 OK',
    schemaRef: 'MasterContent[]',
  },
  {
    method: 'POST',
    path: '/contents',
    tag: 'Library',
    operationId: 'createMasterContent',
    summary: 'Buat MasterContent baru (mendukung parent_content_id untuk repurposing video panjang).',
    executionBoundary: 'server/ Express API (PostgreSQL master_contents)',
    responseCode: '201 Created',
    schemaRef: 'MasterContent',
  },
  {
    method: 'PATCH',
    path: '/contents/{id}',
    tag: 'Library',
    operationId: 'updateMasterContent',
    summary: 'Perbarui naskah DSL, tipe hook, atau transisi status alur kerja Kanban.',
    executionBoundary: 'server/ Express API (PostgreSQL master_contents)',
    responseCode: '200 OK',
    schemaRef: 'MasterContent',
  },
  {
    method: 'GET',
    path: '/contents/{id}/assets',
    tag: 'Library',
    operationId: 'listContentAssets',
    summary: 'Ambil file_id, mime_type, dan thumbnail_url dari tabel cache drive_assets.',
    executionBoundary: 'apps/api-go/internal/drive (Cached Metadata)',
    responseCode: '200 OK',
    schemaRef: 'DriveAsset[]',
  },
  {
    method: 'GET',
    path: '/social-accounts',
    tag: 'Accounts',
    operationId: 'listManagedSocialAccounts',
    summary: 'Daftar akun sosial media terdaftar tanpa token (id, platform, display_name, status).',
    executionBoundary: 'apps/api-go (PostgreSQL social_accounts)',
    responseCode: '200 OK',
    schemaRef: 'ManagedSocialAccount[]',
  },
  {
    method: 'POST',
    path: '/social-accounts',
    tag: 'Accounts',
    operationId: 'createManagedSocialAccount',
    summary: 'Validasi akun Instagram via Graph API lalu simpan token terenkripsi AES-256-GCM.',
    executionBoundary: 'apps/api-go/internal/secrets + internal/instagram',
    responseCode: '201 Created',
    schemaRef: 'ManagedSocialAccount',
  },
  {
    method: 'DELETE',
    path: '/social-accounts/{id}',
    tag: 'Accounts',
    operationId: 'disableManagedSocialAccount',
    summary: 'Nonaktifkan akun dan hapus token terenkripsi tanpa menghapus riwayat publikasi.',
    executionBoundary: 'apps/api-go (PostgreSQL social_accounts)',
    responseCode: '200 OK',
    schemaRef: 'ManagedSocialAccount',
  },
  {
    method: 'POST',
    path: '/contents/{id}/publications',
    tag: 'Scheduler',
    operationId: 'createContentPublication',
    summary: 'Jadwalkan unggahan video Google Drive tertaut ke akun Instagram Reels terpilih secara asinkron.',
    executionBoundary: 'apps/api-go/internal/secrets + internal/instagram + internal/drive',
    responseCode: '202 Accepted',
    schemaRef: 'PublicationRecord',
  },
  {
    method: 'GET',
    path: '/publications/{id}',
    tag: 'Scheduler',
    operationId: 'getPublicationStatus',
    summary: 'Periksa status proses publikasi Instagram Reels (queued, processing, published, failed).',
    executionBoundary: 'apps/api-go (PostgreSQL publications)',
    responseCode: '200 OK',
    schemaRef: 'PublicationRecord',
  },
  {
    method: 'POST',
    path: '/drive/sync',
    tag: 'Library',
    operationId: 'triggerDriveSync',
    summary: 'Enqueue job worker untuk menyinkronkan perubahan folder Google Drive ke PostgreSQL.',
    executionBoundary: 'cmd/worker (Redis/Asynq Queue)',
    responseCode: '202 Accepted',
    schemaRef: 'AsyncJobReceipt',
  },
  {
    method: 'POST',
    path: '/contents/{id}/validate',
    tag: 'Validator',
    operationId: 'validateContentDsl',
    summary: 'Evaluasi naskah di server lewat WebAssembly packages/dsl-rust terhadap contracts/dsl-rules/*.json dan catat jejak audit ke PostgreSQL.',
    executionBoundary: 'server/dslWasm.ts -> apps/web/src/lib/wasm + validation_runs/issues',
    responseCode: '200 OK',
    schemaRef: 'ValidationRunResult',
  },
  {
    method: 'GET',
    path: '/contents/{id}/validations',
    tag: 'Validator',
    operationId: 'listContentValidations',
    summary: 'Ambil riwayat hasil validasi DSL yang tersimpan di PostgreSQL beserta isu dan sitasi.',
    executionBoundary: 'server/ Express API (PostgreSQL validation_runs + validation_issues)',
    responseCode: '200 OK',
    schemaRef: 'ValidationRunResult[]',
  },
  {
    method: 'POST',
    path: '/variants/{id}/validate-ui',
    tag: 'Validator',
    operationId: 'validateVariantSafeZone',
    summary: 'Dispatch pemeriksaan frame video 9:16 terhadap safe-zone.rules.json ke Python worker.',
    executionBoundary: 'cmd/worker -> services/media-worker-py',
    responseCode: '202 Accepted',
    schemaRef: 'AsyncJobReceipt',
  },
  {
    method: 'POST',
    path: '/variants/batch-schedule',
    tag: 'Scheduler',
    operationId: 'batchScheduleVariants',
    summary: 'Jadwalkan batch upload lintas akun dengan staggered delay acak 15–45 menit.',
    executionBoundary: 'apps/api-go/internal/scheduler + Asynq',
    responseCode: '202 Accepted',
    schemaRef: 'BatchScheduleResponse',
  },
  {
    method: 'GET',
    path: '/jobs/{id}',
    tag: 'Scheduler',
    operationId: 'getAsyncJobStatus',
    summary: 'Periksa status job antrean asinkron (queued, processing, completed, failed).',
    executionBoundary: 'apps/api-go (Asynq Inspector)',
    responseCode: '200 OK',
    schemaRef: 'AsyncJobReceipt',
  },
  {
    method: 'GET',
    path: '/comments',
    tag: 'Scheduler',
    operationId: 'listSocialComments',
    summary: 'Filter komentar negatif/bingung yang memberi sinyal perbaikan blok [ANALOGI] berikutnya.',
    executionBoundary: 'services/media-worker-py -> social_comments',
    responseCode: '200 OK',
    schemaRef: 'SocialComment[]',
  },
  {
    method: 'GET',
    path: '/analytics/overview',
    tag: 'Analytics',
    operationId: 'getAnalyticsOverview',
    summary: 'Diagnostik Micro-Retention Checkpoints (1s, 3s, midpoint, completion) berbasis bukti.',
    executionBoundary: 'apps/api-go/internal/analytics',
    responseCode: '200 OK',
    schemaRef: 'AnalyticsOverview',
  },
  {
    method: 'GET',
    path: '/analytics/hook-matrix',
    tag: 'Analytics',
    operationId: 'getHookPerformanceMatrix',
    summary: 'Perbandingan head-to-head 3s Retention antar tipe hook DSL (open_loop vs proof_first).',
    executionBoundary: 'apps/api-go/internal/analytics',
    responseCode: '200 OK',
    schemaRef: 'HookMatrixRow[]',
  },
  {
    method: 'GET',
    path: '/analytics/series-leaderboard',
    tag: 'Analytics',
    operationId: 'getSeriesLeaderboard',
    summary: 'Benchmark rata-rata Completion Rate per Seri terhadap baseline akun (continue/pivot/pause).',
    executionBoundary: 'apps/api-go/internal/analytics',
    responseCode: '200 OK',
    schemaRef: 'SeriesBenchmarkRow[]',
  },
  {
    method: 'GET',
    path: '/analytics/sentiment-gap',
    tag: 'Analytics',
    operationId: 'getSentimentRetentionGap',
    summary: 'Deteksi video dengan views tinggi tetapi proporsi sentimen negatif tinggi (misaligned hook).',
    executionBoundary: 'apps/api-go/internal/analytics',
    responseCode: '200 OK',
    schemaRef: 'SentimentGapRow[]',
  },
];

export const MONOREPO_MODULES: MonorepoModuleSpec[] = [
  {
    path: 'contracts/',
    stack: 'OpenAPI 3.1 + Declarative JSON Rulesets',
    boundaryRole: 'Single Source of Truth untuk skema endpoint API dan aturan validasi berbasis bukti.',
    keyFiles: [
      'contracts/openapi.yaml',
      'contracts/dsl-rules/education.rules.json',
      'contracts/dsl-rules/hook-stack.rules.json',
      'contracts/dsl-rules/safe-zone.rules.json',
    ],
    cleanCodePrinciple: 'Ruleset as Data & Dependency Inversion — nol aturan validasi di-hardcode di kode engine.',
  },
  {
    path: 'packages/dsl-rust/',
    stack: 'Rust 2021 (WASM + CLI Crate — #![forbid(unsafe_code)])',
    boundaryRole: 'Pure-function AST parser, diagnostik sintaks & evaluator 17 aturan kontrak bebas I/O jaringan dan database.',
    keyFiles: [
      'packages/dsl-rust/Cargo.toml',
      'packages/dsl-rust/src/ast.rs',
      'packages/dsl-rust/src/parser.rs',
      'packages/dsl-rust/src/contracts.rs',
      'packages/dsl-rust/src/rules_script.rs',
      'packages/dsl-rust/src/rules_safe_zone.rs',
      'packages/dsl-rust/src/validator.rs',
      'packages/dsl-rust/src/main.rs',
      'packages/dsl-rust/tests/contract_integration_tests.rs',
    ],
    cleanCodePrinciple: 'Functional Core, Imperative Shell — 1:1 deterministik via WebAssembly di browser maupun server Express.',
  },
  {
    path: 'server.ts & server/',
    stack: 'TypeScript + Express + pg + Rust WASM (Port 3000)',
    boundaryRole: 'REST API OpenAPI v1.1.0, validasi naskah server lewat apps/web/src/lib/wasm, migrasi SQL & koneksi PostgreSQL online (DATABASE_URL).',
    keyFiles: [
      'server.ts',
      'server/app.ts',
      'server/db.ts',
      'server/dslWasm.ts',
      'server/repository.ts',
      'server/validation.ts',
    ],
    cleanCodePrinciple: 'Unified Runtime & Deep Modules — web Vite dan API Express berjalan bersama di port 3000 tanpa proses Go/Rust/PostgreSQL lokal.',
  },
  {
    path: 'apps/api-go/',
    stack: 'Go 1.23 (Referensi Arsitektur & File Migrasi SQL)',
    boundaryRole: 'Menyimpan file migrasi SQL PostgreSQL (000001_init.sql, 000002_validation_details.sql) serta rancangan adapter/worker tahap lanjut.',
    keyFiles: [
      'apps/api-go/internal/db/migrations/000001_init.sql',
      'apps/api-go/internal/db/migrations/000002_validation_details.sql',
      'apps/api-go/internal/crypto/vault.go',
      'apps/api-go/internal/adapter/adapter.go',
      'apps/api-go/internal/scheduler/stagger.go',
    ],
    cleanCodePrinciple: 'Deep Modules (Ousterhout) & Orthogonal Adapters (Hunt & Thomas).',
  },
  {
    path: 'services/media-worker-py/',
    stack: 'Python 3.12 (FastAPI Computational Worker)',
    boundaryRole: 'Pemeriksaan geometri frame UI Safe Zone & inferensi sentimen komentar tanpa akses DB langsung.',
    keyFiles: [
      'services/media-worker-py/app/main.py',
      'services/media-worker-py/app/safe_zone.py',
      'services/media-worker-py/app/sentiment.py',
      'services/media-worker-py/tests/test_worker.py',
    ],
    cleanCodePrinciple: 'Single Responsibility & Strict Isolation — hanya dipanggil internal oleh Go worker.',
  },
  {
    path: 'apps/web/ & src/',
    stack: 'TypeScript Strict + React + Tailwind v4 + Rust WASM',
    boundaryRole: 'Workbench interaktif Validator DSL (WASM aktif) & Safe Zone, Katalog Referensi Primer, dan Eksplorer Kontrak.',
    keyFiles: [
      'apps/web/.ScaffolDev/decisions.yaml',
      'apps/web/src/lib/wasm/contenthub_dsl_bg.wasm',
      'apps/web/src/lib/api/openapi.types.ts',
      'src/lib/dsl/wasmBridge.ts',
      'src/lib/dsl/validator.ts',
      'src/App.tsx',
    ],
    cleanCodePrinciple: 'ScaffolDev Data-Utility Design System — tabular-nums, kontras WCAG AA, tanpa dekorasi semu.',
  },
];

export const DSL_SCRIPT_PRESETS: DslScriptPreset[] = [
  {
    id: 'edu-compliant',
    label: 'Edukasi Patuh CTML Mayer (Skor 100)',
    contentType: 'education',
    description: 'Memenuhi 3 lapis Hook Stack, Analogi setelah Konsep Inti, Signaling, Non-Redundant Text, dan Temporal Contiguity.',
    script: `[HOOK 0.0-3.0s]
visual: Close-up diagram antrean paket data memerah
verbal: Kenapa server API tiba-tiba lambat saat trafik naik?
context: Rahasianya ada di ukuran connection pool database.

[KONSEP_INTI 3.0-12.0s]
Connection pool membatasi jumlah koneksi aktif ke PostgreSQL agar CPU database tidak habis oleh context switching.

[ANALOGI 12.0-22.0s]
Bayangkan kasir minimarket: membuka 200 meja kasir di toko sempit justru membuat antrean macet dibanding 8 kasir cepat yang teratur.

[NARASI 22.0-35.0s]
Gunakan rumus jumlah core CPU dikali dua ditambah satu spindle efektif untuk menentukan batas koneksi optimal pada pool aplikasi Go Anda.

[VISUAL_TEXT 22.0-35.0s]
Rumus Pool: (2 x Core CPU) + 1

[VISUAL_CUE 22.0-35.0s]
Tampilkan highlight hijau dan panah fokus pada grafik throughput di titik 17 koneksi.

[RECAP/CTA 35.0-42.0s]
Simpan rumus pool ini dan tulis ukuran pool produksi Anda di kolom komentar.`,
  },
  {
    id: 'edu-violations',
    label: 'Edukasi Melanggar Mayer (Tanpa Analogi & Redundan)',
    contentType: 'education',
    description: 'Contoh diagnostik: tanpa blok [ANALOGI], teks layar menyalin narasi suara (>60%), kalimat basa-basi pembuka, dan [VISUAL_CUE] tidak sinkron.',
    script: `[HOOK 0.0-3.0s]
Sebelum kita mulai jangan lupa tekan tombol ikuti dulu ya teman-teman!

[KONSEP_INTI 3.0-12.0s]
Indeks B-Tree mempercepat pencarian baris pada tabel besar dalam kompleksitas logaritmik.

[NARASI 12.0-24.0s]
Indeks B-Tree menjaga kunci tetap terurut pada struktur pohon berimbang sehingga mesin database tidak perlu memindai seluruh halaman tabel satu per satu.

[VISUAL_TEXT 12.0-24.0s]
Indeks B-Tree menjaga kunci tetap terurut pada struktur pohon berimbang sehingga mesin database tidak perlu memindai seluruh halaman tabel satu per satu.

[VISUAL_CUE 30.0-36.0s]
Tampilkan cuplikan layar terminal berjalan biasa.`,
  },
  {
    id: 'edu-inline-overlay',
    label: 'Edukasi + Inline [OVERLAY] Tabrakan UI TikTok',
    contentType: 'education',
    description: 'Menguji format timestamp MM:SS dan deklarasi blok [OVERLAY] inline yang menabrak Right Rail & Bottom Caption TikTok.',
    script: `[HOOK 00:00-00:03]
visual: Animasi grafik memori vertikal
verbal: Kenapa worker Python melambat saat memproses ribuan frame?
context: Masalahnya terletak pada salinan buffer berulang di memori.

[KONSEP_INTI 00:03-00:12]
Zero-copy slicing menghindari alokasi ulang piksel sehingga waktu inferensi frame turun signifikan.

[ANALOGI 00:12-00:22]
Seperti menandai halaman buku dengan pembatas kertas dibanding memfotokopi seluruh bab setiap kali ingin membaca ulang.

[NARASI 00:22-00:34]
Gunakan memoryview atau tensor view untuk meneruskan potongan bounding box langsung ke detektor tanpa menyalin array piksel.

[VISUAL_TEXT 00:22-00:34]
Zero-Copy View: 0 Alokasi Ulang

[VISUAL_CUE 00:22-00:34]
Tampilkan panah fokus dan highlight pada blok buffer memori bersama.

[OVERLAY platform=tiktok x=520 y=1180 w=380 h=240]
CTA Overlay Bawah (Tabrakan UI)

[RECAP/CTA 00:34-00:40]
Tulis pipeline media Anda di komentar untuk dibedah episode berikutnya.`,
  },
  {
    id: 'viral-general',
    label: 'Konten Umum / Viral (Hook Stack 0–3s)',
    contentType: 'viral',
    description: 'Skema non-edukasi yang dievaluasi khusus terhadap ruleset Hook Stack & penutup CTA.',
    script: `[HOOK 0.0-2.8s]
visual: Split-screen perbandingan ukuran image Docker 1.2 GB vs 18 MB
verbal: Ukuran container produksi Anda masih di atas satu gigabyte?
context: Pangkas 98 persen ukuran image dalam tiga baris multi-stage build.

[NARASI 3.0-18.0s]
Pisahkan tahap kompilasi toolchain dari image runtime akhir menggunakan base Alpine atau Distroless tanpa membawa compiler ke server produksi.

[VISUAL_TEXT 3.0-18.0s]
Builder Stage -> Runtime Binary 18 MB

[CTA 18.0-23.0s]
Salin template Dockerfile multi-stage dari repositori monorepo kami.`,
  },
];
