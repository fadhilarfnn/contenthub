# Spesifikasi Primer UI Safe Zone: YouTube Shorts (9:16 Vertical)

- **Ref ID:** `REF-UI-02`
- **Organisasi:** Google Ads Help / YouTube Help
- **Judul Dokumen:** *About video ad specs — Universal safe zones for video ads on YouTube*
- **URL Primer:** `https://support.google.com/google-ads/answer/13547298?hl=en`
- **URL Overlay Resmi Google:** `https://services.google.com/fh/files/misc/youtubesafezoneoverlay_vertical_final.png`
- **Salinan Aset Lokal:** `docs/references/platform-specs/assets/youtube-shorts-safezone-1080x1920.png`
- **Tanggal Akses:** `2026-12-16`
- **Status Verifikasi:** `Verified`

---

## 1. Spesifikasi Resolusi & Format Resmi
Berdasarkan tabel *Specs for all YouTube formats and campaign types* (`answer/13547298`):
- **Resolusi Rekomendasi (Full HD):** `1080 × 1920 px` (rasio aspek vertikal `9:16`).
- **Resolusi Minimum HD / SD:** `720 × 1280 px` (HD) / `480 × 640 px` (SD — tidak direkomendasikan).

---

## 2. Pengukuran Piksel Langsung dari Bitmap Resmi (`youtubesafezoneoverlay_vertical_final.png`)

File overlay vertikal resmi Google berdimensi asli **1080 × 1920 piksel** (RGBA). Hasil ekstraksi jendela transparan (`alpha == 0`) dari aset resmi tersebut:

| Sisi Margin | Piksel (`1080×1920`) | Persentase Kanvas | Elemen UI YouTube Shorts yang Menutupi |
| :--- | ---: | ---: | :--- |
| **Top Margin** | **`288 px`** | **`15.00%`** | Bar kontrol atas (pencarian, kamera, menu opsi, label *Subscriptions/Shorts*) |
| **Bottom Margin** | **`672 px`** | **`35.00%`** | Nama channel, tombol *Subscribe*, judul/deskripsi Shorts, tautan video terkait, & trek audio |
| **Left Margin** | **`48 px`** | **`4.44%`** | Penyangga tepi kiri layar perangkat seluler |
| **Right Margin** | **`192 px`** | **`17.78%`** | Kolom aksi kanan (*Like*, *Dislike*, *Comments*, *Share*, *Remix*, & thumbnail audio) |

---

## 3. Kotak Area Aman (*Usable Safe Working Box* pada `1080 × 1920`)

- **Rentang Horizontal (`X`):** `48 px` s/d `888 px` (lebar bersih **`840 px`**)
- **Rentang Vertikal (`Y`):** `288 px` s/d `1248 px` (tinggi bersih **`960 px`**)
