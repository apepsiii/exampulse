# ExamPulse

Sistem **Koreksi Otomatis & Analisis Butir Soal** berbasis web untuk guru dan admin kurikulum sekolah. Dibangun dengan **Go (Gin)**, **SQLite (WAL Mode)**, **`excelize`**, dan antarmuka **Bento Box** yang di-embed langsung ke dalam satu file binary (`go:embed`).

## Fitur Utama

- **Multi-Role Auth (`admin` & `teacher`):** Autentikasi berbasis JWT + `HttpOnly` cookie (`POST /api/login`, `POST /api/logout`, `GET /api/me`).
- **Manajemen Master Data (Admin):** Kelola kelas, akun guru/admin (beserta reset password), serta CRUD dan impor massal siswa (`.xlsx` / `.csv`).
- **Generator Template Excel Dinamis:** Unduh file `.xlsx` per kelas yang sudah berisi daftar nama siswa aktif (`A1 = JAWABAN`, `B1` untuk kunci jawaban, baris 3 `No | Nama | Kelas | Jawaban`).
- **Mesin Koreksi & Item Analysis:**
  - Normalisasi otomatis (`TRIM` + `UPPERCASE`), menandai jawaban kurang/lebih sebagai peringatan tanpa menggagalkan unggahan.
  - Tingkat Kesukaran ($P$: Sukar / Sedang / Mudah).
  - Daya Pembeda ($D$ kelompok 27% atas & bawah: Sangat Baik / Baik / Cukup / Jelek).
  - Analisis Pengecoh (`distractor_stats` JSON untuk opsi A–E dan kosong).
  - Reliabilitas Tes Kuder-Richardson 20 (KR-20).
  - Penandaan otomatis soal bermasalah (`VALID`, `REVISI`, `ANULIR`) pada panel **Smart Insight**.
- **Input Nilai Esai Real-Time:** Mengubah nilai esai (0–100) langsung menghitung ulang nilai akhir sesuai bobot PG/Esai dan status ketuntasan terhadap KKM.
- **Ekspor Laporan Excel 2 Sheet:** Unduh rekap nilai lengkap + ringkasan kelas (`Rekap Nilai`) dan tabel analisis per nomor soal (`Analisis Butir Soal`).

## Tech Stack

- **Backend:** Go 1.22+, [Gin](https://github.com/gin-gonic/gin), [golang-jwt/jwt](https://github.com/golang-jwt/jwt), [excelize/v2](https://github.com/xuri/excelize/v2)
- **Database:** SQLite via `modernc.org/sqlite` (pure Go, tanpa CGO) dengan `PRAGMA journal_mode = WAL`, `foreign_keys = ON`, dan `busy_timeout = 5000`
- **Frontend:** HTML, Tailwind CSS (CDN), Vanilla JS (`web/index.html`, `web/app.js`, di-embed via `web/embed.go`)

## Struktur Proyek

```text
.
├── cmd/server/main.go               # Entrypoint server & routing API + embedded UI
├── internal/
│   ├── auth/                        # Bcrypt password hashing & JWT HS256
│   ├── config/                      # Konfigurasi environment
│   ├── db/                          # Koneksi SQLite WAL, migrasi DDL, seed admin
│   ├── handlers/                    # Handler HTTP (auth, users, classes, students, exams)
│   ├── middleware/                  # Middleware JWT & RBAC role
│   ├── models/                      # Struct model domain
│   └── services/                    # ExcelService & AnalyzerService (P, D, KR-20)
├── web/                             # Aset frontend Bento Box + go:embed
├── CONTEXT/                         # Dokumen desain (PRD, ERD, ROADMAP)
├── .env.example
└── go.mod
```

## Menjalankan Secara Lokal

Pastikan **Go 1.22+** sudah terpasang, lalu jalankan di direktori root proyek:

```bash
go mod tidy
go test ./...
go run ./cmd/server
```

Untuk build menjadi satu file executable (single binary):

```bash
go build -o exampulse.exe ./cmd/server
./exampulse.exe
```

Buka `http://localhost:8080` di browser. Jika database masih kosong, sistem otomatis membuat akun admin awal:
- **Email:** `admin@sekolah.sch.id`
- **Password:** `admin123`

*(Segera ubah password atau buat akun baru setelah login pertama).*

## Konfigurasi Environment

Salin `.env.example` jika ingin menyesuaikan variabel lingkungan:

| Variabel | Default | Keterangan |
| :--- | :--- | :--- |
| `PORT` | `8080` | Port HTTP server |
| `DB_PATH` | `exampulse.db` | Lokasi file database SQLite |
| `JWT_SECRET` | `dev-secret-...` | Secret penanda tangan JWT (wajib diganti di produksi) |
| `COOKIE_SECURE` | `false` | Set `true` jika disajikan melalui HTTPS |
| `SEED_ADMIN_NAME` | `Admin Kurikulum` | Nama admin awal saat tabel `users` kosong |
| `SEED_ADMIN_EMAIL` | `admin@sekolah.sch.id` | Email admin awal |
| `SEED_ADMIN_PASSWORD` | `admin123` | Password admin awal |

## Format Template Excel (`.xlsx`)

| Kolom A | Kolom B | Kolom C | Kolom D |
| :--- | :--- | :--- | :--- |
| `JAWABAN` | *(Kunci Jawaban, mis. `ABCDEABCDE`)* | | |
| *(kosong)* | | | |
| `No` | `Nama` | `Kelas` | `Jawaban` |
| `1` | `Nama Siswa 1` | `X - MPLB` | *(Jawaban Siswa)* |
