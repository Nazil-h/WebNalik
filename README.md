# Nalik — Jejak Ilmu Web

Aplikasi web belajar pribadi berbasis AI yang berjalan secara lokal (`127.0.0.1:8080`).

## Fitur Fase 1

- **Akun & Keamanan:** Registrasi, masuk, keluar, sesi 30 hari (`HttpOnly` cookie, bcrypt), pembatasan percobaan masuk (5 gagal/menit/IP), dan isolasi kepemilikan `user_id` di seluruh query.
- **Jalur Belajar:** Manajemen Mata Kuliah, Unit, dan Topik dengan tampilan jalur zig-zag ala Duolingo, status (`todo`, `doing`, `done`), dan pengurutan ulang.
- **Input Materi & Ringkasan AI:** Tempel teks, unggah PDF, atau unggah foto (ekstraksi ke Markdown + LaTeX melalui Gemini, hasil dapat dikoreksi sebelum disimpan; berkas asli tidak disimpan), cache ringkasan berdasarkan `material_id`, `prompt_version`, dan `content_hash`.
- **Latihan Soal, Penilaian & Riwayat:** Soal Pilihan Ganda (dinilai lokal tanpa AI), Hitungan (perbandingan numerik dengan koma desimal Indonesia, notasi ilmiah, toleransi 1%, dan umpan balik langkah opsional), serta Uraian (rubrik AI), lengkap dengan riwayat dan tombol **Ulangi soal yang salah**.
- **Tanya Materi:** Chat per materi dengan konteks teks materi + 10 pesan terakhir dan penandaan informasi di luar materi.
- **Dashboard, Pencarian & Pengaturan:** Ringkasan progres, diagram batang & donut SVG, topik terakhir dibuka, `topic_tag` sering salah, pencarian cepat di topbar, pemilihan provider AI (`gemini` / `deepseek`), batas harian AI, serta manajemen akun.

## Cara Menjalankan

1. Salin `.env.example` menjadi `.env` lalu isi `GEMINI_API_KEY` (dan `DEEPSEEK_API_KEY` jika memakai DeepSeek):
   ```powershell
   Copy-Item .env.example .env
   ```
2. Jalankan server:
   ```powershell
   go run ./cmd/server
   ```
3. Buka browser dan akses:
   `http://127.0.0.1:8080/login.html`

## Pengujian

Jalankan seluruh uji unit dan integrasi:
```powershell
go test ./...
```

## Cadangan Database

Seluruh data tersimpan di file SQLite (`nalik.db` secara bawaan). Untuk mencadangkan data, salin file tersebut saat server tidak sedang menulis:
```powershell
Copy-Item nalik.db nalik.backup.db
```
