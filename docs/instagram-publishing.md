# Riset Integrasi: Unggah Instagram Reels (Adapter Spike)

Dokumen ini mencatat hasil riset dokumentasi resmi Meta untuk mengunggah video **Instagram Reels** melalui **Instagram API with Facebook Login** (aplikasi menggunakan **Facebook Login for Business + System User token**), menggunakan mekanisme **Resumable Uploads**.

> **Status Kelayakan:** **BERLAKU / LAYAK.**
> Mekanisme *Resumable Upload* melalui `rupload.facebook.com` didukung pada **Instagram API with Facebook Login** (`graph.facebook.com`) untuk aplikasi dengan *Facebook Login for Business* dan token System User / Page-linked yang memiliki izin `instagram_content_publish` serta `instagram_basic` / `pages_show_list`.

---

## 1. Host API & Versi

| Keperluan | Host & Endpoint Dasar | Header Autentikasi |
|---|---|---|
| Pembuatan container, polling status, & publish | `https://graph.facebook.com/v22.0` | `Authorization: Bearer <ACCESS_TOKEN>` |
| Unggah biner video (resumable upload) | `https://rupload.facebook.com/ig-api-upload/v22.0/<CONTAINER_ID>` | `Authorization: OAuth <ACCESS_TOKEN>` |

**Keputusan keamanan:**
- Versi default di adapter Go adalah `v22.0` (dapat dioverride lewat env `INSTAGRAM_GRAPH_API_VERSION`).
- Access token **wajib** dikirim lewat HTTP header (`Authorization`), **bukan** lewat query string `?access_token=...`, agar tidak tercetak di log URL/proxy.
- Sebelum mengirim token ke `uri` yang dikembalikan pada Langkah 1, adapter memverifikasi bahwa skema dan host `uri` cocok dengan `rupload.facebook.com` (atau base URL uji di `httptest`).

---

## 2. Urutan 4 Panggilan API

### Langkah 1 — Buat Media Container (Sesi Resumable)
```http
POST https://graph.facebook.com/v22.0/{ig-user-id}/media
Authorization: Bearer <ACCESS_TOKEN>
Content-Type: application/x-www-form-urlencoded

media_type=REELS&upload_type=resumable&caption=<CAPTION_OPSIONAL>
```
**Respons sukses (`200 OK`):**
```json
{
  "id": "17910503208554013",
  "uri": "https://rupload.facebook.com/ig-api-upload/v22.0/17910503208554013"
}
```
Nilai `id` disimpan segera ke kolom `publications.container_id`.

### Langkah 2 — Unggah Biner Video (Streaming dari Google Drive)
Video diambil langsung dari Google Drive API (`GET /drive/v3/files/{fileId}?alt=media&supportsAllDrives=true`) sebagai stream `io.ReadCloser` dan diteruskan langsung ke `rupload.facebook.com` **tanpa ditulis ke disk**.

```http
POST https://rupload.facebook.com/ig-api-upload/v22.0/{container-id}
Authorization: OAuth <ACCESS_TOKEN>
offset: 0
file_size: <TOTAL_BYTES>
Content-Type: application/octet-stream

<raw video binary stream>
```
**Respons sukses (`200 OK`):**
```json
{
  "success": true,
  "message": "Upload successful."
}
```

### Langkah 3 — Polling Status Pemrosesan Container
Karena pemrosesan video bersifat asinkron, adapter memeriksa `status_code` secara berkala hingga bernilai `FINISHED`.

```http
GET https://graph.facebook.com/v22.0/{container-id}?fields=status_code,status
Authorization: Bearer <ACCESS_TOKEN>
```
Nilai `status_code` yang mungkin dikembalikan:
- `IN_PROGRESS` — masih diproses; lanjutkan polling setelah jeda (default 5 detik, maks 60 percobaan).
- `FINISHED` — siap dipublikasikan; lanjut ke Langkah 4.
- `ERROR` — gagal diproses (codec, `moov` atom, durasi, atau stream korup). Hentikan dan simpan status `failed`.
- `EXPIRED` — container kedaluwarsa (tidak dipublikasikan dalam batas waktu Meta). Hentikan dan simpan status `failed`.
- `PUBLISHED` — container sudah dipublikasikan.

### Langkah 4 — Publikasikan Container
```http
POST https://graph.facebook.com/v22.0/{ig-user-id}/media_publish
Authorization: Bearer <ACCESS_TOKEN>
Content-Type: application/x-www-form-urlencoded

creation_id={container-id}
```
**Respons sukses (`200 OK`):**
```json
{
  "id": "18001234567890123"
}
```
Nilai `id` disimpan ke kolom `publications.media_id` dan status diubah menjadi `published`.

---

## 3. Batas & Spesifikasi Teknis Reels

| Parameter | Spesifikasi |
|---|---|
| Format kontainer | MP4 (MPEG-4 Part 14) atau MOV |
| `moov` atom | Wajib di awal file (`-movflags +faststart`) |
| Edit lists | Tidak diperbolehkan |
| Codec video | H.264 atau HEVC (High profile, progressive scan, `yuv420p`, closed GOP) |
| Rasio aspek | Vertikal **9:16** (rekomendasi `1080 × 1920`, lebar minimum `540 px`) |
| Frame rate | Constant Frame Rate (CFR) **23–60 fps** (rekomendasi `30 fps`) |
| Codec audio | AAC-LC, mono atau stereo, sample rate maksimum **48 kHz** |
| Ukuran file maksimum | **300 MB** (batas aman Reels; dokumentasi resumable tertentu menyebut kapasitas lebih tinggi, tetapi 300 MB adalah batas aman yang direkomendasikan) |
| Durasi | **3 detik – 90 detik** (batas aman Reels di API; sebagian akun mendukung lebih lama, namun 3–90 detik adalah standar kompatibilitas lintas akun) |
| Kuota publikasi | Mengikuti batas rate limit Graph API (umumnya 50–100 publikasi per 24 jam per akun Instagram) |
| Panjang caption | Maksimum **2.200 karakter** |

---

## 4. Kode & Pesan Error Utama

| Kode Error / Subcode | Arti | Penanganan Adapter |
|---|---|---|
| `190` (`OAuthException`) | Access token tidak valid, kedaluwarsa, atau dicabut | Catat sebagai `IG_API_190`; tandai publikasi `failed`; jangan pernah log token |
| `10` / `200` | Izin `instagram_content_publish` kurang atau akun bukan Business/Creator tertaut Page | Catat sebagai `IG_API_10` / `IG_API_200`; tandai `failed` |
| `9007` (subcode `2207026`) | *Media ID is not available* / format video tidak didukung | Catat sebagai `IG_API_9007_2207026`; sarankan re-encode H.264 + AAC + `+faststart` |
| `9007` (subcode `2207027`) | Media belum siap saat `media_publish` dipanggil | Pastikan polling benar-benar menunggu `status_code == FINISHED` |
| `2207076` / `ProcessingFailedError` | Gagal memproses video pada pipeline ingestion Meta (umumnya encoding/GOP/audio) | Tercermin pada polling `status_code == ERROR`; catat sebagai `IG_PROCESSING_ERROR` |
| `4` / `17` / `32` / `613` | Rate limit API terlampaui | Catat kode error dan tandai `failed` |

Semua pesan error yang dicatat ke log server maupun tabel `publications` disanitasi (token disensor bila secara tak sengaja muncul, panjang pesan dibatasi, dan header `Authorization` tidak pernah dicatat).

---

## 5. URL Sumber Dokumentasi Resmi Meta

- Instagram Platform — Content Publishing:
  https://developers.facebook.com/docs/instagram-platform/content-publishing
- Instagram API with Facebook Login — Content Publishing:
  https://developers.facebook.com/docs/instagram-platform/instagram-api-with-facebook-login/content-publishing
- Instagram API with Facebook Login — Resumable Uploads:
  https://developers.facebook.com/docs/instagram-platform/instagram-api-with-facebook-login/content-publishing/resumable-uploads
- Reference — IG User Media (`/{ig-user-id}/media`):
  https://developers.facebook.com/docs/instagram-platform/reference/ig-user/media
- Reference — IG User Media Publish (`/{ig-user-id}/media_publish`):
  https://developers.facebook.com/docs/instagram-platform/reference/ig-user/media_publish
- Reference — IG Container (`/{ig-container-id}`):
  https://developers.facebook.com/docs/instagram-platform/reference/ig-container
