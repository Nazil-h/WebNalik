# Design System: Nalik (Jejak Ilmu Web)

Reading this as: personal AI study workspace for Indonesian university students, in a Warm Nocturnal Study Desk style, dial ENERGY 2 / RHYTHM 2 / MOTION 1.

## 0. Dials
ENERGY: 2 (Balanced) | RHYTHM: 2 (Consistent with deliberate breaks) | MOTION: 1 (Hover & focus transitions only, no endless loops)

## 1. Atmosphere & Identity Motif
Meja belajar malam yang tenang, hangat, dan fokus: permukaan arang hangat (`#111210`) dengan teks kapur hangat (`#F2EFE9`) dan satu aksen tinta kuning-okre (`#D99B26`) layaknya stabilo di atas kertas gelap.
- **Identity Motif:** Simpul Jalur Belajar (*Knowledge Node*), lingkaran taktil di atas jalur putus-putus dengan penanda status fungsional (abu-abu belum, okre sedang, hijau selesai).

## 2. Palette and Roles (2 core neutrals + 1 accent + semantic status)
- **Canvas (`#111210`)**: Latar utama hangat, bukan `#000000` dan bukan biru-gelap generik.
- **Surface (`#191B18`)**: Sidebar, panel, dan kartu utama.
- **Elevated (`#222520`)**: Permukaan input, hover state, dan item aktif.
- **Rule (`#2E322B`)**: Garis pemisah 1px yang tipis.
- **Text Primary (`#F2EFE9`)**: Teks utama (kontras > 14:1 terhadap `#111210`).
- **Text Secondary (`#A3A89E`)**: Teks sekunder & metadata (kontras > 6.5:1, lolos WCAG AA).
- **Accent Ochre (`#D99B26`)**: Satu-satunya aksen dominan untuk CTA utama, penanda nav aktif, dan topik `doing`.
- **Semantic Status**: Selesai `#34A867`, Galat/Salah `#E05260`.

## 3. Typography & Reason (R-06)
- **Plus Jakarta Sans** untuk display dan teks isi: keterbacaan tinggi untuk kalimat bahasa Indonesia yang panjang dan istilah akademik.
- **JetBrains Mono** khusus untuk angka progres (`3/7`), skor, dan rumus/kode.

## 4. Written Reasons (R-31)
- **Mengapa warna ini:** Arang hangat dan okre menghindari nuansa "biru/ungu AI generik" dan nyaman dipandang saat belajar malam.
- **Mengapa layout ini:** Tanpa kotak bersarang (*nested boxes*); kelompok konten dipisahkan oleh ruang kosong dan garis tipis `1px`, menyisakan kartu hanya untuk elemen yang memang interaktif.
- **Mengapa tanpa animasi berulang:** Gerakan hanya merespons interaksi pengguna (`hover`, `active`, `focus`) agar tidak mengganggu konsentrasi membaca materi.
