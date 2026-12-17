# Ringkasan Sumber Primer: Cognitive Theory of Multimedia Learning (CTML)

- **Ref ID:** `REF-EDU-01`
- **Judul Buku:** *Multimedia Learning* (Second Edition)
- **Penulis:** Richard E. Mayer (University of California, Santa Barbara)
- **Penerbit & Tahun:** Cambridge University Press, 2009
- **ISBN-13:** `978-0-521-51412-5` (Hardback) / `978-0-521-73535-3` (Paperback)
- **URL Bukti Primer:** `https://assets.cambridge.org/97805217/35353/frontmatter/9780521735353_frontmatter.pdf`
- **Salinan Lokal:** `docs/references/papers/mayer-2009-frontmatter.pdf`
- **Tanggal Akses:** `2026-12-16`
- **Status Verifikasi:** `Verified`

---

## 1. Tiga Asumsi Arsitektur Kognitif (Mayer, 2009, Bab 3)

1. **Dual-Channel Assumption:** Manusia memproses informasi melalui dua kanal terpisah—kanal visual/piktorial dan kanal auditori/verbal (mengacu pada Paivio, 1986; Baddeley, 1992).
2. **Limited-Capacity Assumption:** Masing-masing kanal hanya mampu memproses sejumlah kecil potongan informasi pada satu waktu dalam memori kerja (*working memory*).
3. **Active-Processing Assumption:** Pembelajaran bermakna terjadi ketika pembelajar secara aktif memilih kata/gambar yang relevan, mengorganisasikannya ke dalam model mental yang koheren, dan mengintegrasikannya dengan pengetahuan awal (*prior knowledge*).

---

## 2. Prinsip Desain Multimedia & Pemetaan ke Ruleset DSL (`education.rules.json`)

### A. Mengurangi Beban Pemrosesan Ekstraneus (*Reducing Extraneous Processing*)

1. **Coherence Principle (Bab 4):**
   - *Definisi Empiris:* Pembelajar memahami materi lebih dalam ketika kata-kata, gambar, atau suara tambahan yang tidak relevan (*extraneous fluff*) dihapus daripada disertakan.
   - *Implikasi DSL (`RULE-EDU-002`):* Naskah edukasi tidak boleh memuat blok narasi pengisi bertele-tele atau kata pemicu sensasional tanpa keterkaitan ke `[KONSEP_INTI]`; rasio kalimat di luar blok inti dibatasi agar beban kognitif ekstraneus tetap rendah.

2. **Signaling Principle (Bab 5):**
   - *Definisi Empiris:* Pembelajar belajar lebih baik ketika isyarat penanda (*cues* seperti penekanan, panah, *highlight*, atau subjudul organisasi) ditambahkan untuk menonjolkan struktur materi inti.
   - *Implikasi DSL (`RULE-EDU-003`):* Setiap blok `[KONSEP_INTI]` wajib didampingi penanda struktur atau isyarat visual (`[VISUAL_CUE]` dengan kata kunci penanda seperti *highlight*, panah, atau label fokus).

3. **Redundancy Principle (Bab 6):**
   - *Definisi Empiris:* Pembelajar belajar lebih baik dari grafik dan narasi suara (*narration*) saja dibandingkan dari grafik, narasi suara, **dan** teks layar (*on-screen text*) yang menyalin kata demi kata narasi tersebut, karena teks panjang di layar membebani kanal visual bersamaan dengan grafik.
   - *Implikasi DSL (`RULE-EDU-004`):* Rasio kemiripan token antara blok `[NARASI]` dan `[VISUAL_TEXT]` tidak boleh melampaui ambang `0.60` (60%). Teks layar harus diringkas menjadi kata kunci/label padat.

4. **Spatial & Temporal Contiguity Principles (Bab 7 & Bab 8):**
   - *Definisi Empiris:*
     - *Spatial Contiguity:* Kata dan gambar yang saling berkaitan dipahami lebih baik saat ditempatkan berdekatan di layar.
     - *Temporal Contiguity:* Kata (narasi) dan gambar/animasi (`[VISUAL_CUE]`) yang saling berkaitan dipahami lebih baik saat disajikan **secara simultan** pada rentang waktu yang sama, bukan terpisah berurutan.
   - *Implikasi DSL (`RULE-EDU-005`):* Blok `[VISUAL_CUE]` wajib hadir berdampingan atau memiliki rentang waktu (*timestamp*) yang beririsan langsung dengan `[NARASI]` atau `[KONSEP_INTI]` yang dijelaskan.

### B. Mengelola Pemrosesan Esensial & Mendorong Pemrosesan Generatif (*Managing Essential & Fostering Generative Processing*)

5. **Segmenting & Pre-training Principles (Bab 9 & Bab 10):**
   - *Definisi Empiris:*
     - *Segmenting:* Materi kompleks dipahami lebih dalam ketika dipecah menjadi segmen-segmen pendek yang terkelola dibandingkan satu aliran kontinu yang padat.
     - *Pre-training & Meaningful Integration:* Memperkenalkan konsep/istilah kunci dan mengaitkannya ke model mental yang sudah dikenal penonton (melalui analogi konkret) membantu integrasi dengan *prior knowledge*.
   - *Implikasi DSL (`RULE-EDU-001` & `RULE-EDU-006`):*
     - `RULE-EDU-001`: Naskah edukasi wajib menyertakan blok `[ANALOGI]` setelah `[KONSEP_INTI]` untuk menjembatani konsep abstrak ke pengetahuan awal penonton.
     - `RULE-EDU-006`: Panjang kata per blok `[NARASI]` tunggal dibatasi (maksimum 65 kata per segmen pada video pendek) agar materi terpecah dalam segmen mikro yang ramah memori kerja.
