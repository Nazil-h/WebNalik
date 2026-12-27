> Catatan: dokumen ini adalah draf awal. Jika bertentangan dengan docs/PRD.md bagian 16 (Addendum v0.2), ikuti bagian 16. Perbedaan utama: nama Boss memakai kolom boss_theme (bukan nama tetap per mata kuliah), sprite berupa grid teks, perubahan skema lebih dari satu tabel, pintasan keyboard tidak aktif di kolom isian, mode thinking dimatikan saat membuat soal, dan jam sibuk disimpan di konfigurasi.

# Rencana Update — Nalik (Nanjak + Ngulik)

Dokumen ini adalah rencana pembaruan terfokus untuk **Nalik** yang siap dieksekusi di atas stack **Go + SQLite + HTML/Tailwind/Vanilla JS**.

> **Catatan Perubahan Scope:** Fitur *Exam Cheatsheet Generator* dihapus dari rencana update untuk menghindari risiko rumus salah cetak (halusinasi AI) serta kerumitan tata letak CSS `@media print` dengan KaTeX.

---

## 1. Smart "Boss Fight" Exam Simulator (Turn-Based RPG + Soal Baru AI)

Mode simulasi ujian lintas bab dengan nuansa *turn-based RPG* bergaya **pixel art** yang menyatu dengan tema gelap dan aksen kuning/amber Nalik. Setiap sesi Boss Fight menghasilkan **soal baru buatan AI** (bukan sekadar daur ulang bank soal) agar pengguna tidak hafal jawaban dan benar-benar menguji pemahaman konsep.

### A. Perubahan Skema Database (Minimal)

Tambahkan satu tabel ringan `exam_sessions`:

* `id`, `user_id`, `course_id`, `config_json`, `question_ids_json`, `score`, `started_at`, `finished_at`
* Soal yang dibuat untuk Boss Fight tetap disimpan di tabel `questions` (dengan penanda sumber `source = "boss_fight"` atau di `config_json` kuis) dan jawaban di `attempts`.

### B. Strategi Pembuatan Soal Baru AI (Hemat Token & Anti-Hafal)

Endpoint baru: `POST /api/courses/{id}/exam/start`

* **Input Konteks Ringan:** Alih-alih mengirim seluruh teks materi mentah dari semua bab, backend Go hanya mengirim:
  * Daftar `topic_tag` yang masuk kategori **Sering salah** (dari tabel `attempts`).
  * Ringkasan poin & rumus (`summaries.content_json`) dari unit/topik yang dipilih.
  * Opsional: beberapa contoh soal lama sebagai acuan pola untuk **"dimutasi"** (angka, konteks cerita, dan urutan opsi diganti total).
* **Skema JSON Seragam:** Output AI wajib menggunakan format JSON `questions[]` yang sudah ada (`mcq`, `calc`, `essay`), sehingga logika penilaian lokal backend untuk pilihan ganda dan toleransi angka hitungan bisa langsung dipakai ulang.
* **Estimasi Biaya:** Menggunakan `deepseek-flash`, 1 sesi Boss Fight berisi 5–10 soal baru hanya memakan sekitar ~$0.002–$0.005 (puluhan rupiah).

### C. Mekanik Combat & Gamifikasi

* **Skala HP Boss:** Mengikuti jumlah dan bobot kesulitan soal dalam satu sesi ujian (misal 100 HP atau proporsional).
* **Basic Attack vs Skill:**
  * Jawaban benar soal **Mudah** → *Basic Attack* (damage standar).
  * Jawaban benar soal **Sedang/Sulit** → *Heavy Strike / Skill* (damage lebih besar).
  * **Combo Streak (3x benar berturut-turut)** → *Critical Hit!* dengan pop-up angka damage (`-30 CRIT!`) dan *screen shake* singkat.
* **Boss Serang Balik:** Jawaban salah mengurangi HP/Shield pemain dan dicatat di raport akhir sebagai *"Jurus Boss yang paling sering masuk"* berdasarkan `topic_tag`.
* **Diagnosis Akhir (*Post-Mortem* AI — Opsional):** Setelah Boss kalah atau ujian selesai, kirim daftar `topic_tag` dan jawaban salah ke AI untuk 1 paragraf evaluasi belajar konkret.
* **Mode Fokus:** Toggle di pojok layar untuk menyembunyikan visual Boss/animasi saat ingin mengerjakan ujian cepat H-1.

### D. Visual Boss (SVG Pixel Art Murni)

* Menggunakan **SVG kotak-kotak (`<rect>`)** 16×16 dengan `shape-rendering="crispEdges"` (tajam di semua layar, 0 file eksternal, mudah diganti warna lewat CSS).
* Variasi Boss per mata kuliah:
  * **Fisika Dasar:** *Volt Golem* (aksen kuning `#facc15` & biru `#38bdf8`).
  * **Kalkulus:** *Matrix Sentinel* (aksen hijau emerald `#34d399`).
  * **Algoritma / Arsikom:** *Glitch Phantom* (aksen ungu `#a78bfa`).
* Font pixel (`Press Start 2P` / `Silkscreen`) **hanya** untuk angka damage, HP bar, dan nama Boss — teks soal & rumus tetap memakai `Inter` dan `KaTeX`.
* Animasi dijaga singkat (`0.3–0.5 detik`) agar tidak mengganggu konsentrasi menghitung.

---

## 2. Polesan UI/UX Prioritas

### A. Halaman Jalur Belajar (`course.html`)

* **Sederhanakan Tombol Manajemen:** Sembunyikan tombol `Ubah` dan `Hapus` pada header mata kuliah dan banner unit ke dalam menu titik tiga (`⋮`), sisakan tombol primer (`+ Tambah Unit`, `+ Topik`).
* **Konteks Mini di Node Topik:** Ganti teks `Kelola` di bawah lingkaran node topik dengan ringkasan berguna seperti `1 materi · Skor terakhir 54%`. Pindahkan opsi kelola ke menu *hover* atau ke dalam halaman topik.
* **Proporsi Lebar Jalur:** Perlebar kontainer unit (`max-w-4xl`) pada layar desktop agar seimbang dengan sidebar kiri.

### B. Halaman Dashboard (`index.html`)

* **Panel "Sering Salah" Interaktif:** Jadikan setiap baris topik yang sering salah sebagai tombol yang langsung mengarah ke sesi **Ulangi soal yang salah** (atau langsung menantang Boss dengan fokus topik tersebut).
* **Konsistensi Angka Ringkasan:** Beri keterangan jelas jika ada perbedaan antara total soal dikerjakan hari ini di banner sapaan dengan jumlah soal pada kartu donat *Akurasi Latihan* (misalnya `6/11 soal objektif`).

### C. Halaman Topik & Latihan (`topic.html` & `exam.html`)

* **Ergonomi Baca:** Batasi lebar bacaan ringkasan (`max-w-3xl mx-auto`) dan beri kotak kontainer gelap khusus pada blok rumus `$$...$$` dengan ukuran font KaTeX sedikit lebih besar (`1.08em`).
* **Keyboard-First Quiz:** Tambahkan pintasan keyboard `1–4` untuk memilih opsi pilihan ganda dan `Enter` untuk memeriksa jawaban / lanjut ke soal berikutnya.
* **Split-View Tanya Materi:** Sediakan tombol toggle di desktop untuk menampilkan teks materi di samping panel chat agar tidak perlu bolak-balik tab.

---

## 3. Backlog / Ide Masa Depan (Opsional Setelah Update Ini)

| Fitur | Mekanisme Singkat | Estimasi Token AI |
| :--- | :--- | :--- |
| **Feynman Validator** | Materi disembunyikan, pengguna menjelaskan ulang konsep dengan bahasa sendiri (teks/suara), AI menilai bagian yang melenceng atau terlewat. | 1 panggilan ringan/topik |
| **Error-Pattern Autopsy** | Menganalisis 5–10 riwayat jawaban salah di tabel `attempts` untuk menemukan pola kesalahan berulang (misal: lupa konversi satuan). | 1 panggilan ringan |
| **Smart-Hours Cost Guard** | Indikator jam sibuk/hemat di topbar/pengaturan (tarif *peak* DeepSeek 2× lipat pada Senin–Jumat 08.00–11.00 & 13.00–17.00 WIB) + estimasi biaya riil. | 0 token (logika lokal) |

---

## 4. Urutan Eksekusi

1. **Migrasi DB:** Tambah tabel `exam_sessions` di `internal/db/migrations/`.
2. **Backend Service:** Buat prompt khusus Boss Fight (input ringkasan + `topic_tag` lemah → output JSON `questions[]` baru) dan endpoint `POST /api/courses/{id}/exam/start` serta `POST /api/exams/{id}/submit`.
3. **Frontend Arena (`web/exam.html`):** Implementasi UI arena, sprite SVG *pixel art*, HP bar, animasi *hit* / *combo*, dan *Mode Fokus*.
4. **Polishing UI:** Terapkan perbaikan pada `course.html`, `index.html`, dan `topic.html`.
