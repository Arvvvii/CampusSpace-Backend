# ARCHITECTURE.md — Rancangan Sistem, Database, dan Keandalan CampusSpace

## 1. Ringkasan sistem, alasan pemilihan project, dan alur sistem

CampusSpace adalah backend REST API untuk reservasi fasilitas kampus, seperti laboratorium komputer, ruang seminar, aula, dan ruang organisasi mahasiswa.

**Alasan pemilihan project:** Pengelolaan peminjaman ruangan kampus secara manual kerap menimbulkan benturan jadwal (*double booking*), ketersediaan ruangan tidak real-time, alur persetujuan pengelola tidak terpusat, ketiadaan *audit trail*, dan lemahnya pemisahan hak akses. CampusSpace dirancang sebagai layanan backend terpusat dengan transaksi PostgreSQL, row-level locking, RBAC bisnis, dan audit log kronologis.

**Alur tanggung jawab layer (Clean Architecture Modul 4):**

```text
HTTP Request
  └──> Middleware (middleware/ — pemeriksaan request sesuai middleware yang tersedia)
         └──> Route (route/route.go -> route/room.go & route/booking.go: parsing request, panggil service, mapping error ke HTTP response)
                └──> Service (app/service: validasi business rules, RBAC, domain error)
                       └──> Repository (app/repository: query parameterized SQL, transaksi, locking)
                              └──> Model (app/model: entity & DTO) <-> PostgreSQL
```

Tiga role dalam rancangan dan aturan bisnis sistem:

- `student`: peminjam.
- `approver`: pengelola ruangan.
- `admin`: administrator.

Hak akses bisnis per role:

- **Student:**
  - Melihat ruangan dan memeriksa ketersediaan ruangan.
  - Mengajukan booking baru (hanya `student` berstatus aktif `is_active = TRUE`).
  - Membatalkan (`cancelled`) booking miliknya sendiri yang masih berstatus `pending` atau `approved`.
  - Melihat riwayat booking.
  - Tidak boleh menyetujui (`approved`), menolak (`rejected`), atau membatalkan booking milik user lain.
- **Approver:**
  - Melihat pengajuan booking pada ruangan yang menjadi tanggung jawabnya (terdaftar di `approver_rooms`).
  - Menyetujui (`approved`) atau menolak (`rejected`) booking berstatus `pending` pada ruangan yang ditugaskan kepadanya, disertai catatan/alasan opsional.
  - Tidak boleh membatalkan (`cancelled`) booking maupun memutuskan booking untuk ruangan di luar penugasannya.
- **Admin:**
  - Mengelola data ruangan, mengelola akun/role pengguna *(target future scope API)*, dan memantau data booking.
  - Tidak boleh mengajukan booking maupun melakukan `approved`, `rejected`, atau `cancelled` terhadap booking.

**Catatan autentikasi & otorisasi:** Autentikasi (login/JWT/session) dan authorization middleware di layer HTTP belum diimplementasikan (`middleware/` masih kosong dan berstatus *future scope*). Aturan hak akses di atas diterapkan pada layer service menggunakan `user_id`/`actor_id` pengujian (dengan kesiapan membaca `c.Locals("user_id")` dan *fallback* body sementara yang tidak aman untuk produksi). Setelah auth/middleware tersedia di tahap lanjutan, identitas aktor wajib diambil dari authenticated request context.

## 2. Teknologi dan arsitektur

| Area           | Teknologi/status                                                                 |
| -------------- | -------------------------------------------------------------------------------- |
| Bahasa         | Go                                                                               |
| HTTP framework | Fiber v2                                                                         |
| Database       | PostgreSQL melalui `database/sql` dengan driver `github.com/jackc/pgx/v5/stdlib` |
| Arsitektur     | Clean Architecture mengikuti Modul 4                                             |
| Queue/cache    | Redis + Asynq (future scope / di luar target finalisasi saat ini)                |

Struktur package:

```text
app/model       Entity dan DTO
app/repository  Interface dan implementasi akses database
app/service     Alur aplikasi dan business rules
config          Konfigurasi aplikasi, environment, logger
database        Koneksi PostgreSQL dan connection pool
helper          Fungsi bantuan lintas package (saat ini placeholder)
middleware      Middleware aplikasi (target middleware dasar vs auth JWT future scope; saat ini placeholder)
route           Registrasi endpoint HTTP (target satu pintu route/route.go + route/room.go + route/booking.go)
migrations      SQL migration (001-004)
main.go         Dependency wiring dan entry point
```

Jangan menambahkan folder/layer `controller`, `handler`, `usecase`, atau `delivery`; struktur mengikuti Modul 4.

**Struktur route & middleware:**
- `route/route.go` *(sudah terintegrasi di `main`, PR #29)*: satu pintu registrasi seluruh endpoint (`RegisterRoutes`) dan pemasangan middleware dasar.
- `route/room.go` *(sudah ada)*: endpoint khusus Rooms (`RegisterRoomRoutes`).
- `route/booking.go` *(sudah ada)*: endpoint khusus Bookings (`RegisterBookingRoutes`).
- `middleware/middleware.go` *(sudah terintegrasi di `main`, PR #29)*: memasang **middleware dasar aplikasi (non-JWT)** yaitu `Recover`, `RequestID`, dan `Logger` (tanpa mencatat body/header sensitif dan tanpa dependency eksternal baru). **Authentication & authorization berbasis JWT/session** tetap berstatus **Future Scope** (belum diimplementasikan).

**Status implementasi package pada `main` saat ini (`f9e33e0`):**

- **Sudah terintegrasi di `main` & terverifikasi:**
  - Fondasi `config/`, `database/`, health check `GET /`, serta CRUD Rooms (`migrations/001`, `room.go`, `room_repository.go`, `room_service.go`, `route/room.go`).
  - Modul Users & Bookings: model (`app/model/user.go`, `booking.go`), service RBAC & validasi (`app/service/booking_service.go`), route (`route/booking.go`) *(PR #23 Robithoh)*; wiring `main.go` & `docs/CampusSpace_Postman_Collection.json` *(PR #24 Arvi)*; `migrations/002`–`004` (`users.is_active`, `bookings.updated_at` + composite index, `approver_rooms`), `UserRepository`, `BookingRepository` (`IsApproverAssigned`, `FOR SHARE`/`FOR UPDATE`, `updated_at`), dan pengaman `openSafeTestDB` (`campus_space_test`) *(PR #26 Marsha)*.
  - Satu pintu registrasi `route/route.go` (`RegisterRoutes`) dan middleware dasar aplikasi non-JWT `middleware/middleware.go` (`Recover`, `RequestID`, `Logger`) *(PR #29 Arvi)*.
  - Struktur folder testing terpisah: integration tests di `tests/integration/repository/` *(PR #28 Arvi)* dan unit tests di `tests/unit/service/` *(PR #30 Robithoh)*.
  - *Verifikasi akhir:* `go build ./...`, `go vet ./...`, unit tests (`./tests/unit/...`), integration tests PostgreSQL (`./tests/integration/repository` pada `campus_space_test`), dan pengujian live end-to-end menggunakan Postman Collection telah dijalankan dan lulus.
- **Prioritas finalisasi fungsional berikutnya (belum diimplementasikan):** `Idempotency-Key` pada `POST /bookings/` dan tabel PostgreSQL `idempotency_keys` (`migrations/005`).
- **Future scope (di luar target saat ini):** Registrasi/login, JWT/session, middleware auth/RBAC berbasis token, API manajemen user & penugasan approver, Transactional Outbox, Outbox Relay, Redis, Asynq, dan Notification Worker. *(Dependency JWT/crypto maupun Redis/Asynq tidak boleh ditambahkan ke `go.mod` tanpa persetujuan tim).*

## 3. Skema database inti

Skema database inti (`migrations/001`–`004`) terdiri atas `rooms`, `users`, `bookings`, `booking_logs`, serta tabel relasi `approver_rooms`.

### 3.1 `users` *(sudah dimigrasi pada `002_create_users_table.sql`, PR #26)*

| Kolom           | Tipe rancangan | Keterangan                                                       |
| --------------- | -------------- | ---------------------------------------------------------------- |
| `id`            | BIGSERIAL      | Primary key                                                      |
| `name`          | VARCHAR(100)   | Nama pengguna, NOT NULL                                          |
| `email`         | VARCHAR(100)   | Email, UNIQUE dan NOT NULL                                       |
| `password_hash` | TEXT           | Password hash, NOT NULL (tidak diekspos JSON, tag `json:"-"`)    |
| `role`          | VARCHAR(20)    | `student`, `approver`, `admin`                                   |
| `is_active`     | BOOLEAN        | Status aktif user, NOT NULL, default TRUE                        |
| `created_at`    | TIMESTAMPTZ    | Default waktu pembuatan                                          |

### 3.2 `rooms` *(sudah diimplementasikan pada `001_create_rooms_table.sql`)*

| Kolom        | Tipe rancangan | Keterangan                     |
| ------------ | -------------- | ------------------------------ |
| `id`         | BIGSERIAL      | Primary key                    |
| `code`       | VARCHAR(50)    | Kode unik, UNIQUE dan NOT NULL |
| `name`       | VARCHAR(100)   | Nama ruangan, NOT NULL         |
| `building`   | VARCHAR(100)   | Gedung/lokasi, NOT NULL        |
| `capacity`   | INTEGER        | NOT NULL dan harus > 0         |
| `is_active`  | BOOLEAN        | NOT NULL, default TRUE         |
| `created_at` | TIMESTAMPTZ    | Default waktu pembuatan        |

`DELETE /rooms/:id` diimplementasikan sebagai soft delete: mengubah `is_active` menjadi `false`, bukan menghapus row secara fisik, agar relasi/histori booking tetap terjaga.

### 3.3 `bookings` *(sudah dimigrasi pada `003_create_bookings_and_logs_table.sql`, PR #26)*

| Kolom        | Tipe rancangan | Keterangan                                                                  |
| ------------ | -------------- | --------------------------------------------------------------------------- |
| `id`         | BIGSERIAL      | Primary key                                                                 |
| `user_id`    | BIGINT         | Foreign key ke `users(id)`, NOT NULL                                        |
| `room_id`    | BIGINT         | Foreign key ke `rooms(id)`, NOT NULL                                        |
| `purpose`    | TEXT           | Tujuan reservasi, NOT NULL                                                  |
| `start_time` | TIMESTAMPTZ    | Waktu mulai, NOT NULL                                                       |
| `end_time`   | TIMESTAMPTZ    | Waktu selesai, NOT NULL (`start_time < end_time`)                           |
| `status`     | VARCHAR(20)    | `pending`, `approved`, `rejected`, `cancelled` (default `pending`)          |
| `created_at` | TIMESTAMPTZ    | Waktu pengajuan, NOT NULL, default `CURRENT_TIMESTAMP`                      |
| `updated_at` | TIMESTAMPTZ    | Waktu pembaruan terakhir, NOT NULL, default `CURRENT_TIMESTAMP`             |

Index pada `bookings`: `idx_bookings_user_id`, `idx_bookings_room_id`, `idx_bookings_status`, serta `idx_bookings_room_status_time (room_id, status, start_time, end_time)`.

### 3.4 `booking_logs` *(sudah dimigrasi pada `003_create_bookings_and_logs_table.sql`)*

| Kolom         | Tipe rancangan | Keterangan                                       |
| ------------- | -------------- | ------------------------------------------------ |
| `id`          | BIGSERIAL      | Primary key                                      |
| `booking_id`  | BIGINT         | Foreign key ke `bookings(id)`, NOT NULL          |
| `actor_id`    | BIGINT         | Foreign key ke `users(id)`, NOT NULL             |
| `from_status` | VARCHAR(20)    | Status sebelumnya; `NULL` untuk initial status   |
| `to_status`   | VARCHAR(20)    | Status setelah perubahan, NOT NULL               |
| `note`        | TEXT           | Catatan/alasan perubahan                         |
| `created_at`  | TIMESTAMPTZ    | Waktu pencatatan, NOT NULL                       |

`from_status` dan `to_status` pada `booking_logs` dibatasi pada nilai `pending`, `approved`, `rejected`, atau `cancelled`; `from_status` boleh `NULL` hanya untuk pencatatan status awal booking.

### 3.5 `approver_rooms` *(sudah dimigrasi pada `004_create_approver_rooms_table.sql`, PR #26)*

| Kolom         | Tipe rancangan | Keterangan                                                |
| ------------- | -------------- | --------------------------------------------------------- |
| `id`          | BIGSERIAL      | Primary key                                               |
| `approver_id` | BIGINT         | Foreign key ke `users(id)`, NOT NULL                      |
| `room_id`     | BIGINT         | Foreign key ke `rooms(id)`, NOT NULL                      |
| `created_at`  | TIMESTAMPTZ    | Waktu pencatatan, NOT NULL, default `CURRENT_TIMESTAMP`   |

Constraint: `UNIQUE (approver_id, room_id)` untuk mencegah duplikasi penugasan approver pada ruangan yang sama. Validasi bahwa `approver_id` memiliki role `approver` aktif dilakukan pada layer aplikasi/service.

### Relasi Tabel

- `users.id` → `bookings.user_id`
- `rooms.id` → `bookings.room_id`
- `bookings.id` → `booking_logs.booking_id`
- `users.id` → `booking_logs.actor_id`
- `users.id` → `approver_rooms.approver_id`
- `rooms.id` → `approver_rooms.room_id`

## 4. Aturan bisnis reservasi

Aturan bisnis modul booking:

1. `start_time` harus lebih awal daripada `end_time` (`start_time < end_time`), dan keduanya tidak boleh bernilai kosong/zero (`!IsZero()`).
2. Hanya `student` berstatus aktif (`is_active = TRUE`) yang boleh mengajukan booking baru; `admin` dan `approver` tidak boleh mengajukan booking.
3. Hanya ruangan aktif (`is_active = TRUE`) yang dapat dipesan.
4. Booking baru wajib dibuat dengan status awal `pending` dan selalu mencatat initial log pada `booking_logs` (`from_status = NULL`, `to_status = 'pending'`).
5. Status `pending` dan `approved` menahan slot waktu ruangan.
6. Status `rejected` dan `cancelled` tidak menahan slot waktu ruangan.
7. Setiap perubahan status yang valid wajib menghasilkan tepat satu catatan baru di `booking_logs` dan memperbarui `bookings.updated_at` secara atomik dalam satu transaksi.

### Matriks transisi status booking

Status yang diperbolehkan: `pending`, `approved`, `rejected`, `cancelled`.

| Dari Status   | Ke Status     | Diperbolehkan | Aktor yang Berwenang                                           |
| ------------- | ------------- | ------------- | -------------------------------------------------------------- |
| `pending`     | `approved`    | Ya            | `approver` aktif yang ditugaskan ke ruangan (`approver_rooms`) |
| `pending`     | `rejected`    | Ya            | `approver` aktif yang ditugaskan ke ruangan (`approver_rooms`) |
| `pending`     | `cancelled`   | Ya            | `student` aktif pemilik booking                                |
| `approved`    | `cancelled`   | Ya            | `student` aktif pemilik booking                                |
| `rejected`    | *(apa pun)*   | Tidak         | Terminal — tidak boleh diaktifkan kembali                      |
| `cancelled`   | *(apa pun)*   | Tidak         | Terminal — tidak boleh diaktifkan kembali                      |
| *(lainnya)*   | *(lainnya)*   | Tidak         | Ditolak (`409 Conflict`)                                       |

`admin` tidak boleh melakukan `approved`, `rejected`, maupun `cancelled`. Untuk mengajukan ulang slot setelah `rejected` atau `cancelled`, pengguna harus membuat booking baru.

### Rumus konflik jadwal

Dua rentang waktu bertabrakan jika:

```text
existing.start_time < requested.end_time
AND existing.end_time > requested.start_time
```

Rentang yang tepat bersentuhan pada batas waktu (misalnya `09:00–10:00` dan `10:00–11:00`) tidak dianggap overlap menurut rumus tersebut sehingga tetap diperbolehkan.

## 5. Transaksi, race condition, dan idempotency booking

*Status bagian ini: mekanisme locking dasar sudah ada pada `booking_repository.go`, tetapi penyelesaian `is_active`, `updated_at`, `approver_rooms`, RBAC, dan wiring `main.go` sedang dalam proses integrasi. `Idempotency-Key` masih berstatus **Rancangan Target** (fase berikutnya setelah Booking selesai).*

### 5.1 Pencegahan double booking

Race condition dapat terjadi jika dua request memeriksa slot yang sama sebelum salah satunya menyimpan booking. Rancangan yang digunakan adalah transaksi PostgreSQL dengan pessimistic locking pada baris ruangan (`rooms`) dan pembacaan status aktif user:

```sql
BEGIN;

-- 1. Verifikasi user aktif dan role student
SELECT is_active, role
FROM users
WHERE id = $1
FOR SHARE;

-- 2. Kunci row ruangan agar request concurrent pada room yang sama berjalan serial
SELECT id, is_active
FROM rooms
WHERE id = $2
FOR UPDATE;

-- 3. Periksa booking berstatus pending/approved dengan rentang waktu overlap

-- 4. Jika ruangan aktif dan tidak ada konflik, INSERT booking (status = 'pending')
--    dan INSERT initial log ke booking_logs dalam transaksi yang sama

COMMIT;
```

Semua jalur pembuatan booking untuk `room_id` yang sama wajib mengunci baris ruangan yang sama sebelum memeriksa konflik. Pengecekan di luar transaksi tidak memenuhi rancangan ini.

Untuk perubahan status (`UpdateStatus`), transaksi mengunci baris booking target dengan `SELECT status FROM bookings WHERE id = $1 FOR UPDATE` guna mencegah lost update dan pelanggaran transisi status saat request bersamaan, serta memperbarui `updated_at = CURRENT_TIMESTAMP` dan mencatat `booking_logs` dalam transaksi yang sama.

### 5.2 ACID

- **Atomicity:** Insert/update booking dan pencatatan `booking_logs` dijalankan dalam satu transaksi PostgreSQL. Jika insert log gagal, seluruh transaksi booking wajib rollback.
- **Consistency:** Validasi service, check constraint (`start_time < end_time`, `status`), unique constraint, dan foreign key menjaga integritas data.
- **Isolation:** Row-level locking (`FOR UPDATE`) pada `rooms` dan `bookings` mencegah dua transaksi mengambil slot konflik atau mengubah status yang sama secara bersamaan.
- **Durability:** Perubahan yang berhasil di-commit disimpan secara persisten oleh PostgreSQL.

### 5.3 Idempotency-Key *(Rancangan Target — Belum Masuk Implementasi Aktif)*

> **Status:** Fitur ini **belum diimplementasikan** dan **belum menjadi task aktif** selama penyelesaian & integrasi modul Booking masih berjalan. Bagian ini menjadi kontrak resmi fase berikutnya setelah modul Booking terintegrasi dan teruji di `main`.

Mekanisme ini mencegah pembuatan booking ganda apabila klien mengirim request `POST /bookings/` yang sama lebih dari sekali (misalnya akibat klik tombol berulang, koneksi terputus, atau *retry*). Seluruh mekanisme menggunakan **PostgreSQL dan `database/sql` tanpa Redis, worker, scheduler khusus, maupun Outbox**.

#### Struktur Tabel `idempotency_keys` (Rancangan `migrations/005`)

| Kolom | Tipe | Keterangan |
| :--- | :--- | :--- |
| `id` | `BIGSERIAL PRIMARY KEY` | Identitas baris internal |
| `user_id` | `BIGINT NOT NULL REFERENCES users(id)` | Pemilik key agar key antar user tidak saling bertabrakan |
| `endpoint` | `VARCHAR(100) NOT NULL` | Penanda endpoint target (`POST /bookings/`) |
| `idempotency_key` | `VARCHAR(128) NOT NULL` | Nilai header `Idempotency-Key` dari klien |
| `request_hash` | `CHAR(64) NOT NULL` | Hash SHA-256 dari payload request yang sudah dinormalisasi |
| `response_status` | `INT NULL` | HTTP status code hasil eksekusi (misal `201`) |
| `response_body` | `JSONB NULL` | Body JSON respons akhir agar bisa diputar ulang (*replay*) |
| `created_at` | `TIMESTAMPTZ NOT NULL DEFAULT NOW()` | Waktu key pertama kali dibuat |
| `expires_at` | `TIMESTAMPTZ NOT NULL` | Batas masa berlaku key (`created_at + INTERVAL '24 hours'`) |

Unique constraint wajib: `UNIQUE (user_id, endpoint, idempotency_key)`.

#### Ketentuan Desain Resmi
1. **Endpoint & Kewajiban Header:** Berlaku pada `POST /bookings/`. **Setelah fitur diimplementasikan**, header HTTP `Idempotency-Key` **WAJIB** dikirim oleh klien; request tanpa header atau dengan nilai kosong ditolak dengan HTTP **`400 Bad Request`** dan response envelope standar. *(Sebelum fitur aktif, `POST /bookings/` tetap mengikuti perilaku aktual tanpa mewajibkan header ini).*
2. **Penggunaan Key oleh Klien:** Setiap pengajuan booking baru wajib memakai key unik baru; retry atas operasi yang sama wajib memakai key dan payload yang sama.
3. **Normalisasi & SHA-256 `request_hash`:** Server menghitung SHA-256 atas payload yang sudah dinormalisasi (`user_id`, `room_id`, `purpose` yang sudah di-trim, `start_time` & `end_time` UTC RFC3339).
4. **Replay Valid (`201`) vs Payload Berbeda (`409 Conflict`):** Key sama dan payload ternormalisasi sama dalam TTL berlaku (24 jam) mengembalikan `response_status` dan `response_body` yang tersimpan tanpa membuat booking baru. Key sama dengan payload berbeda menghasilkan **`409 Conflict`**.
5. **Transaksi Atomik & Concurrency:** Klaim key (`INSERT ... ON CONFLICT (user_id, endpoint, idempotency_key) DO NOTHING` + `SELECT ... FOR UPDATE` bila konflik — bukan pola `SELECT` lalu `INSERT` biasa), locking ruangan, pembuatan `bookings`, dan pembuatan initial `booking_logs` dikelola secara konsisten dalam transaksi PostgreSQL. **Jangan menyimpan `response_status`/`response_body` sukses sebelum transaksi booking dan initial log berhasil di-commit.**
6. **TTL 24 Jam & Pembersihan Key Kedaluwarsa:** Masa berlaku key ditetapkan **24 jam**. Mengingat `UNIQUE (user_id, endpoint, idempotency_key)`, record lama yang sudah melewati `expires_at < NOW()` dibersihkan atau diganti secara aman **ketika ada request baru yang memerlukan pemeriksaan key** (tanpa Redis, worker, atau scheduler khusus) sebelum key yang sama dapat digunakan kembali.
7. **Kriteria Pengujian Minimal (8 Skenario):** (1) request pertama key baru membuat 1 booking; (2) retry key & payload sama me-replay respons tanpa duplikasi; (3) key sama payload berbeda -> `409 Conflict`; (4) request tanpa header -> `400 Bad Request` setelah fitur aktif; (5) dua request concurrent key & payload sama hanya membuat 1 booking; (6) kegagalan transaksi tidak meninggalkan record idempotency tidak konsisten; (7) key kedaluwarsa (`expires_at < NOW()`) dibersihkan/diganti aman dan dapat dipakai ulang; (8) `bookings` dan initial `booking_logs` tetap atomik.

## 6. Rancangan notifikasi asynchronous: Transactional Outbox + Redis/Asynq *(Future Scope — Di Luar Target Saat Ini)*

Notifikasi asynchronous adalah pengembangan tambahan di luar prioritas finalisasi saat ini. Komponen yang direncanakan: Transactional Outbox (`outbox_events`), Outbox Relay, Redis, Asynq, Notification Worker, dan Consumer Idempotency.

**Jangan** memasang dependency Redis/Asynq, membuat worker, atau menambahkan tabel outbox selama tim masih menyelesaikan modul Booking dan prioritas finalisasi `Idempotency-Key`.

## 7. Batas ruang lingkup dan keputusan yang ditetapkan

Keputusan yang sudah ditetapkan:

- **Driver PostgreSQL:** `database/sql` dengan driver `github.com/jackc/pgx/v5/stdlib`.
- **Desain relasi approver-ruangan:** tabel `approver_rooms` dengan kolom `approver_id`, `room_id`, dan `UNIQUE (approver_id, room_id)` pada `migrations/004_create_approver_rooms_table.sql`.
- **Matriks transisi status booking & hak akses role (`student`, `approver`, `admin`):** ditetapkan pada Bagian 1 dan Bagian 4.
- **Kontrak rancangan target `Idempotency-Key`:** 9 kolom pada `idempotency_keys`, `UNIQUE (user_id, endpoint, idempotency_key)`, header wajib setelah aktif (`400`), `409` mismatch, SHA-256 ternormalisasi, TTL 24 jam, pembersihan saat cek request baru, tanpa Redis (Bagian 5.3).
- **Batasan Scope:** Proyek ini khusus layanan backend REST API CampusSpace.

Hal yang menjadi **opsi atau pengembangan tambahan**:

- Pemisahan `helper/response.go` dan `route/route.go` bersifat opsi perapihan struktur bila sesuai Modul 4 dan disetujui tim.
- Registrasi/login (JWT/session), middleware authorization, API manajemen user/approver, pagination/filtering lanjutan, dan notifikasi asynchronous (Outbox/Redis/Asynq) merupakan pengembangan tambahan di luar prioritas finalisasi.
- Sebelum implementasi fase `Idempotency-Key` dimulai (setelah Booking masuk `main`), tim tetap perlu menyepakati signature interface Go tertulis antara `BookingRepository` dan `BookingService` (lihat `docs/WORKFLOW_AND_TASKS.md`).
