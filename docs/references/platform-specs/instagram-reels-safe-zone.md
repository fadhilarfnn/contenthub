# Spesifikasi Primer UI Safe Zone: Instagram Reels & Meta 9:16

- **Ref ID:** `REF-UI-03`
- **Organisasi:** Meta Business Help Centre
- **Judul Dokumen:**
  1. *About text overlays and the Safe Zone for ads on Facebook and Instagram*
  2. *Design requirements for Instagram Stories ads (9:16 Unified Vertical Format)*
- **URL Primer:**
  1. `https://www.facebook.com/business/help/980593475366490`
  2. `https://www.facebook.com/business/help/2222978001316177`
- **Tanggal Akses:** `2026-12-16`
- **Status Verifikasi:** `Verified` (Resolusi `1080×1920`, penyatuan panduan 9:16 Reels/Stories/Feed, & margin bawah `40%` untuk disclaimer); **`[UNVERIFIED]`** (Estimasi persentase/piksel margin non-disclaimer `14%` atas / `35%` bawah / `6%` samping)

---

## 1. Ketentuan Primer yang Terverifikasi Langsung (`Verified`)

Dari ekstraksi langsung halaman resmi Meta Business Help Centre (`980593475366490` & `2222978001316177`):
1. **Resolusi & Format Standar:** Rasio aspek `9:16`, resolusi rekomendasi **`1080 × 1920 px`** (minimum `600 × 1067 px`), format `.mp4` atau `.mov`, ukuran maksimum `4 GB`.
2. **Penyatuan Penempatan 9:16:** *"For ads with a 9:16 aspect ratio in Stories, Reels, Feed and Facebook in-stream reels, keep the edges (top, bottom and sides) free of key creative elements, text and logos."*
3. **Perilaku Zoom Perangkat Tinggi:** Pada layar ponsel yang lebih tinggi dari `9:16`, aplikasi Meta dapat melakukan *auto-zoom* yang memotong area di luar *Safe Zone*.
4. **Aturan Khusus Disclaimer (`40%` Bottom Free — `Verified`):** *"If you're including disclaimers on your Reels ads, you should leave the bottom 40% of your ad free from text, logos and other key creative elements."* (Pada kanvas `1080×1920`, `40%` bawah setara dengan **`768 px`** dari tepi bawah, atau batas aman `Y <= 1152 px`).

---

## 2. Parameter Guardrail Standar yang Ditandai `[UNVERIFIED]`

Pada dokumentasi publik `980593475366490`, Meta menyatakan: *"In Meta Ads Manager, you can toggle on the Safe Zone guardrail to see where the safe zone is located. The Safe Zone is the area inside the yellow overlay that appears on your creative."*

Karena overlay kuning tersebut hanya dirender secara interaktif di dalam sesi **Meta Ads Manager** yang terotentikasi (tidak disediakan sebagai unduhan `.png`/`.zip` publik tanpa akun seperti Google dan TikTok), angka konversi standar industri berikut dicatat sebagai **`[UNVERIFIED]`** sesuai Bagian 5 `AGENT.md` hingga diverifikasi dari tangkapan layar akun Meta Ads Manager pengguna:

| Sisi Margin | Estimasi Persentase | Piksel pada `1080×1920` | Status Verifikasi Primer |
| :--- | ---: | ---: | :--- |
| **Top Margin** | `14.00%` | `269 px` | **`[UNVERIFIED]`** (Requires Ads Manager Guardrail Export) |
| **Bottom Margin (Standar)** | `35.00%` | `672 px` | **`[UNVERIFIED]`** (Requires Ads Manager Guardrail Export) |
| **Bottom Margin (Dengan Disclaimer)** | **`40.00%`** | **`768 px`** | **`Verified`** (`help/980593475366490`) |
| **Left & Right Side Margins** | `6.00%` | `65 px` (per sisi) | **`[UNVERIFIED]`** (Requires Ads Manager Guardrail Export) |
