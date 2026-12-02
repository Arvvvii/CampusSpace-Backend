# CampusSpace Backend

REST API untuk sistem reservasi ruangan dan laboratorium kampus secara terpusat (fokus layanan backend REST API, tanpa antarmuka klien).

## 1. Deskripsi Sistem

CampusSpace merupakan layanan backend yang dirancang untuk membantu civitas akademika melakukan reservasi fasilitas kampus, seperti laboratorium komputer, ruang seminar, aula, dan ruang organisasi mahasiswa.

Sistem ini bertujuan mempermudah pengelolaan inventaris ruangan, memeriksa ketersediaan jadwal, mengatur alur persetujuan reservasi oleh pengelola ruangan, mencegah terjadinya pemesanan ganda (*double booking*), serta mencatat riwayat perubahan status secara kronologis.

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

> **Catatan Autentikasi Saat Ini:** Middleware autentikasi dan otorisasi (`middleware/`) belum diimplementasikan. Untuk keperluan pengujian pada tahap integrasi Booking, identitas `user_id`/`actor_id` berasal dari `c.Locals("user_id")` atau *fallback* JSON payload sementara yang tidak aman untuk produksi.

## 4. Fitur Sistem dan Status Terkini

### Sudah terintegrasi di `main`

- **Health Check (`GET /`):** Pemeriksaan status layanan API dengan response envelope standar.
- **CRUD Data Ruangan (`/rooms/*`):**
  - `GET /rooms/` — daftar ruangan.
  - `GET /rooms/:id` — detail ruangan.
  - `POST /rooms/` — tambah ruangan.
  - `PUT /rooms/:id` — perbarui ruangan.
  - `DELETE /rooms/:id` — *soft delete* dengan mengubah `is_active` menjadi `false`.

### Dalam proses integrasi dan verifikasi (`dev/marsha`, `dev/robithoh`, `dev/arvi`)

- **Modul Users & Bookings (`/bookings/*`):**
  - Pengecekan ketersediaan ruangan (`GET /bookings/availability`).
  - Pengajuan booking baru (`POST /bookings/`) dengan pencegahan *double booking* (`SELECT ... FOR UPDATE`) dan initial log atomik.
  - Daftar, filter, detail, dan riwayat audit log (`GET /bookings/`, `GET /bookings/:id`, `GET /bookings/:id/logs`).
  - Persetujuan, penolakan, dan pembatalan (`PATCH /bookings/:id/status`) sesuai RBAC, kepemilikan student, dan penugasan `approver_rooms`.
  - *(Catatan aktual: PR #23 Robithoh untuk model, `BookingService` RBAC, `route/booking.go`, dan unit test sudah masuk `main`, serta wiring `main.go` dan `docs/CampusSpace_Postman_Collection.json` sudah disiapkan di `dev/arvi`; pengujian end-to-end penuh masih menunggu PR Marsha untuk `migrations/002`–`004`, `UserRepository.is_active`, dan `BookingRepository.IsApproverAssigned` + `updated_at`).*

### Prioritas finalisasi tahap berikutnya *(Rancangan Target)*

- **`Idempotency-Key` pada `POST /bookings/`:** Menggunakan PostgreSQL (`idempotency_keys`, `migrations/005`, tanpa Redis) untuk mencegah booking ganda akibat *retry* request. *(Baru dikerjakan setelah modul Booking selesai diintegrasikan ke `main` dan teruji).*

### Pengembangan tambahan *(Future Scope — Di Luar Target Saat Ini)*

- Registrasi, login, autentikasi (JWT/session), dan authorization middleware (`middleware/`).
- Endpoint CRUD manajemen user dan penugasan `approver_rooms`.
- Notifikasi asynchronous menggunakan Transactional Outbox (`outbox_events`), Outbox Relay, Redis, Asynq, dan Notification Worker.

## 5. Rancangan Database

Skema database inti terdiri dari tabel aktual di `migrations/001`–`003` (`rooms`, `users`, `bookings`, `booking_logs`) ditambah tabel `approver_rooms` (`migrations/004`) pada tahap penyelesaian Booking:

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

### Tabel `users` (`migrations/002` — sedang dilengkapi `is_active`)

| Kolom | Tipe | Keterangan |
| --- | --- | --- |
| `id` | `BIGSERIAL` | Primary key |
| `name` | `VARCHAR(100)` | Nama pengguna |
| `email` | `VARCHAR(100)` | Email pengguna (`UNIQUE`) |
| `password_hash` | `TEXT` | Hash password (tidak diekspos JSON) |
| `role` | `VARCHAR(20)` | `student`, `approver`, `admin` |
| `is_active` | `BOOLEAN` | Status aktif user *(target perbaikan `002`)* |
| `created_at` | `TIMESTAMPTZ` | Waktu pembuatan |

### Tabel `bookings` (`migrations/003` — sedang dilengkapi `updated_at` & index komposit)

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
| `updated_at` | `TIMESTAMPTZ` | Waktu pembaruan status *(target perbaikan `003`)* |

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

### Tabel `approver_rooms` *(Target Penyelesaian Booking — `migrations/004`)*

| Kolom | Tipe | Keterangan |
| --- | --- | --- |
| `id` | `BIGSERIAL` | Primary key |
| `approver_id` | `BIGINT` | Foreign key ke `users(id)` |
| `room_id` | `BIGINT` | Foreign key ke `rooms(id)` |
| `created_at` | `TIMESTAMPTZ` | Waktu penugasan (`UNIQUE (approver_id, room_id)`) |

### Rancangan Tabel Tahap Berikutnya & Future Scope

- **`idempotency_keys` *(Prioritas Finalisasi Berikutnya — Belum Dimigrasi)*:** Kolom `id`, `user_id`, `endpoint`, `idempotency_key`, `request_hash` (SHA-256), `response_status`, `response_body`, `created_at`, `expires_at` (TTL 24 jam), dengan constraint `UNIQUE (user_id, endpoint, idempotency_key)`. Rancangan lengkap di [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) Bagian 5.3.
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
│   ├── SRS.md
│   └── WORKFLOW_AND_TASKS.md
├── helper/
├── middleware/
├── migrations/
├── route/
├── .env.example
├── .gitignore
├── AGENTS.md
├── go.mod
├── go.sum
├── main.go
└── README.md
```

### Dokumentasi Proyek

- [docs/WORKFLOW_AND_TASKS.md](docs/WORKFLOW_AND_TASKS.md) — **Panduan kerja utama**, pembagian ownership final, kontrak paralel, urutan tugas Marsha/Robithoh/Arvi, dan aturan Git/`stash@{0}`.
- [docs/CODING_STANDARDS.md](docs/CODING_STANDARDS.md) — Konvensi Go, kontrak interface, keamanan DB test, dan aturan kualitas.
- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) — Arsitektur Clean Architecture Modul 4, skema database, locking, dan rancangan `Idempotency-Key`.
- [docs/API_SPEC.md](docs/API_SPEC.md) — Spesifikasi endpoint REST API, request/response, dan pemetaan HTTP status code.
- [docs/SRS.md](docs/SRS.md) — *Software Requirements Specification* (`FR-01`..`FR-13`, `NFR-01`..`NFR-07`, kriteria penerimaan).

## 8. Arsitektur Project (Clean Architecture Modul 4)

- **`app/model`:** Entity dan DTO request/response.
- **`app/repository`:** Interface dan implementasi akses database PostgreSQL (`database/sql`).
- **`app/service`:** Alur aplikasi, validasi, dan business rules.
- **`config`:** Pembacaan konfigurasi aplikasi dan database dari environment.
- **`database`:** Koneksi PostgreSQL (`pgx/v5/stdlib`) dan connection pool.
- **`helper`:** Placeholder fungsi bantuan lintas package.
- **`middleware`:** Placeholder middleware aplikasi *(future scope auth/RBAC)*.
- **`route`:** Pendaftaran endpoint Fiber dan pemetaan HTTP request/error ke service.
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

Terapkan migration SQL yang tersedia ke database yang sesuai via `psql`:

```bash
psql -U postgres -d campus_space -f migrations/001_create_rooms_table.sql
psql -U postgres -d campus_space -f migrations/002_create_users_table.sql
psql -U postgres -d campus_space -f migrations/003_create_bookings_and_logs_table.sql
```

*(Catatan: `migrations/004_create_approver_rooms_table.sql` sedang disiapkan dalam penyelesaian tahap Booking).*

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
go test -v -count=1 ./...

# Integration tests repository (WAJIB arahkan ke database uji campus_space_test)
TEST_DB_NAME=campus_space_test go test -tags=integration -v ./app/repository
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
| Struktur project Go/Fiber, `config`, dan koneksi PostgreSQL (`pgx/v5/stdlib`) | Implemented & Terintegrasi di `main` |
| Health check `GET /` & CRUD Rooms (`/rooms/*`, `migrations/001`, soft delete) | Implemented & Terintegrasi di `main` |
| Build (`go build ./...`), `go vet ./...`, dan unit test service di `main` | Lulus (terverifikasi pada audit `c2b63d8`) |
| Booking & User (`002` `is_active`, `003` `updated_at`, `004` `approver_rooms`, RBAC, error mapping route, wiring `main.go`) | Dalam proses integrasi & perbaikan (`dev/marsha` & `dev/robithoh`) |
| `helper/response.go` dan `route/route.go` | Opsi perapihan struktur *(belum dipisahkan)* |
| `Idempotency-Key` (`idempotency_keys`, `migrations/005`) | Rancangan target fase berikutnya *(setelah Booking selesai)* |
| Auth/JWT, `middleware/`, User CRUD API, Transactional Outbox, Redis, Asynq, Worker | Future scope *(di luar target saat ini)* |
