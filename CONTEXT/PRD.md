Berikut adalah dokumen Product Requirements Document (PRD) yang dirancang khusus untuk arsitektur Go (Gin) + SQLite, disesuaikan dengan struktur template Excel Anda, serta mendukung kebutuhan banyak guru dalam satu sekolah dengan tampilan Bento Box.

Product Requirements Document (PRD)

Nama Produk: ExamPulse (Sistem Koreksi Otomatis & Analisis Butir Soal Berbasis Web)
Tech Stack Utama: Backend Go (Gin Framework), Database SQLite (WAL Mode), Frontend Modern Web (Bento Grid UI)
Target Pengguna: Guru Mata Pelajaran & Admin Kurikulum Sekolah

1. Latar Belakang & Tujuan Produk

Guru sering kali menghabiskan banyak waktu untuk mengoreksi ujian pilihan ganda secara manual maupun melakukan analisis butir soal (tingkat kesukaran, daya pembeda, reliabilitas) untuk keperluan administrasi evaluasi pembelajaran.
Tujuan Produk:
1. Menyediakan alur kerja cepat berbasis Excel (unduh template berisi nama siswa -> isi jawaban -> unggah -> hasil langsung keluar).
2. Mengotomatisasi perhitungan analisis butir soal klasik secara akurat dan real-time.
3. Menyediakan fleksibilitas pembobotan nilai (Pilihan Ganda vs. Esai) sesuai kebijakan masing-masing guru.
4. Menyajikan hasil evaluasi dalam antarmuka Bento Box yang bersih, modern, dan mudah dipahami secara visual.

2. Peran Pengguna (User Roles)

1. Admin Sekolah / Kurikulum:
	• Mengelola Master Data Kelas (contoh: X - MPLB, XI - TKJ).
	• Mengelola Master Data Siswa (impor massal data siswa per kelas).
	• Mengelola akun Guru (tambah/reset akses guru).
2. Guru Mata Pelajaran:
	• Mengunduh template Excel berdasarkan kelas yang dipilih (daftar nama siswa sudah terisi otomatis).
	• Mengunggah file Excel hasil pengisian jawaban.
	• Mengatur parameter ujian (Nama Ujian, Mata Pelajaran, Bobot PG & Esai, KKM).
	• Menginput nilai esai secara manual di halaman hasil.
	• Melihat dashboard analisis, riwayat ujian, dan mengekspor laporan akhir.

3. Alur Kerja & Spesifikasi Template Excel


3.1. Format File Excel (.xlsx)

Saat guru memilih kelas (misal: X - MPLB) dan mengunduh template, sistem menghasilkan file Excel dengan struktur baku berikut:

Kolom A	Kolom B	Kolom C	Kolom D
JAWABAN	(Diisi Kunci Jawaban, misal: ABCDEABCDE...)		
(Baris Kosong)			
No	Nama	Kelas	Jawaban
1	Nama Siswa 1	X - MPLB	(Diisi Guru, misal: ABCDEABCAA...)
2	Nama Siswa 2	X - MPLB	(Diisi Guru, misal: BBCDEABCDE...)

Aturan Parsing & Validasi Excel di Backend (Go):
• Panjang String Kunci Jawaban di sel B1 otomatis menentukan Jumlah Soal PG (\(N\)).
• Sistem otomatis melakukan TRIM dan UPPERCASE pada string kunci dan jawaban siswa untuk mencegah human error (spasi tak sengaja atau huruf kecil).
• Jika panjang string jawaban siswa tidak sama dengan panjang kunci jawaban (misal ada soal yang dikosongkan dan ditulis - atau spasi), sistem menandai nomor tersebut sebagai Salah / Kosong tanpa menggagalkan proses unggah, namun memberikan notifikasi peringatan ke guru.

4. Fitur Utama (Functional Requirements)


Modul A: Manajemen Master Data & Autentikasi

• Login Multi-Guru: Autentikasi berbasis JWT / Session agar setiap guru memiliki ruang kerja riwayat ujian masing-masing.
• Master Kelas & Siswa: Admin dapat mengimpor daftar siswa satu sekolah sekaligus agar guru tidak perlu mengetik nama siswa berulang kali.

Modul B: Generator Template & Upload Koreksi

• Download Template Dinamis: Guru memilih kelas -> Go mengambil daftar siswa aktif di kelas tersebut -> men-generate file .xlsx menggunakan library seperti excelize.
• Form Konfigurasi Ujian:
	• Pilih Kelas
	• Nama Ujian (contoh: Sumatif Tengah Semester Ganjil)
	• Mata Pelajaran
	• KKM (Kriteria Ketuntasan Minimal, misal: 75)
	• Pengaturan Bobot Dinamis: Guru menentukan proporsi nilai, misalnya PG: 70% dan Esai: 30% (atau PG: 100% dan Esai: 0% jika tanpa esai).
	• Upload File Excel -> Klik Generate.

Modul C: Mesin Koreksi & Analisis Statistik (Analysis Engine)

Setelah tombol Generate ditekan, backend Go langsung menghitung dan menyimpan hasil ke SQLite:
1. Skor Pilihan Ganda per Siswa: Membandingkan karakter per indeks (\(i = 0 \dots N-1\)) antara jawaban siswa dan kunci.
2. Analisis Butir Soal (Item Analysis):
	• Tingkat Kesukaran (\(P\)): Proporsi siswa yang menjawab benar pada butir soal tersebut (\(0.00 - 1.00\)), dikategorikan menjadi Sukar (\(<0.30\)), Sedang (\(0.30 - 0.70\)), dan Mudah (\(>0.70\)).
	• Daya Pembeda (\(D\)): Selisih proporsi jawaban benar antara kelompok atas (27% skor tertinggi) dan kelompok bawah (27% skor terendah). Dikategorikan: Sangat Baik, Baik, Cukup, Jelek/Revisi.
	• Analisis Pengecoh (Distractor): Persentase distribusi pemilih pada setiap opsi (A, B, C, D, E) untuk mendeteksi opsi yang tidak berfungsi.
	• Reliabilitas Tes (\(r_{11}\)): Menggunakan rumus Kuder-Richardson 20 (KR-20) untuk mengukur konsistensi internal soal pilihan ganda.

Modul D: Input Nilai Esai Manual & Kalkulasi Nilai Akhir

• Pada halaman detail hasil ujian, tersedia tabel daftar siswa dengan kolom input angka untuk Nilai Esai (skala 0–100).
• Kalkulasi Real-Time: Ketika guru mengetik nilai esai siswa, sistem otomatis menghitung:
\(\text{Nilai\ Akhir}=(\text{Skor\ PG}\times \text{Bobot\ PG})+(\text{Nilai\ Esai}\times \text{Bobot\ Esai})\)
• Status ketuntasan (Tuntas / Remedial) otomatis berubah mengikuti nilai KKM.

Modul E: Dashboard & Halaman Hasil (Desain Bento Box)

Antarmuka menggunakan tata letak grid modular (Bento Box) dengan sudut membulat (rounded corners), kontras lembut, dan tipografi bersih:
• Bento 1 (Summary KPI): Rata-rata Kelas, Nilai Tertinggi, Nilai Terendah, dan Persentase Ketuntasan.
• Bento 2 (Reliabilitas & Kualitas Tes): Skor KR-20 beserta interpretasi kualitas instrumen soal (misal: 0.82 - Reliabilitas Tinggi).
• Bento 3 (Sebaran Tingkat Kesukaran): Grafik ringkas proporsi soal Mudah, Sedang, dan Sukar.
• Bento 4 (Smart Insight / Perlu Perhatian): Daftar otomatis nomor soal yang memiliki daya pembeda negatif atau terlalu sukar agar guru segera tahu soal mana yang perlu direvisi/dianulir.
• Bento 5 (Peta Penguasaan Siswa & Input Esai): Tabel interaktif berisi rincian benar/salah per siswa, kolom input nilai esai, dan tombol ekspor hasil akhir ke Excel/PDF.

5. Kebutuhan Non-Fungsional (Arsitektur Go + SQLite)

• Konkurensi SQLite: Karena digunakan oleh banyak guru secara bersamaan dalam satu jaringan sekolah, SQLite wajib dijalankan dalam WAL Mode (PRAGMA journal_mode=WAL;) dan PRAGMA busy_timeout = 5000; agar proses baca-tulis tidak mengalami database locked.
• Performa: Proses parsing Excel dan perhitungan statistik untuk 40 siswa x 50 soal harus selesai di bawah 200 milidetik di backend Go.
• Single Binary Deployment: Frontend di-embed ke dalam binary Go (menggunakan go:embed) sehingga sekolah cukup menjalankan satu file aplikasi tanpa instalasi rumit.
Apakah PRD ini sudah sesuai dengan visi Anda? Jika sudah pas, saya bisa langsung buatkan Database Design (ERD & Skema Tabel SQLite) beserta Rencana Pengembangan (Roadmap Tahap demi Tahap) di respons berikutnya.
