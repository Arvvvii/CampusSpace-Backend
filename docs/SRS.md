# SRS.md — Software Requirements Specification (CampusSpace Backend)

## 1. Pendahuluan

### 1.1 Tujuan Dokumen
Dokumen *Software Requirements Specification* (SRS) ini mendefinisikan kebutuhan fungsional, nonfungsional, antarmuka API, basis data, aturan validasi, penanganan kesalahan, serta kriteria penerimaan yang dapat diuji untuk proyek **CampusSpace Backend**.

### 1.2 Ruang Lingkup Sistem
CampusSpace adalah layanan backend REST API menggunakan **Go**, **Fiber v2**, dan **PostgreSQL** untuk mengelola inventaris ruangan kampus serta proses reservasi ruangan. Dokumen ini membedakan dengan tegas kebutuhan yang **sudah diimplementasikan** dan kebutuhan yang masih menjadi **rancangan target** (seperti `Idempotency-Key`, autentikasi HTTP, dan notifikasi asynchronous).

### 1.3 Definisi dan Istilah
- **Double Booking:** Kondisi terjadinya dua reservasi aktif (`pending` atau `approved`) pada ruangan yang sama dengan rentang waktu bertabrakan.
- **Soft Delete:** Penonaktifan record ruangan (`is_active = FALSE`) tanpa menghapus baris data secara fisik dari database.
- **Audit Trail (`booking_logs`):** Catatan kronologis setiap status awal dan perubahan status reservasi.
- **Row-Level Locking (`FOR UPDATE`):** Mekanisme PostgreSQL mengunci baris data tertentu selama transaksi berlangsung agar transaksi lain menunggu hingga `COMMIT` atau `ROLLBACK`.
- **Idempotency (`Idempotency-Key`):** Mekanisme agar pengiriman request `POST /bookings/` yang sama berulang kali oleh klien hanya memproses reservasi satu kali.

---

## 2. Deskripsi Pengguna

| Pengguna | Role di Database | Deskripsi dan Karakteristik |
|---|---|---|
| **Student** | `student` | Mahasiswa peminjam ruangan yang berstatus aktif (`is_active = TRUE`). |
| **Approver** | `approver` | Pengelola ruangan aktif yang diberi tanggung jawab atas ruangan tertentu di tabel `approver_rooms`. |
| **Admin** | `admin` | Administrator pengelola data ruangan, pemantau seluruh booking, dan pengelola user pada rancangan target. |

---

## 3. Kebutuhan Antarmuka API

- **Protokol:** HTTP/1.1 (`http://localhost:3000` pada pengembangan lokal).
- **Format Data:** `application/json` (UTF-8, penamaan field `snake_case`, waktu format RFC3339).
- **Standar Response Envelope:**
  ```json
  {
    "success": true,
    "message": "Pesan deskriptif",
    "data": {},
    "errors": null
  }
  ```
- **Header Khusus Rancangan Target:** `Idempotency-Key` (string unik baru per pengajuan, misal UUID v4) pada `POST /bookings/` *(belum diimplementasikan; setelah fitur diterapkan header ini **WAJIB** dikirim dan ketiadaan header ditolak dengan `400 Bad Request`)*.

---

## 4. Kebutuhan Fungsional (`FR`)

| Kode | Nama Kebutuhan | Spesifikasi yang Dapat Diuji | Status |
|---|---|---|---|
| **FR-01** | Health Check API | `GET /` mengembalikan HTTP `200` dengan JSON envelope berisi `service` dan `version`. | Sudah terintegrasi di `main` |
| **FR-02** | Tambah Ruangan | `POST /rooms/` menyimpan ruangan baru dengan `code` unik, `capacity > 0`, `is_active = true`, mengembalikan `201`. | Sudah terintegrasi di `main` |
| **FR-03** | Daftar & Detail Ruangan | `GET /rooms/` mengembalikan array ruangan (`200`); `GET /rooms/:id` mengembalikan objek ruangan (`200`) atau `404` bila tidak ditemukan. | Sudah terintegrasi di `main` |
| **FR-04** | Perbarui & Nonaktifkan Ruangan | `PUT /rooms/:id` memperbarui seluruh field (`200`); `DELETE /rooms/:id` mengubah `is_active = false` (`200`, row tetap ada di DB). | Sudah terintegrasi di `main` |
| **FR-05** | Cek Ketersediaan Ruangan | `GET /bookings/availability?room_id&start_time&end_time` mengembalikan `available: false` jika ada booking `pending`/`approved` overlap, `404` bila room hilang, `409` bila room nonaktif. | Terintegrasi di `main` (PR #23, #24, #26) — *perlu verifikasi E2E/live* |
| **FR-06** | Pengajuan Booking | `POST /bookings/` oleh `student` aktif ke `room` aktif menghasilkan booking baru berstatus `pending`, `updated_at` terisi, dan 1 row *initial log* di `booking_logs` dalam 1 transaksi (`201`). | Terintegrasi di `main` (PR #23, #24, #26) — *perlu verifikasi E2E/live* |
| **FR-07** | Pencegahan Bentrok Jadwal | `POST /bookings/` menolak pengajuan yang overlap dengan booking `pending`/`approved` (`409`), dan mengizinkan slot yang bersentuhan di batas waktu atau overlap dengan `rejected`/`cancelled`. | Terintegrasi di `main` (PR #23, #24, #26) — *perlu verifikasi integration DB* |
| **FR-08** | Persetujuan & Penolakan Booking | `PATCH /bookings/:id/status` oleh `approver` aktif yang terdaftar di `approver_rooms` dapat mengubah `pending → approved` atau `pending → rejected` (`200`). | Terintegrasi di `main` (PR #23, #24, #26) — *perlu verifikasi E2E/live* |
| **FR-09** | Pembatalan Booking | `PATCH /bookings/:id/status` oleh `student` aktif pemilik booking dapat mengubah `pending → cancelled` atau `approved → cancelled` (`200`). | Terintegrasi di `main` (PR #23, #24, #26) — *perlu verifikasi E2E/live* |
| **FR-10** | Proteksi Status Terminal | Perubahan dari status `rejected` atau `cancelled` ke status apa pun ditolak dengan `409 Conflict`. | Terintegrasi di `main` (PR #23, #24, #26) — *perlu verifikasi E2E/live* |
| **FR-11** | Daftar, Filter, Detail, & Audit Log | `GET /bookings/` mendukung filter `?user_id=` atau `?room_id=` (invalid filter → `400`); `GET /bookings/:id` dan `GET /bookings/:id/logs` mengembalikan detail/log (`200`) atau `404` bila ID tidak ada. | Terintegrasi di `main` (PR #23, #24, #26) — *perlu verifikasi E2E/live* |
| **FR-12** | Idempotency pada `POST /bookings/` | Setelah fitur diterapkan, header `Idempotency-Key` wajib dikirim (`400 Bad Request` bila kosong). Request berulang dengan key dan payload ternormalisasi sama (dalam TTL 24 jam) mengembalikan status & `response_body` tersimpan tanpa booking baru; key sama dengan payload berbeda mengembalikan `409 Conflict`. *(Dikerjakan setelah verifikasi Booking selesai)*. | **Rancangan target** *(belum diimplementasikan)* |
| **FR-13** | Autentikasi & Manajemen User/Approver | Endpoint registrasi/login (JWT), middleware validasi token ke request context, serta CRUD user & `approver_rooms`. | **Future scope** *(di luar prioritas finalisasi)* |

---

## 5. Kebutuhan Nonfungsional (`NFR`)

| Kode | Kategori | Spesifikasi Terukur | Status |
|---|---|---|---|
| **NFR-01** | Konkurensi | Dua request `POST /bookings/` bersamaan pada `room_id` dan slot sama hanya meloloskan tepat 1 booking (`201`) dan menolak yang lain (`409`) menggunakan `SELECT ... FOR UPDATE`. | Terintegrasi di `main` (PR #26) — *perlu verifikasi run DB `campus_space_test`* |
| **NFR-02** | Atomisitas Transaksi | Jika penulisan `booking_logs` gagal saat `CreateWithLock` atau `UpdateStatus`, seluruh perubahan pada tabel `bookings` di-*rollback* (`0` perubahan parsial). | Terintegrasi di `main` (PR #26) — *perlu verifikasi run DB `campus_space_test`* |
| **NFR-03** | Keamanan Query & Rahasia | 100% query SQL menggunakan *parameterized query* (`$1`, `$2`, ...); field `password_hash` memiliki tag `json:"-"` dan tidak muncul di response JSON; kredensial dimuat dari environment variable. | Sudah berjalan pada kode aktual |
| **NFR-04** | Keamanan Response Error | Error internal PostgreSQL/stack trace tidak pernah dikirim pada field `message` atau `errors` HTTP response (hanya mengembalikan pesan generik aman dengan status `500`). | Sudah berjalan pada kode aktual (PR #23 & #26) |
| **NFR-05** | Connection Pool & Index | Koneksi PostgreSQL membatasi `MaxOpenConns = 25`, `MaxIdleConns = 5`, `ConnMaxLifetime = 30m`, `ConnMaxIdleTime = 5m`, serta memiliki indeks pada `(room_id, status, start_time, end_time)`. | Pool & SQL index tersedia di `main` (PR #26) |
| **NFR-06** | Keterbacaan & Arsitektur | Kode mematuhi Clean Architecture Modul 4 (`model`, `repository`, `service`, `route` + target satu pintu `route/route.go` & `middleware/` dasar) tanpa folder `controller`/`handler`/`usecase`/`delivery` dan lulus `gofmt`. | Sesuai struktur package (`route/route.go` & `middleware/` masih target) |
| **NFR-07** | Keandalan Idempotency | Tabel `idempotency_keys` memakai `UNIQUE (user_id, endpoint, idempotency_key)`, SHA-256 `request_hash` payload ternormalisasi, TTL **24 jam**, pembersihan/penggantian aman saat request baru memeriksa key, transaksi PostgreSQL atomik tanpa menyimpan response sebelum commit, dan tanpa Redis/worker/scheduler khusus. | **Rancangan target** *(fase setelah verifikasi Booking)* |

---

## 6. Kebutuhan Database

1. **Tabel Aktual di `migrations/001`–`004` (`main` `56a099e`):**
   - `rooms` (`id`, `code` UNIQUE, `name`, `building`, `capacity > 0`, `is_active`, `created_at`) — `001`.
   - `users` (`id`, `name`, `email` UNIQUE, `password_hash`, `role` IN `('student','approver','admin')`, `is_active`, `created_at`) — `002` (PR #26).
   - `bookings` (`id`, `user_id` FK, `room_id` FK, `purpose`, `start_time`, `end_time`, `status` IN `('pending','approved','rejected','cancelled')`, `created_at`, `updated_at`, `CHECK (start_time < end_time)`, index `(room_id, status, start_time, end_time)`) — `003` (PR #26).
   - `booking_logs` (`id`, `booking_id` FK, `actor_id` FK, `from_status`, `to_status`, `note`, `created_at`) — `003`.
   - `approver_rooms` (`id`, `approver_id` FK, `room_id` FK, `created_at`, `UNIQUE (approver_id, room_id)`) — `004` (PR #26).
2. **Tabel Rancangan Target (Belum Dimigrasi):**
   - `idempotency_keys` (target fase berikutnya setelah verifikasi Booking; lihat `docs/ARCHITECTURE.md` Bagian 5.3).
   - `outbox_events` *(future scope di luar prioritas finalisasi)*.

---

## 7. Aturan Validasi, Hak Akses, dan Penanganan Kesalahan

- **Validasi Input:**
  - `Room`: `code`, `name`, `building` tidak kosong/spasi; `capacity > 0`.
  - `Booking`: `user_id > 0`, `room_id > 0`, `purpose` tidak kosong/spasi, `start_time` & `end_time` tidak zero, `start_time < end_time`.
  - Query filter `GET /bookings/`: `?user_id=` dan `?room_id=` harus integer `> 0` dan tidak boleh dikirim bersamaan.
- **Hak Akses (RBAC):**
  - `CreateBooking`: hanya `student` aktif.
  - `UpdateBookingStatus`: `student` aktif hanya `cancelled` milik sendiri; `approver` aktif hanya `approved`/`rejected` ruangan di `approver_rooms`; `admin` ditolak seluruh aksi mutasi status.
- **Pemetaan HTTP Error:**
  - `400`: JSON malformed, path ID tidak valid, query filter invalid/konflik, atau *(setelah fitur idempotency diterapkan)* header `Idempotency-Key` kosong/tidak dikirim pada `POST /bookings/`.
  - `403`: Akun nonaktif (`is_active = false`), role tidak berwenang, bukan pemilik booking, atau approver tidak ditugaskan ke ruangan.
  - `404`: `user`, `room`, atau `booking` tidak ditemukan.
  - `409`: `room.code` duplikat, `room` nonaktif, jadwal bentrok, transisi status ilegal/terminal, atau *idempotency payload mismatch* *(target)*.
  - `422`: Pelanggaran validasi input bisnis (`purpose` kosong, `start_time >= end_time`, `capacity <= 0`, `status` tidak dikenal).
  - `500`: Kegagalan internal/database yang tidak terduga.

---

## 8. Kriteria Penerimaan Fitur (*Acceptance Criteria*)

1. `go test -count=1 ./...` lulus untuk seluruh unit test (`app/service` saat ini, dan `tests/unit/...` setelah migrasi struktur test disepakati).
2. `TEST_DB_NAME=campus_space_test go test -tags=integration ./app/repository -v` (dan `./tests/integration/...` setelah migrasi folder test) lulus 100% terhadap `campus_space_test` (mencakup CRUD, user aktif/nonaktif, concurrency `FOR UPDATE`, rollback atomik `CreateWithLock` & `UpdateStatus`, `updated_at`, dan `approver_rooms`).
3. End-to-end / route test untuk Rooms, Bookings, dan RBAC lulus 100% terhadap `campus_space_test`.
4. `go build ./...` dan `go vet ./...` berhasil tanpa error.
5. Untuk fitur target **Idempotency-Key** *(fase setelah Booking selesai)*, minimal lulus seluruh **8 skenario uji berikut**:
   1) Request pertama dengan key baru berhasil membuat tepat 1 booking (`201 Created`).
   2) Retry dengan key dan payload sama mengembalikan status & response body yang sama tanpa booking duplikat.
   3) Key sama dengan payload berbeda menghasilkan `409 Conflict`.
   4) Request tanpa header `Idempotency-Key` menghasilkan `400 Bad Request` setelah fitur diwajibkan.
   5) Dua request bersamaan (concurrent) dengan key dan payload sama hanya menghasilkan tepat 1 booking.
   6) Kegagalan transaksi tidak meninggalkan record idempotency yang tidak konsisten.
   7) Key yang sudah kedaluwarsa (`expires_at < NOW()`, setelah melewati TTL 24 jam) dibersihkan atau diganti secara aman dan dapat digunakan kembali.
   8) Pembuatan `bookings` dan initial `booking_logs` tetap atomik dalam transaksi yang sama.

---

## 9. Batasan dan Asumsi

1. Proyek dikerjakan oleh 3 mahasiswa semester 5 D4 Teknik Informatika sehingga solusi diprioritaskan tetap sederhana dan mudah dirawat (tidak memakai microservices atau Redis selama PostgreSQL sudah mencukupi).
2. Sebelum modul autentikasi diterapkan, pengujian `POST /bookings/` dan `PATCH /bookings/:id/status` mengasumsikan `user_id`/`actor_id` tersedia dari `c.Locals("user_id")` atau *fallback* sementara dari JSON body (tidak untuk produksi).
3. Eksekusi file SQL di `migrations/` dilakukan secara manual melalui `psql` karena belum memakai migration runner otomatis.

