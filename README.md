# CampusSpace Backend

REST API untuk sistem reservasi ruangan dan laboratorium kampus secara terpusat (fokus layanan backend REST API, tanpa antarmuka klien).

## 1. Deskripsi Sistem & Alasan Pemilihan Project

CampusSpace merupakan layanan backend REST API yang dirancang untuk membantu civitas akademika melakukan reservasi fasilitas kampus, seperti laboratorium komputer, ruang seminar, aula, dan ruang organisasi mahasiswa.

**Alasan pemilihan project:** Peminjaman ruangan dan laboratorium kampus yang dilakukan secara manual atau terpisah antarunit sering menimbulkan benturan jadwal (*double booking*), informasi ketersediaan yang tidak real-time, proses persetujuan yang tidak terpusat, ketiadaan *audit trail*, serta hak akses yang tidak terkontrol. CampusSpace menjawab kebutuhan tersebut dengan backend terpusat berbasis Go, Fiber v2, dan PostgreSQL yang menerapkan transaksi ACID, row-level locking, RBAC bisnis, serta pencatatan `booking_logs`.

**Gambaran alur kerja umum sistem:** Admin mengelola data master ruangan & penugasan approver → mahasiswa (`student`) melihat ruangan & mengecek ketersediaan jadwal → mahasiswa mengajukan reservasi dengan `Idempotency-Key` → sistem memverifikasi autentikasi, validasi RBAC, mengunci ruangan (`SELECT ... FOR UPDATE`), mengecek bentrok jadwal, lalu menyimpan booking (`pending`) & *initial log* secara atomik → pengelola ruangan (`approver` sesuai `approver_rooms`) meninjau dan menyetujui/menolak (`approved`/`rejected`) beserta catatan *(atau mahasiswa pemilik membatalkan → `cancelled`)* → seluruh perubahan status otomatis terekam kronologis di `booking_logs`. *(Arah pengembangan lanjutan: penyimpanan event atomik ke `outbox_events` → message broker Redis/Asynq → worker notifikasi & pemantau status dengan batas `timeout`/max retry serta auto-expire booking `pending`.)*

**Alur teknis singkat (HTTP → Database):** Request HTTP masuk melalui layer `middleware` (`Recover`, `RequestID`, `Logger`, serta `Authenticate` & `AuthorizeRoles`) → `route` (`route/route.go` sebagai satu-satunya pintu registrasi URL menuju `RoomRoute` di `route/room.go` dan `BookingRoute` di `route/booking.go`) → `app/service` (validasi business rules, RBAC detail, & SHA-256 `Idempotency-Key`) → `app/repository` (query parameterized SQL, locking, & transaksi atomik) → PostgreSQL.

## 2. Teknologi

- **Bahasa Pemrograman:** Go (`go.mod`: Go `1.26.6`)
- **HTTP Framework:** Fiber v2 (`github.com/gofiber/fiber/v2`)
- **Database:** PostgreSQL melalui `database/sql` (`github.com/jackc/pgx/v5/stdlib`)
- **Arsitektur:** Clean Architecture mengikuti struktur Modul 4 praktikum
- **Queue / Cache (Future Scope):** Redis dan Asynq *(belum digunakan dan belum termasuk implementasi aktif)*

## 3. Role Pengguna

### Student (Peminjam)

- Melihat daftar dan detail ruangan.
- Memeriksa ketersediaan ruangan.
- Mengajukan reservasi baru (hanya `student` aktif).
- Melihat riwayat reservasi dan audit log.
- Membatalkan pengajuan milik sendiri (`pending` atau `approved`).

### Approver (Pengelola Ruangan)

- Melihat pengajuan reservasi pada ruangan yang menjadi tanggung jawabnya (`approver_rooms`).
- Menyetujui (`approved`) atau menolak (`rejected`) reservasi berstatus `pending` pada ruangan yang ditugaskan kepadanya.
- Memberikan catatan atau alasan keputusan.

### Admin

- Mengelola data ruangan (CRUD & *soft delete*).
- Memantau seluruh data reservasi dan log.
- Mengelola akun pengguna dan penugasan ruangan *(target endpoint future scope)*.
- Tidak diperbolehkan mengajukan, menyetujui, menolak, atau membatalkan reservasi.

> **Mekanisme Autentikasi & Otorisasi Saat Ini:** Endpoint terproteksi diamankan oleh `middleware.Authenticate` (membaca header `X-User-ID`, memverifikasi akun aktif di PostgreSQL, dan menyimpan `user_id` serta `user_role` ke Fiber `Locals`) dan `middleware.AuthorizeRoles` (membatasi akses berdasarkan role `student`, `approver`, `admin`). Endpoint registrasi/login berbasis JWT masih menjadi *future scope*; saat nantinya ditingkatkan ke JWT, cukup mengganti pembacaan header di `middleware/auth.go` tanpa mengubah layer `route`, `service`, maupun `repository`.

## 4. Fitur Sistem dan Status Terkini

### Fitur yang sudah diimplementasikan

- **Health Check (`GET /`):** Pemeriksaan status layanan API dengan response envelope standar (publik).
- **Middleware Aplikasi, Autentikasi, & Otorisasi (`middleware/`):**
  - Middleware dasar di `middleware/middleware.go` (`Recover`, `RequestID`, `Logger`).
  - Middleware autentikasi & RBAC di `middleware/auth.go` (`Authenticate` via header `X-User-ID` ke PostgreSQL & `AuthorizeRoles`).
- **CRUD Data Ruangan (`/rooms/*`):**
  - Publik: `GET /rooms/`, `GET /rooms/:id`.
  - Khusus `admin`: `POST /rooms/`, `PUT /rooms/:id`, `DELETE /rooms/:id` (*soft delete* `is_active = false`).
- **Modul Users & Bookings (`/bookings/*`):**
  - Pengecekan ketersediaan ruangan (`GET /bookings/availability`, publik).
  - Pengajuan booking baru (`POST /bookings/`, khusus `student` aktif) dengan pencegahan *double booking* (`SELECT ... FOR UPDATE`), initial log atomik, dan perlindungan **`Idempotency-Key`** (`migrations/005`, SHA-256 payload ternormalisasi, TTL 24 jam, replay `201`, payload mismatch `409`, tanpa header `400`).
  - Daftar, filter, detail (`updated_at`), dan riwayat audit log (`GET /bookings/`, `GET /bookings/:id`, `GET /bookings/:id/logs` — wajib autentikasi).
  - Persetujuan, penolakan, dan pembatalan (`PATCH /bookings/:id/status`) sesuai RBAC middleware (`student` & `approver`), kepemilikan student, dan penugasan `approver_rooms` (`migrations/004`).
- **Satu Pintu Route & Struktur Testing Terpisah:**
  - Seluruh URL dan middleware didaftarkan terpusat di `route/route.go` (`RegisterRoutes`), tanpa menggunakan layer/istilah `controller` atau `handler` (`RoomRoute` & `BookingRoute`).
  - Unit tests di `tests/unit/middleware/` & `tests/unit/service/` serta integration tests PostgreSQL di `tests/integration/repository/` (dengan pengaman `campus_space_test`), dilengkapi [docs/CampusSpace_Postman_Collection.json](docs/CampusSpace_Postman_Collection.json).

### Pengembangan tambahan *(Future Scope — Di Luar Target Saat Ini)*

- Registrasi, login, dan manajemen sesi berbasis JWT/token kriptografis.
- Endpoint CRUD manajemen user dan penugasan `approver_rooms`.
- Notifikasi asynchronous menggunakan Transactional Outbox (`outbox_events`), Outbox Relay, Redis, Asynq, dan Notification Worker.

## 5. Rancangan Database

Skema database (`migrations/001`–`005`) terdiri dari enam tabel utama: `rooms`, `users`, `bookings`, `booking_logs`, `approver_rooms`, dan `idempotency_keys`.

### Diagram ERD

```mermaid
erDiagram
    USERS ||--o{ BOOKINGS : "mengajukan"
    ROOMS ||--o{ BOOKINGS : "dipesan_pada"
    BOOKINGS ||--o{ BOOKING_LOGS : "memiliki_riwayat"
    USERS ||--o{ BOOKING_LOGS : "aktor_perubahan"
    USERS ||--o{ APPROVER_ROOMS : "ditugaskan_sebagai_approver"
    ROOMS ||--o{ APPROVER_ROOMS : "dikelola_oleh"
    USERS ||--o{ IDEMPOTENCY_KEYS : "pemilik_key"

    USERS {
        bigserial id PK
        varchar name
        varchar email UK
        text password_hash
        varchar role
        boolean is_active
        timestamptz created_at
    }

    ROOMS {
        bigserial id PK
        varchar code UK
        varchar name
        varchar building
        int capacity
        boolean is_active
        timestamptz created_at
    }

    BOOKINGS {
        bigserial id PK
        bigint user_id FK
        bigint room_id FK
        text purpose
        timestamptz start_time
        timestamptz end_time
        varchar status
        timestamptz created_at
        timestamptz updated_at
    }

    BOOKING_LOGS {
        bigserial id PK
        bigint booking_id FK
        bigint actor_id FK
        varchar from_status
        varchar to_status
        text note
        timestamptz created_at
    }

    APPROVER_ROOMS {
        bigserial id PK
        bigint approver_id FK
        bigint room_id FK
        timestamptz created_at
    }

    IDEMPOTENCY_KEYS {
        bigserial id PK
        bigint user_id FK
        varchar endpoint
        varchar idempotency_key
        char request_hash
        int response_status
        jsonb response_body
        timestamptz created_at
        timestamptz expires_at
    }
```

### Tabel `rooms` (`migrations/001`)

| Kolom | Tipe | Keterangan |
| --- | --- | --- |
| `id` | `BIGSERIAL` | Primary key |
| `code` | `VARCHAR(50)` | Kode unik ruangan (`UNIQUE`) |
| `name` | `VARCHAR(100)` | Nama ruangan |
| `building` | `VARCHAR(100)` | Gedung atau lokasi ruangan |
| `capacity` | `INTEGER` | Kapasitas ruangan (`> 0`) |
| `is_active` | `BOOLEAN` | Status aktif ruangan (default `TRUE`) |
| `created_at` | `TIMESTAMPTZ` | Waktu pembuatan |

### Tabel `users` (`migrations/002`)

| Kolom | Tipe | Keterangan |
| --- | --- | --- |
| `id` | `BIGSERIAL` | Primary key |
| `name` | `VARCHAR(100)` | Nama pengguna |
| `email` | `VARCHAR(100)` | Email pengguna (`UNIQUE`) |
| `password_hash` | `TEXT` | Hash password (tidak diekspos JSON) |
| `role` | `VARCHAR(20)` | `student`, `approver`, `admin` |
| `is_active` | `BOOLEAN` | Status aktif user (default `TRUE`) |
| `created_at` | `TIMESTAMPTZ` | Waktu pembuatan |

### Tabel `bookings` (`migrations/003`)

| Kolom | Tipe | Keterangan |
| --- | --- | --- |
| `id` | `BIGSERIAL` | Primary key |
| `user_id` | `BIGINT` | Foreign key ke `users(id)` |
| `room_id` | `BIGINT` | Foreign key ke `rooms(id)` |
| `purpose` | `TEXT` | Tujuan reservasi |
| `start_time` | `TIMESTAMPTZ` | Waktu mulai (`< end_time`) |
| `end_time` | `TIMESTAMPTZ` | Waktu selesai |
| `status` | `VARCHAR(20)` | `pending`, `approved`, `rejected`, `cancelled` |
| `created_at` | `TIMESTAMPTZ` | Waktu pengajuan |
| `updated_at` | `TIMESTAMPTZ` | Waktu pembaruan status terakhir |

### Tabel `booking_logs` (`migrations/003`)

| Kolom | Tipe | Keterangan |
| --- | --- | --- |
| `id` | `BIGSERIAL` | Primary key |
| `booking_id` | `BIGINT` | Foreign key ke `bookings(id)` |
| `actor_id` | `BIGINT` | Foreign key ke `users(id)` |
| `from_status` | `VARCHAR(20)` | Status sebelumnya (`NULL` saat pengajuan awal) |
| `to_status` | `VARCHAR(20)` | Status setelah perubahan |
| `note` | `TEXT` | Catatan perubahan |
| `created_at` | `TIMESTAMPTZ` | Waktu pencatatan |

### Tabel `approver_rooms` (`migrations/004`)

| Kolom | Tipe | Keterangan |
| --- | --- | --- |
| `id` | `BIGSERIAL` | Primary key |
| `approver_id` | `BIGINT` | Foreign key ke `users(id)` |
| `room_id` | `BIGINT` | Foreign key ke `rooms(id)` |
| `created_at` | `TIMESTAMPTZ` | Waktu penugasan (`UNIQUE (approver_id, room_id)`) |

### Tabel `idempotency_keys` (`migrations/005`)

| Kolom | Tipe | Keterangan |
| --- | --- | --- |
| `id` | `BIGSERIAL` | Primary key |
| `user_id` | `BIGINT` | Foreign key ke `users(id)` |
| `endpoint` | `VARCHAR(100)` | Endpoint target (`POST /bookings/`) |
| `idempotency_key` | `VARCHAR(128)` | Nilai header `Idempotency-Key` (`UNIQUE (user_id, endpoint, idempotency_key)`) |
| `request_hash` | `CHAR(64)` | SHA-256 hex dari payload ternormalisasi |
| `response_status` | `INT` | HTTP status code hasil eksekusi (`201`) |
| `response_body` | `JSONB` | Body JSON response envelope untuk *replay* |
| `created_at` | `TIMESTAMPTZ` | Waktu pembuatan key |
| `expires_at` | `TIMESTAMPTZ` | Batas masa berlaku key (TTL 24 jam) |

### Rancangan Tabel Future Scope

- **`outbox_events` *(Future Scope)*:** Untuk pencatatan event notifikasi asynchronous.

## 6. Aturan Bisnis Reservasi

- `start_time` dan `end_time` wajib valid (bukan zero timestamp) dan `start_time < end_time`.
- Hanya `student` aktif (`is_active = TRUE`) yang boleh mengajukan booking; ruangan harus aktif (`is_active = TRUE`).
- Reservasi berstatus `pending` atau `approved` menahan slot waktu; `rejected` dan `cancelled` tidak menahan slot.
- Pengelola (`approver` aktif) hanya dapat menyetujui atau menolak reservasi `pending` pada ruangan yang terdaftar di `approver_rooms`.
- `student` aktif hanya dapat membatalkan reservasi miliknya sendiri; `admin` tidak boleh memutasi status booking.
- Setiap perubahan status booking dicatat secara atomik pada `booking_logs`.

Rumus overlap jadwal:

```text
existing.start_time < requested.end_time AND existing.end_time > requested.start_time
```

Pencegahan *double booking* di `BookingRepository.CreateWithLock` menggunakan transaksi PostgreSQL dan row-level locking (`SELECT ... FOR UPDATE` pada tabel `rooms`).

## 7. Struktur Project

```text
CampusSpace-Backend/
├── app/
│   ├── model/
│   ├── repository/
│   └── service/
├── config/
├── database/
├── docs/
│   ├── API_SPEC.md
│   ├── ARCHITECTURE.md
│   ├── CODING_STANDARDS.md
│   ├── CampusSpace_Postman_Collection.json
│   ├── FSD.md
│   ├── SRS.md
│   ├── SYSTEM_FLOW_AND_CODE_GUIDE.md
│   └── WORKFLOW_AND_TASKS.md
├── helper/
├── middleware/
├── migrations/
├── route/
├── tests/
│   ├── integration/
│   │   └── repository/
│   └── unit/
│       ├── middleware/
│       └── service/
├── .env.example
├── .gitignore
├── AGENTS.md
├── go.mod
├── go.sum
├── main.go
└── README.md
```

### Dokumentasi Proyek

- [docs/SYSTEM_FLOW_AND_CODE_GUIDE.md](docs/SYSTEM_FLOW_AND_CODE_GUIDE.md) — **Panduan penguasaan sistem & bedah kode lengkap** (alasan pemilihan proyek, alur request ujung-ke-ujung, dan contoh kode tiap layer).
- [docs/FSD.md](docs/FSD.md) — *Functional Specification Document* (matriks RBAC, alur fungsional, *sequence diagram*, dan *state machine* status).
- [docs/SRS.md](docs/SRS.md) — *Software Requirements Specification* (`FR-01`..`FR-13`, `NFR-01`..`NFR-07`, kriteria penerimaan).
- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) — Arsitektur Clean Architecture Modul 4, skema database, locking, dan `Idempotency-Key`.
- [docs/API_SPEC.md](docs/API_SPEC.md) — Spesifikasi endpoint REST API, request/response, dan pemetaan HTTP status code.
- [docs/CODING_STANDARDS.md](docs/CODING_STANDARDS.md) — Konvensi Go, kontrak interface, keamanan DB test, dan aturan kualitas.
- [docs/WORKFLOW_AND_TASKS.md](docs/WORKFLOW_AND_TASKS.md) — Panduan kerja tim, pembagian ownership, kontrak paralel, dan aturan Git.

## 8. Arsitektur Project (Clean Architecture Modul 4)

- **`app/model`:** Entity dan DTO request/response.
- **`app/repository`:** Interface dan implementasi akses database PostgreSQL (`database/sql`).
- **`app/service`:** Alur aplikasi, validasi, dan business rules.
- **`config`:** Pembacaan konfigurasi aplikasi dan database dari environment.
- **`database`:** Koneksi PostgreSQL (`pgx/v5/stdlib`) dan connection pool.
- **`helper`:** Pembungkus response JSON standar (`helper.Success` & `helper.Error` di `helper/response.go`).
- **`middleware`:** Middleware aplikasi (`Recover`, `RequestID`, `Logger` di `middleware.go`) serta autentikasi `X-User-ID` dan otorisasi RBAC (`Authenticate`, `AuthorizeRoles` di `auth.go`).
- **`route`:** Satu pintu registrasi seluruh URL & middleware di `route/route.go` serta eksekutor HTTP `RoomRoute` (`route/room.go`) dan `BookingRoute` (`route/booking.go`).
- **`tests`:** Pengujian terpisah antara `tests/unit/` (tanpa DB) dan `tests/integration/repository/` (PostgreSQL `campus_space_test`).
- **`main.go`:** Dependency wiring dan entry point server.

## 9. Menjalankan Project dan Pengujian

Pastikan Go dan PostgreSQL sudah terpasang.

```bash
git clone https://github.com/Arvvvii/CampusSpace-Backend.git
cd CampusSpace-Backend
go mod download
```

Siapkan database PostgreSQL (`campus_space` untuk development dan `campus_space_test` yang terpisah untuk integration test). Konfigurasi dibaca langsung dari environment variable oleh `config.Load()`; file `.env` tidak dimuat otomatis oleh aplikasi. Gunakan `.env.example` sebagai acuan:

- `APP_NAME` (default `CampusSpace`)
- `APP_PORT` (default `3000`)
- `DB_HOST` (default `localhost`)
- `DB_PORT` (default `5432`)
- `DB_USER` (default `postgres`)
- `DB_PASSWORD` (default kosong)
- `DB_NAME` (default `campus_space`)
- `DB_SSLMODE` (default `disable`)

Terapkan seluruh migration SQL (`001`–`005`) ke database yang sesuai via `psql`:

```bash
psql -U postgres -d campus_space -f migrations/001_create_rooms_table.sql
psql -U postgres -d campus_space -f migrations/002_create_users_table.sql
psql -U postgres -d campus_space -f migrations/003_create_bookings_and_logs_table.sql
psql -U postgres -d campus_space -f migrations/004_create_approver_rooms_table.sql
psql -U postgres -d campus_space -f migrations/005_create_idempotency_keys_table.sql
```

Jalankan server:

```bash
go run .
```

Menjalankan pemeriksaan dan pengujian:

```bash
# Verifikasi kompilasi dan analisis statis
go build ./...
go vet ./...

# Unit tests (murni Go dengan mock, tanpa PostgreSQL)
go test -v -count=1 ./tests/unit/...

# Integration tests repository (WAJIB pada database uji campus_space_test)
# Bash / Git Bash:
TEST_DB_NAME=campus_space_test go test -tags=integration -count=1 -v ./tests/integration/repository
# PowerShell:
# $env:TEST_DB_NAME="campus_space_test"; go test -tags=integration -count=1 -v ./tests/integration/repository
```

## 10. Anggota Kelompok

| Nama                       | NIM       | Peran                                     |
| -------------------------- | --------- | ----------------------------------------- |
| M. Arviansyah Desta Andini | 434241003 | Git Master, Integrasi, & Dokumentasi      |
| Marsha Adhia Camilla       | 434241005 | Database & Repository                     |
| Robithoh Ahmad             | 434241014 | Model, Service, Route, & Business Rules   |

## 11. Ringkasan Status Pengembangan

| Komponen | Status |
| --- | --- |
| Struktur project Go/Fiber, `config`, koneksi PostgreSQL (`pgx/v5/stdlib`), Health check `GET /` | Terintegrasi di `main` |
| CRUD Rooms (`/rooms/*`, `migrations/001`, soft delete) | Terintegrasi di `main` |
| Modul Booking & User (`migrations/002`–`004`, model, repo + `openSafeTestDB`, service RBAC, route, wiring `main.go`, Postman Collection) | Terintegrasi di `main` (PR #23, #24, #26) — terverifikasi unit, integration DB, & live Postman |
| Satu pintu registrasi `route/route.go` & middleware (`Recover`, `RequestID`, `Logger`, `Authenticate` `X-User-ID`, `AuthorizeRoles`) | Sudah diimplementasikan & lulus unit test (`tests/unit/middleware/`) |
| Migrasi struktur folder testing ke `tests/unit/` & `tests/integration/` | Terintegrasi di `main` (PR #28 `tests/integration/repository/` & PR #30 `tests/unit/service/`) |
| `Idempotency-Key` (`idempotency_keys`, `migrations/005`) | Sudah diimplementasikan (PostgreSQL + SHA-256 + TTL 24 jam + replay `201` / mismatch `409` / missing `400`) |
| Registrasi/Login JWT, User CRUD API, Transactional Outbox, Redis, Asynq, Worker | Future scope *(di luar target saat ini)* |
