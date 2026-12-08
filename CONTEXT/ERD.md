Berikut adalah rancangan lengkap Database Design (SQLite) yang dioptimalkan untuk backend Go (Gin). Desain ini dirancang agar cepat saat menulis data massal (dalam satu transaksi), mudah di-query untuk kebutuhan visualisasi Bento Box, dan aman untuk penggunaan banyak guru secara bersamaan.

Database Design (SQLite)


1. Entity Relationship Diagram (ERD)

Tampilkan Kode
Download diagram SVG

2. Konfigurasi Wajib SQLite untuk Multi-Guru (Concurrency)

Saat inisialisasi koneksi database di Go (database/sql dengan driver mattn/go-sqlite3 atau modernc.org/sqlite), jalankan pragma berikut agar SQLite tahan terhadap akses tulis bersamaan dari banyak guru:
sql
PRAGMA journal_mode = WAL;          -- Mengizinkan baca dan tulis bersamaan tanpa saling mengunci
PRAGMA synchronous = NORMAL;        -- Menyeimbangkan keamanan data dan kecepatan tulis
PRAGMA foreign_keys = ON;           -- Memastikan relasi antar tabel (CASCADE) berjalan
PRAGMA busy_timeout = 5000;         -- Menunggu hingga 5 detik jika DB sedang sibuk menulis
Gunakan kode dengan hati-hati.

3. DDL (Skema Tabel SQL Lengkap)

sql
-- 1. Tabel Pengguna (Admin Kurikulum & Guru)
CREATE TABLE users (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    email TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    role TEXT NOT NULL CHECK(role IN ('admin', 'teacher')) DEFAULT 'teacher',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

-- 2. Tabel Master Kelas (Contoh: 'X - MPLB', 'XI - TKJ 1')
CREATE TABLE classes (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL UNIQUE,
    academic_year TEXT NOT NULL, -- Contoh: '2026/2027'
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

-- 3. Tabel Master Siswa
CREATE TABLE students (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    class_id INTEGER NOT NULL,
    nis TEXT,
    full_name TEXT NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT 1,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (class_id) REFERENCES classes(id) ON DELETE RESTRICT
);

CREATE INDEX idx_students_class_id ON students(class_id);

-- 4. Tabel Sesi Ujian (Header Konfigurasi & Ringkasan Reliabilitas)
CREATE TABLE exams (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    teacher_id INTEGER NOT NULL,
    class_id INTEGER NOT NULL,
    title TEXT NOT NULL,               -- Contoh: 'Sumatif Tengah Semester Ganjil'
    subject TEXT NOT NULL,             -- Contoh: 'Otomatisasi Tata Kelola Kepegawaian'
    answer_key TEXT NOT NULL,          -- String kunci dari sel B1 Excel (misal: 'ABCDEABCDE...')
    total_questions INTEGER NOT NULL,  -- Panjang karakter answer_key
    pg_weight REAL NOT NULL DEFAULT 100.0,    -- Persentase bobot PG (misal: 70.0)
    essay_weight REAL NOT NULL DEFAULT 0.0,   -- Persentase bobot Esai (misal: 30.0)
    kkm REAL NOT NULL DEFAULT 75.0,
    reliability_score REAL DEFAULT 0.0,       -- Nilai KR-20 hasil perhitungan Go
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (teacher_id) REFERENCES users(id) ON DELETE CASCADE,
    FOREIGN KEY (class_id) REFERENCES classes(id) ON DELETE RESTRICT
);

CREATE INDEX idx_exams_teacher_id ON exams(teacher_id);
CREATE INDEX idx_exams_class_id ON exams(class_id);

-- 5. Tabel Hasil Koreksi Per Siswa
CREATE TABLE exam_results (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    exam_id INTEGER NOT NULL,
    student_id INTEGER NOT NULL,
    raw_answers TEXT NOT NULL,         -- String jawaban siswa dari Excel (misal: 'ABCDAABCDE...')
    correct_count INTEGER NOT NULL DEFAULT 0,
    wrong_count INTEGER NOT NULL DEFAULT 0,
    pg_score REAL NOT NULL DEFAULT 0.0,       -- Skor PG skala 0-100: (correct_count / total_questions) * 100
    essay_score REAL NOT NULL DEFAULT 0.0,    -- Diinput manual oleh guru di UI (skala 0-100)
    final_score REAL NOT NULL DEFAULT 0.0,    -- (pg_score * pg_weight/100) + (essay_score * essay_weight/100)
    is_passed BOOLEAN NOT NULL DEFAULT 0,     -- 1 jika final_score >= exams.kkm
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (exam_id) REFERENCES exams(id) ON DELETE CASCADE,
    FOREIGN KEY (student_id) REFERENCES students(id) ON DELETE CASCADE,
    UNIQUE(exam_id, student_id)
);

CREATE INDEX idx_exam_results_exam_id ON exam_results(exam_id);

-- 6. Tabel Hasil Analisis Butir Soal (Per Nomor Soal)
CREATE TABLE item_analyses (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    exam_id INTEGER NOT NULL,
    question_number INTEGER NOT NULL,         -- Nomor urut soal (1 s.d. N)
    correct_key TEXT NOT NULL,                -- Kunci untuk nomor ini (misal: 'A')
    difficulty_index REAL NOT NULL,           -- Nilai P (0.00 - 1.00)
    difficulty_category TEXT NOT NULL,        -- 'Sukar', 'Sedang', 'Mudah'
    discrimination_index REAL NOT NULL,       -- Nilai D (-1.00 s.d. 1.00)
    discrimination_category TEXT NOT NULL,    -- 'Sangat Baik', 'Baik', 'Cukup', 'Jelek'
    distractor_stats TEXT NOT NULL,           -- JSON string: {"A": 25, "B": 3, "C": 2, "D": 0, "E": 0, "EMPTY": 0}
    status_flag TEXT NOT NULL,                -- 'VALID', 'REVISI', 'ANULIR' (untuk Smart Insight Bento Box)
    FOREIGN KEY (exam_id) REFERENCES exams(id) ON DELETE CASCADE,
    UNIQUE(exam_id, question_number)
);

CREATE INDEX idx_item_analyses_exam_id ON item_analyses(exam_id);
Gunakan kode dengan hati-hati.

4. Penjelasan Keputusan Desain (Design Rationale)

1. Penyimpanan raw_answers sebagai String Ringkas (TEXT)
	• Alih-alih membuat tabel student_answers yang menyimpan 1 baris per soal per siswa (40 siswa × 50 soal = 2.000 baris per ujian), menyimpan string jawaban utuh seperti "ABCDE..." membuat database SQLite jauh lebih ringan dan cepat.
	• Saat guru mengklik detail siswa di UI untuk melihat soal mana saja yang salah, Go atau Frontend cukup membandingkan indeks string exams.answer_key[i] dengan exam_results.raw_answers[i].
2. Kolom distractor_stats Menggunakan JSON String
	• SQLite versi modern mendukung fungsi JSON bawaan (json_extract). Menyimpan distribusi pengecoh seperti {"A":20,"B":5,"C":2,"D":1,"E":0} dalam satu kolom membuat skema tabel tetap ringkas meskipun jumlah opsi jawaban berubah (misal SMP 4 opsi A–D vs SMK/SMA 5 opsi A–E).
3. Pemisahan pg_score, essay_score, dan final_score
	• Ketika guru menginput nilai esai secara manual di dashboard, backend cukup melakukan UPDATE pada satu baris di exam_results untuk menghitung ulang final_score dan is_passed tanpa perlu menghitung ulang hasil pilihan ganda maupun statistik butir soal.
4. Kolom status_flag pada item_analyses
	• Dihitung langsung oleh Go saat proses Generate berdasarkan kombinasi nilai Tingkat Kesukaran (P) dan Daya Pembeda (D). Ini memudahkan kartu Smart Insight di Bento Box untuk langsung menarik soal-soal bermasalah dengan query sederhana:sql
SELECT question_number, difficulty_category, discrimination_category 
FROM item_analyses 
WHERE exam_id = ? AND status_flag != 'VALID';
Gunakan kode dengan hati-hati.
Apakah struktur tabel database ini sudah mencakup semua kebutuhan data Anda? Jika sudah, langkah selanjutnya saya akan buatkan Rencana Pengembangan (Development Roadmap) beserta arsitektur folder Go (Gin) dan panduan logika algoritma perhitungannya.
