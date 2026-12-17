# Spesifikasi Primer UI Safe Zone: TikTok (9:16 Vertical)

- **Ref ID:** `REF-UI-01`
- **Organisasi:** TikTok For Business Help Center
- **Judul Dokumen:** *TikTok Auction In-Feed Ads — Safe Zone & Standard Version (LTR) Overlay Asset*
- **URL Primer:** `https://ads.tiktok.com/resources/help/article/tiktok-auction-in-feed-ads`
- **URL Paket Overlay Resmi:** `https://lf-tt4b.tiktokcdn.com/obj/i18nblog/tt4b_cms/en-US/5jqet0ab9qci-10e7f5Vig4uhAscNP8XPB0.zip` (`In-Feed/Feed.png`)
- **Salinan Aset Lokal:** `docs/references/platform-specs/assets/tiktok-infeed-ltr-safezone-2880x5120.png`
- **Tanggal Akses:** `2026-12-16`
- **Status Verifikasi:** `Verified`

---

## 1. Pengukuran Piksel Langsung dari Bitmap Resmi (`Feed.png`)

File overlay resmi TikTok (`In-Feed-Standard Version LTR`) berdimensi asli **2880 × 5120 piksel** (rasio aspek tepat `9:16`, faktor skala `3/8 = 0.375` terhadap kanvas standar produksi **1080 × 1920 piksel**).

Hasil ekstraksi kanal alfa (`alpha == 0` = area aman bebas antarmuka) pada file `Feed.png`:

| Sisi Margin | Piksel Asli (`2880×5120`) | Konversi Kanvas Standar (`1080×1920`) | Persentase Kanvas | Elemen UI TikTok yang Menutupi |
| :--- | ---: | ---: | ---: | :--- |
| **Top Margin** | `640 px` | **`240 px`** | **`12.50%`** | Tab navigasi atas (*Following / For You*, ikon pencarian, status bar) |
| **Bottom Margin** | `1760 px` | **`660 px`** | **`34.38%`** | Handle akun (`@username`), *caption* multi-baris (hingga 4 baris), ticker audio, & tombol/kartu CTA |
| **Left Margin** | `320 px` | **`120 px`** | **`11.11%`** | Margin tepi kiri & penyangga pemotongan layar (*device crop buffer*) |
| **Right Margin** | `800 px` | **`300 px`** | **`27.78%`** | Kolom tombol interaksi kanan (foto profil kreator, *like*, *comment*, *bookmark*, *share*, piringan audio) |

---

## 2. Kotak Area Aman (*Usable Safe Working Box* pada `1080 × 1920`)

- **Rentang Horizontal (`X`):** `120 px` s/d `780 px` (lebar bersih **`660 px`**)
- **Rentang Vertikal (`Y`):** `240 px` s/d `1260 px` (tinggi bersih **`1020 px`**)

## 3. Catatan Dinamis dari Dokumentasi Resmi TikTok
Dokumentasi resmi TikTok menegaskan bahwa ukuran *safe zone* dapat menyempit lebih lanjut apabila:
1. Panjang *caption* iklan/konten bertambah (mendorong kotak teks bawah ke atas).
2. Konten menggunakan *Anchor link*, *Product Card*, atau *Interactive Add-ons* (membutuhkan template `In-Feed with Anchor-Standard LTR`).
