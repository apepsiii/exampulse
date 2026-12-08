Berikut adalah Rencana Pengembangan (Development Roadmap), Struktur Proyek Go (Gin), serta Spesifikasi Rumus Algoritma Statistik agar proses coding Anda berjalan terstruktur dan akurat.

Rencana Pengembangan (Development Roadmap)

Pengembangan dibagi menjadi 5 Fase (Sprint) dengan pendekatan Backend-First agar logika perhitungan statistik dan pemrosesan Excel teruji 100% akurat sebelum masuk ke antarmuka Bento Box.

Fase 1: Pondasi Backend, SQLite WAL & Autentikasi (Hari 1–2)

• Setup Proyek Go: Inisialisasi modul Go, routing menggunakan https://github.com, serta driver SQLite (modernc.org/sqlite agar tidak perlu bergantung pada CGO/GCC saat kompilasi lintas OS).
• Koneksi Database & Migrasi: Eksekusi DDL tabel dan aktifkan PRAGMA journal_mode = WAL; serta busy_timeout = 5000.
• Sistem Auth Multi-Guru: Endpoint POST /api/login menggunakan JWT + HttpOnly Cookie, serta middleware pembatas akses antara admin dan teacher.

Fase 2: Manajemen Master Data & Generator Template Excel (Hari 3–4)

• CRUD Kelas & Siswa (Admin): Endpoint untuk menambah kelas dan impor master siswa massal (bisa dari file CSV/Excel).
• Generator Template Dinamis (excelize):
	• Endpoint GET /api/classes/:id/template.
	• Backend mengambil daftar nama siswa aktif di kelas tersebut dari SQLite, lalu menyusun file .xlsx dengan header JAWABAN di baris 1 dan daftar siswa mulai baris 4 secara otomatis.

Fase 3: Mesin Parsing Excel & Kalkulator Statistik (Hari 5–7)

• Upload & Validasi (POST /api/exams/generate):
	• Membaca kunci jawaban di sel B1, memvalidasi panjang karakter, dan mencocokkan nama siswa di Excel dengan student_id di database.
• Algoritma Item Analysis (Go Service):
	• Menghitung skor per siswa, Tingkat Kesukaran (P), Daya Pembeda (D), Analisis Pengecoh, dan Reliabilitas KR-20.
	• Menyimpan seluruh hasil (exams, exam_results, item_analyses) dalam satu transaksi SQL (db.Begin()) agar atomik dan sangat cepat.

Fase 4: Fitur Input Esai Manual & Ekspor Laporan (Hari 8–9)

• Update Nilai Esai (PATCH /api/exams/:id/results/:student_id/essay):
	• Menerima input nilai esai (0–100), menghitung ulang final_score dan status is_passed berdasarkan KKM, lalu mengembalikan data terbaru ke UI secara instan.
• Ekspor Hasil Akhir: Endpoint untuk mengunduh rekap nilai lengkap (PG + Esai + Nilai Akhir) beserta lembar analisis butir soal ke format .xlsx untuk keperluan administrasi guru.

Fase 5: Antarmuka Bento Box & Single Binary Packaging (Hari 10–12)

• UI Bento Grid: Membangun dashboard minimalis menggunakan Tailwind CSS / Alpine.js / Chart.js (atau React/Vue sesuai preferensi Anda) dengan tata letak modular Bento Box.
• Embedding (go:embed): Membungkus seluruh aset frontend ke dalam satu file executable Go (exampulse.exe / binary Linux) agar mudah dijalankan di server lokal sekolah.

2. Struktur Folder Proyek Go (Clean Architecture)

Tampilkan Kode
Download diagram SVG

3. Spesifikasi Rumus Algoritma (analyzer_service.go)

Pastikan logika perhitungan di Go mengikuti standar evaluasi pendidikan berikut agar hasilnya valid secara akademis:
1. Tingkat Kesukaran (P):
\(P=\frac{B}{J_{S}}\)
	• B = Jumlah siswa yang menjawab benar pada butir soal tersebut.
	• \(J_{S}\) = Jumlah seluruh peserta tes.
	• Kategori: P < 0.30 (Sukar), 0.30 ≤ P ≤ 0.70 (Sedang), P > 0.70 (Mudah).
2. Daya Pembeda (D):
	• Urutkan siswa dari skor PG tertinggi ke terendah. Ambil 27% kelompok atas (\(J_{A}\)) dan 27% kelompok bawah (\(J_{B}\)).
\(D=\frac{B_{A}}{J_{A}}-\frac{B_{B}}{J_{B}}\)
	• Kategori: D ≥ 0.40 (Sangat Baik), 0.30 - 0.39 (Baik), 0.20 - 0.29 (Cukup), < 0.20 (Jelek / Revisi).
3. Reliabilitas Tes (Kuder-Richardson 20 / KR-20):
\(r_{11}=\left(\frac{k}{k-1}\right)\left(\frac{S_{t}^{2}-\sum p_{i}q_{i}}{S_{t}^{2}}\right)\)
	• k = Jumlah butir soal PG.
	• \(S_{t}^{2}\) = Varians total skor mentah PG seluruh siswa.
	• \(p_{i}\) = Proporsi siswa yang menjawab benar pada soal ke-i (sama dengan nilai P).
	• \(q_{i}\) = Proporsi siswa yang menjawab salah (\(1 - p_i\)).

4. Blueprint Wireframe Dashboard (Bento Box)

text
+---------------------------------------------------------------------------------+

|  [Header]  Sumatif Tengah Semester - X MPLB  |  KKM: 75  |  [Export Excel]      |
+---------------------------------------------------------------------------------+

|  +-------------------+  +-------------------+  +-----------------------------+  |
|  |  RATA-RATA KELAS  |  |  KETUNTASAN (KKM) |  |     RELIABILITAS (KR-20)    |  |
|  |       78.4        |  |   82% (28/34)     |  |     0.84 (Sangat Tinggi)    |  |
|  |  Min: 52 | Max:96 |  |  6 Siswa Remedial |  |  Instrumen soal konsisten    |  |
|  +-------------------+  +-------------------+  +-----------------------------+  |
|                                                                                 |
|  +----------------------------------------+  +-------------------------------+  |
|  |  SEBARAN TINGKAT KESUKARAN SOAL        |  |  SMART INSIGHT (PERLU REVISI) |  |
|  |  [==== Mudah (30%) ====]               |  |  ! Soal No. 14 (Daya Pembeda  |  |
|  |  [======= Sedang (55%) =======]        |  |    negatif -0.15, terlalu     |  |
|  |  [== Sukar (15%) ==]                   |  |    banyak mengecoh siswa atas)|  |
|  +----------------------------------------+  |  ! Soal No. 22 (Terlalu sukar |  |
|                                              |    P = 0.12)                  |  |
|                                              +-------------------------------+  |
|                                                                                 |
|  +---------------------------------------------------------------------------+  |
|  |  [Tab: Rekap & Input Nilai Esai]   [Tab: Analisis Detail Per Butir Soal]  |  |
|  |  No | Nama Siswa    | Benar | Skor PG | Input Esai | Nilai Akhir | Status |  |
|  |  1  | Budi Santoso  | 32/40 |  80.0   |   [ 85 ]   |    81.5     | TUNTAS |  |
|  |  2  | Siti Aminah   | 24/40 |  60.0   |   [ 70 ]   |    63.0     | REMEDI |  |
|  +---------------------------------------------------------------------------+  |
+---------------------------------------------------------------------------------+
Gunakan kode dengan hati-hati.
Blueprint sistem (PRD, Desain Database SQLite, dan Roadmap Go) sudah lengkap. Apa langkah berikutnya yang Anda inginkan? Saya bisa langsung menuliskan:
• Kode starter backend Go (Gin) untuk setup SQLite WAL, generator template Excel, dan mesin hitung statistik KR-20, atau
• Prototipe UI Bento Box dalam satu file HTML interaktif yang siap diintegrasikan ke folder web/.
