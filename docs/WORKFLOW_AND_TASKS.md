# WORKFLOW_AND_TASKS.md — Kontrak Kerja, Ownership, dan Panduan Tim CampusSpace Backend

Dokumen ini adalah **single source of truth** bagi **Arvi, Marsha, dan Robithoh** untuk menyelesaikan **CampusSpace Backend** berdasarkan kondisi aktual repository (`main` pada `c2b63d8`), hasil audit kode dan `stash@{0}`, kontrak Modul 4, serta Git workflow tim.

> **Tujuan Praktis Dokumen Ini:**
> **Marsha dan Robithoh dapat langsung memulai pekerjaan pada scope masing-masing (`dev/marsha` dan `dev/robithoh`) SEKARANG tanpa menunggu Arvi, tanpa menunggu `stash@{0}` dipulihkan, dan tanpa menunggu PR anggota lain selesai terlebih dahulu.**

---

## 1. Informasi Repository, Arsitektur, dan Aturan `main`

- **Repository:** https://github.com/Arvvvii/CampusSpace-Backend
- **Visibility:** Public.
- **Scope Proyek:** Backend REST API (Go + Fiber v2 + PostgreSQL + `database/sql` + `pgx/v5/stdlib`).
- **Arsitektur:** Clean Architecture Modul 4 dengan package: `app/model`, `app/repository`, `app/service`, `config`, `database`, `helper`, `middleware`, `route`, `migrations`.
- **Larangan Layer:** Jangan membuat folder atau layer `controller`, `handler`, `usecase`, atau `delivery`.
- **Branch Utama:** `main`.
- **Branch Aktif Anggota:**
  - `dev/arvi` (Arvi)
  - `dev/marsha` (Marsha)
  - `dev/robithoh` (Robithoh)
- **Aturan Merge:** Arvi adalah Git Master dan **satu-satunya anggota yang melakukan merge PR ke `main`**. Tidak ada anggota yang push langsung ke `main`.

---

## 2. Status Implementasi Jujur Saat Ini (Basis `main` = `c5f6e18`, `dev/arvi`)

| Komponen | Status Jujur | Keterangan Aktual |
|---|---|---|
| Fondasi, `config/`, `database/`, `main.go` Health Check `GET /` | **Sudah terintegrasi di `main`** | Terkompilasi dan aktif melayani `GET /`. |
| Modul Rooms (`migrations/001`, `room.go`, `room_repository.go`, `room_service.go`, `route/room.go`) | **Sudah terintegrasi di `main`** | Terhubung di `main.go`, `go build ./...`, `go vet ./...`, dan unit test service lulus. |
| Model, Service, Route, & Unit Test Booking (Robithoh — PR #23 `c5f6e18`) | **Sudah terintegrasi di `main`** | `User.IsActive`, `Booking.UpdatedAt`, `ApproverRoom`, RBAC + zero-time + availability guards di `booking_service.go`, strict filter & error mapping di `route/booking.go`, serta unit test `booking_service_test.go` sudah masuk `main`. |
| Wiring Booking di `main.go` & Postman Collection (Arvi — `dev/arvi`) | **Selesai di `dev/arvi` (belum merge ke `main`)** | `main.go` sudah me-wire `UserRepository`, `BookingRepository`, `BookingService`, dan `RegisterBookingRoutes`, serta `docs/CampusSpace_Postman_Collection.json` sudah tersedia. **Blocker runtime:** mutasi Booking (`POST /bookings/`, `PATCH /bookings/:id/status`) masih menunggu PR Marsha agar `users.is_active`, `bookings.updated_at`, dan `IsApproverAssigned` (`approver_rooms`) berfungsi penuh. |
| Migration `002`–`004` & Repository Booking/User (Marsha — `dev/marsha`) | **Menunggu PR Marsha (`BLOCKER` E2E)** | `UserRepository` belum membaca `is_active` (sehingga `user.IsActive` masih default `false` saat runtime), `BookingRepository` belum punya `IsApproverAssigned` & `updated_at`, `migrations/004` belum dibuat, dan `room_repository_test.go` belum punya fallback `campus_space_test`. |
| Referensi hasil audit di `stash@{0}` (`fbfaeae`) | **Aset referensi untuk pemulihan selektif** | **Jangan** `pop`/`apply` mentah; tetap simpan sebagai cadangan aman dan jangan memulihkan `go.mod` (`golang-jwt/jwt/v5` & `x/crypto`). |
| `Idempotency-Key` (`idempotency_keys`, `migrations/005`) | **Rancangan target (belum masuk implementasi aktif)** | Dikerjakan pada fase berikutnya **setelah** PR Marsha masuk `main`, integrasi Booking teruji end-to-end, dan kontrak Idempotency disepakati. |
| Autentikasi/JWT, `middleware/`, API manajemen user/approver, Transactional Outbox, Outbox Relay, Redis, Asynq, Notification Worker | **Future scope (di luar target saat ini)** | Jangan dikerjakan dan jangan menambahkan dependency terkait selama scope saat ini belum selesai. |

---

## 3. Pembagian Ownership Final

Pembagian berikut berlaku tegas untuk mencegah tumpang tindih dan konflik merge. Perubahan lintas ownership wajib dikoordinasikan terlebih dahulu.

### A. Arvi (`434241003`) — Git Master, Integration, Documentation, Wiring, QA

- **Ownership file & area:**
  - Repository setup, Git workflow, branch protection, collaborator.
  - `README.md`, `AGENTS.md`, `docs/*` (dokumentasi kontrak & workflow).
  - `.gitignore`, `.env.example`, `go.mod` / `go.sum` (persetujuan dependency).
  - `config/*`, `database/postgres.go`, `main.go` (integrasi dependency & wiring route).
  - `helper/response.go` dan `route/route.go` *(hanya opsi perapihan struktur bila diperlukan dan disepakati tim sesuai Modul 4)*.
  - `docs/CampusSpace_Postman_Collection.json`, integration review, build/test verification, PR review, dan merge ke `main`.
- **Batas tanggung jawab:** Arvi **tidak** mengambil alih implementasi `app/repository/*` atau `migrations/*` milik Marsha maupun `app/model/*`, `app/service/*`, atau `route/room.go` / `route/booking.go` milik Robithoh tanpa koordinasi.

### B. Marsha (`434241005`) — Database & Repository

- **Ownership file & area:** `migrations/*`, database schema, `app/repository/*` (interface, query PostgreSQL, row-level locking, transaksi, atomic operations, database error mapping), serta repository integration tests.
- **Scope aktif (Booking/User):**
  1. **Migrations (`002`–`004`):**
     - `002_create_users_table.sql`: tambahkan `is_active BOOLEAN NOT NULL DEFAULT TRUE` dan index pendukung (`ALTER TABLE users ADD COLUMN IF NOT EXISTS is_active ...` agar aman untuk DB lama).
     - `003_create_bookings_and_logs_table.sql`: tambahkan `updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP` (`ALTER TABLE bookings ADD COLUMN IF NOT EXISTS ...`) dan index komposit `(room_id, status, start_time, end_time)`.
     - `004_create_approver_rooms_table.sql`: buat tabel `approver_rooms` (`id`, `approver_id` FK `users`, `room_id` FK `rooms`, `created_at`, `UNIQUE (approver_id, room_id)` + index).
     - **Aturan keamanan DB:** Jangan menghapus data development, jangan membuat destructive migration tanpa persetujuan, dan **jangan menambahkan migration `Idempotency-Key` (`005`) sekarang**.
  2. **`UserRepository` (`app/repository/user_repository.go`):** Pastikan mendukung `Create`, `GetByID`, `GetByEmail`, pembacaan/penyimpanan `is_active` & `role`, serta mapping error (`ErrUserNotFound`, `ErrDuplicateEmail`).
  3. **`BookingRepository` (`app/repository/booking_repository.go`):** Implementasikan & verifikasi `CreateWithLock`, `GetByID`, `GetAll`, `GetByUserID`, `GetByRoomID`, `CheckAvailability`, `UpdateStatus` (update `updated_at` + audit log atomik), `GetLogsByBookingID` (cek eksistensi booking -> `ErrBookingNotFound`), `IsApproverAssigned` (`approver_rooms`), row-level locking (`FOR SHARE` / `FOR UPDATE`), rollback atomik, dan database error mapping (`23503`/`23514`, sentinel errors).
  4. **Integration tests PostgreSQL:**
     - Wajib memakai database uji terpisah. Jika `TEST_DB_NAME` kosong, fallback aman ke **`campus_space_test`** (atau berhenti dengan error aman) — **jangan pernah default ke database development `campus_space`!** *(Perbaiki `setupTestDB` pada integration test `room_repository_test.go` agar tidak menyentuh DB development).*
     - Uji concurrency, overlapping booking, rollback atomik, inactive user, guard repository, `approver_rooms`, dan `booking_logs`.

### C. Robithoh (`434241014`) — Model, Service, Route, Business Rules

- **Ownership file & area:** `app/model/*`, `app/service/*`, `route/room.go`, `route/booking.go`, serta unit tests business rules/service.
- **Scope aktif (Booking/User):**
  1. **Models (`app/model/`):** Pastikan `Room`, `User` (`IsActive bool`), `Booking` (`UpdatedAt time.Time`), `BookingLog`, dan `ApproverRoom` sesuai kontrak schema (`int64` PK, tag `json` & `db` dalam `snake_case`, `PasswordHash` tetap `json:"-"`).
  2. **`BookingService` (`app/service/booking_service.go`):** Terima `(bookingRepo, userRepo, roomRepo)` dan implementasikan validasi input, validasi zero timestamp (`StartTime.IsZero() || EndTime.IsZero()`), `StartTime < EndTime`, user existence & `is_active`, role `student` untuk create, room existence & `is_active`, availability & overlap, status transitions, student ownership cancellation, approver role + aktif + `IsApproverAssigned`, larangan `admin` memutasi status booking, serta error propagation.
  3. **Routes (`route/room.go`, `route/booking.go`):** Parsing request, validasi format HTTP (termasuk menolak parameter filter invalid/konflik pada `GET /bookings/` dengan `400`), memanggil service, memetakan error ke `400`/`403`/`404`/`409`/`422`/`500` dengan response envelope standar, tanpa menempatkan business rules atau SQL di route. *(Catatan audit: siapkan juga pembacaan `c.Locals("user_id")` dengan fallback body sementara yang diberi catatan tidak aman untuk produksi).*
  4. **Unit tests (`app/service/*_test.go`):** Murni Go tanpa koneksi PostgreSQL (pakai mock repository); uji validasi room & booking, zero timestamp, invalid time range, inactive user, role `student`/`approver`/`admin`, ownership, `approver_rooms`, status transitions, room inactive, dan booking conflict.

---

## 4. Kontrak Integrasi Lintas Layer (Bekerja Paralel Tanpa Menunggu PR)

Marsha dan Robithoh **dapat bekerja paralel sekarang** dengan berpegang pada kontrak di bawah. Jika ada perubahan signature/struct yang perlu disesuaikan, koordinasikan langsung berdua + Arvi dan perbarui dokumen kontrak — **tidak perlu menunggu PR anggota lain di-merge lebih dulu untuk mulai coding**.

### A. Kontrak Entity (`app/model/`, ID `int64`, `snake_case`)
- `User`: `ID`, `Name`, `Email`, `PasswordHash` (`json:"-"`), `Role` (`student|approver|admin`), `IsActive` (`bool`), `CreatedAt`.
- `Room`: `ID`, `Code`, `Name`, `Building`, `Capacity` (`int`), `IsActive` (`bool`), `CreatedAt`.
- `Booking`: `ID`, `UserID`, `RoomID`, `Purpose`, `StartTime`, `EndTime`, `Status` (`pending|approved|rejected|cancelled`), `CreatedAt`, `UpdatedAt`.
- `BookingLog`: `ID`, `BookingID`, `ActorID`, `FromStatus` (`*string`), `ToStatus` (`string`), `Note` (`*string`), `CreatedAt`.
- `ApproverRoom`: `ID`, `ApproverID`, `RoomID`, `CreatedAt`.

### B. Kontrak Repository (`app/repository/`)
- Seluruh method menerima `ctx context.Context`, tidak mengimpor Fiber, tidak mengirim HTTP response, dan memakai parameterized SQL.
- **Signature `UserRepository`:** `Create(ctx, *model.User) error`, `GetByID(ctx, int64) (*model.User, error)`, `GetByEmail(ctx, string) (*model.User, error)`.
- **Signature `BookingRepository`:**
  - `CreateWithLock(ctx context.Context, booking *model.Booking, initialLog *model.BookingLog) error`
  - `GetByID(ctx context.Context, id int64) (*model.Booking, error)`
  - `GetAll(ctx context.Context) ([]model.Booking, error)`
  - `GetByUserID(ctx context.Context, userID int64) ([]model.Booking, error)`
  - `GetByRoomID(ctx context.Context, roomID int64) ([]model.Booking, error)`
  - `CheckAvailability(ctx context.Context, roomID int64, startTime, endTime time.Time, excludeBookingID ...int64) (bool, error)`
  - `UpdateStatus(ctx context.Context, bookingID int64, toStatus string, log *model.BookingLog) error`
  - `GetLogsByBookingID(ctx context.Context, bookingID int64) ([]model.BookingLog, error)`
  - `IsApproverAssigned(ctx context.Context, approverID, roomID int64) (bool, error)`
- **Sentinel Errors Repository:** `ErrRoomNotFound`, `ErrDuplicateRoomCode`, `ErrUserNotFound`, `ErrDuplicateEmail`, `ErrBookingNotFound`, `ErrBookingConflict`, `ErrRoomNotActive`, `ErrUserNotActive`, `ErrInvalidUserRole`, `ErrInvalidStatusTransition`, `ErrInvalidInitialStatus`, `ErrBookingLogRequired`, `ErrInvalidBookingData`.

### C. Kontrak Service (`app/service/`)
- Service tidak menerima `*fiber.Ctx`.
- Constructor Booking: `NewBookingService(bookingRepo repository.BookingRepository, userRepo repository.UserRepository, roomRepo repository.RoomRepository) BookingService`.
- **Aturan Transisi & RBAC:**
  - Transisi sah: `pending → approved`, `pending → rejected`, `pending → cancelled`, `approved → cancelled`.
  - Status terminal: `rejected` dan `cancelled` (tidak boleh diubah kembali → `409 Conflict`).
  - `Student` aktif: boleh `CreateBooking` dan `cancelled` hanya untuk booking miliknya sendiri (`booking.UserID == actor.ID`).
  - `Approver` aktif: hanya boleh `approved` atau `rejected` atas booking `pending` pada ruangan yang terdaftar di `approver_rooms`.
  - `Admin`: tidak boleh melakukan `CreateBooking` maupun `UpdateBookingStatus` (`403 Forbidden`).

### D. Kontrak Route & Response Envelope (`route/`)
- Semua endpoint memakai response envelope (`success`, `message`, `data`, `errors`) dan tidak membocorkan SQL, stack trace, atau credential.
- **Pemetaan HTTP Status:**
  - `400 Bad Request`: JSON tidak valid, path `:id` bukan angka bulat positif, query `availability` invalid, atau filter `GET /bookings/` invalid / mengirim `user_id` & `room_id` bersamaan.
  - `403 Forbidden`: user/aktor nonaktif, role tidak berwenang (`admin` / non-student create / non-approver approve), bukan pemilik booking, atau approver tidak ditugaskan di `approver_rooms`.
  - `404 Not Found`: user, room, atau booking tidak ditemukan (termasuk pada `GET /bookings/availability` dan `GET /bookings/:id/logs`).
  - `409 Conflict`: `room.code` duplikat, ruangan nonaktif, jadwal bertabrakan, atau transisi status ilegal/terminal.
  - `422 Unprocessable Entity`: validasi business payload gagal (ID `<= 0`, field kosong, zero timestamp, `start_time >= end_time`, `status` tidak dikenal).
  - `500 Internal Server Error`: error internal tak terduga.

### E. Kontrak Dependency & Struktur Test
- **Persetujuan Dependency:** Dilarang menambah dependency ke `go.mod` tanpa persetujuan Arvi. **Jangan** memulihkan `github.com/golang-jwt/jwt/v5` atau `golang.org/x/crypto` dari `stash@{0}` karena autentikasi/JWT masih *future scope*.
- **Struktur Test Saat Ini:** Unit test berada di `app/service/*_test.go` (tanpa DB) dan integration test berada di `app/repository/*_test.go` (`//go:build integration`). **Jangan** memindahkan file test ke folder lain (misal `tests/`) secara massal tanpa kesepakatan tim agar tidak menimbulkan konflik PR. Penambahan E2E test dikoordinasikan setelah wiring di `main.go` siap.

---

## 5. Git Workflow & Aturan Keamanan `stash@{0}`

### A. Alur Kerja Branch Anggota (`dev/arvi`, `dev/marsha`, `dev/robithoh`)

1. Sebelum mulai bekerja, pastikan berada di branch sendiri dan periksa status working tree:
   ```bash
   git branch
   git status
   git pull origin main
   ```
   *(Pastikan branch `dev/masing-masing` sudah sinkron dengan `main` terbaru; bila perlu koordinasi saat sinkronisasi, lakukan pada branch sendiri).*
2. Lakukan **micro commits** yang fokus pada ownership masing-masing, jalankan `gofmt` dan test yang relevan sebelum commit, lalu push ke branch sendiri:
   ```bash
   git add <file-sesuai-ownership>
   git commit -m "feat(scope): deskripsi singkat"
   git push -u origin dev/nama-anggota
   ```
3. Ajukan **Pull Request** dengan `base: main` dan `compare: dev/nama-anggota`. Sertakan daftar file yang berubah, cara & hasil pengujian aktual, serta catatan kontrak/dependency bila ada.
4. **Jangan mengasumsikan** branch anggota lain otomatis berisi perubahan yang belum di-merge ke `main`. Konflik ownership diselesaikan lewat koordinasi, bukan menimpa kode anggota lain.
5. Hanya **Arvi (Git Master)** yang melakukan merge ke `main` setelah review & syarat branch protection terpenuhi.

### B. Aturan Keamanan `stash@{0}` (`fbfaeae`)

`stash@{0}` di mesin Arvi menyimpan backup pekerjaan perbaikan lokal sebelumnya. **Aturan ketat:**
- **DILARANG** menjalankan `git stash pop`, `git stash apply`, `git stash drop`, `git stash clear`, atau menyalin seluruh isi stash secara mentah ke working tree (karena mencampur ownership semua anggota dan membawa dependency `jwt/v5` & `x/crypto` yang dilarang).
- `stash@{0}` hanya digunakan sebagai **sumber referensi / pemulihan selektif oleh Arvi** setelah review PR Marsha dan Robithoh, sesuai batas ownership masing-masing.

---

## 6. Urutan Kerja Konkret (START NOW)

### Marsha — **START NOW** (`dev/marsha`)
- [ ] **1.** Audit `migrations/002_create_users_table.sql`, `003_create_bookings_and_logs_table.sql`, dan schema DB lokal/test aktual.
- [ ] **2.** Lengkapi `002` (`is_active` + `idx_users_is_active` dengan `ADD COLUMN IF NOT EXISTS`), `003` (`updated_at` + index komposit dengan `ADD COLUMN IF NOT EXISTS`), dan buat `004_create_approver_rooms_table.sql` (tanpa menghapus data dev & tanpa `005`).
- [ ] **3.** Perbarui/selesaikan `UserRepository` (`is_active` CRUD & scan).
- [ ] **4.** Perbarui/selesaikan `BookingRepository` (`CreateWithLock` dengan `FOR SHARE` user aktif + `student`, locking room `FOR UPDATE`, `updated_at`, audit log wajib, `GetLogsByBookingID` cek eksistensi `ErrBookingNotFound`, `IsApproverAssigned`).
- [ ] **5.** Pastikan database error mapping (`23503`, `23514`, `sql.ErrNoRows`, domain errors) lengkap agar tidak bocor menjadi `500`.
- [ ] **6.** Perbaiki pengaman DB test pada `app/repository/room_repository_test.go` (default ke `campus_space_test` bila `TEST_DB_NAME` kosong — tidak boleh menyentuh `campus_space`).
- [ ] **7.** Lengkapi repository integration tests (`InactiveUser`, `OverlapRulesByStatus`, `CreateWithLock_Guards`, `IsApproverAssigned`, `AtomicRollback`, concurrency) dan jalankan pada `campus_space_test`.
- [ ] **8.** Commit bertahap (*micro commits*), push `dev/marsha`, dan ajukan PR ke `main` untuk review Arvi.

### Robithoh — **SELESAI & MERGED KE `main`** (PR #23 `c5f6e18`)
- [x] **1.** Audit dan selaraskan model `User` (`IsActive`), `Booking` (`UpdatedAt`), `BookingLog`, dan `ApproverRoom` di `app/model/` sesuai kontrak Bagian 4.A.
- [x] **2.** Perbarui `NewBookingService(bookingRepo, userRepo, roomRepo)` dan business logic `app/service/booking_service.go`.
- [x] **3.** Tambahkan validasi zero timestamp (`ErrTimestampRequired`) bersama `StartTime < EndTime`.
- [x] **4.** Implementasikan RBAC penuh: hanya `student` aktif create & cancel milik sendiri; `approver` aktif terdaftar di `approver_rooms` approve/reject `pending`; `admin` ditolak; status terminal `rejected`/`cancelled` ditolak.
- [x] **5.** Implementasikan pengecekan keberadaan & keaktifan room pada `CheckRoomAvailability`.
- [x] **6.** Perbarui `route/booking.go`: strict validation filter `GET /bookings/` (`400`), error mapping lengkap (`400`/`403`/`404`/`409`/`422`/`500`), dan `resolveActorID` (`c.Locals("user_id")` dengan fallback body sementara).
- [x] **7.** Lengkapi unit tests murni Go di `app/service/` (tanpa DB) untuk semua skenario validasi, zero-time, RBAC, ownership, `approver_rooms`, conflict, dan status transitions, lalu jalankan `go test -count=1 ./...`.
- [x] **8.** Commit bertahap (*micro commits*), push `dev/robithoh`, dan merge PR #23 ke `main`.

### Arvi — **PROGRESS DI `dev/arvi`**
- [x] **1.** Pastikan seluruh dokumentasi Markdown di `main` konsisten sebagai pedoman final (PR #22 `edfc3ca`).
- [x] **2.** Pastikan Marsha dan Robithoh dapat bekerja paralel di branch masing-masing sesuai kontrak Bagian 4.
- [ ] **3.** Review PR Marsha (`dev/marsha`) *(PR #23 Robithoh sudah di-merge; **menunggu PR Marsha**)*.
- [x] **4.** Lakukan wiring Booking di `main.go` (`UserRepository`, `BookingRepository`, `BookingService`, `RegisterBookingRoutes`) pada `dev/arvi`. *(Catatan runtime: eksekusi mutasi Booking penuh menunggu merge PR Marsha).*
- [ ] **5.** Jalankan verifikasi gabungan penuh setelah PR Marsha masuk (`gofmt`, `go vet ./...`, `go build ./...`, `go test -count=1 ./...`, integration test pada `campus_space_test`, dan E2E API test).
- [x] **6.** Siapkan `docs/CampusSpace_Postman_Collection.json` di `dev/arvi` sesuai kontrak API aktual *(akan diverifikasi ulang end-to-end setelah PR Marsha masuk)*.
- [ ] **7.** Merge PR `dev/marsha` & PR integrasi `dev/arvi` ke `main`, lalu mutakhirkan status dokumentasi (`README.md`, `SRS.md`, `API_SPEC.md`, `ARCHITECTURE.md`) sesuai bukti uji aktual.

---

## 7. Fase Berikutnya & Future Scope *(Belum Dikerjakan Sekarang)*

1. **Fase Berikutnya Setelah Booking Selesai — `Idempotency-Key`:**
   - Baru dimulai **setelah** modul Booking & `004` ter-merge ke `main`, lulus seluruh test, dan tim menyepakati kontrak Go tertulis untuk `Idempotency-Key`.
   - Cakupan: `migrations/005` (`idempotency_keys` 9 kolom, `UNIQUE (user_id, endpoint, idempotency_key)`), wajib header setelah aktif (`400`), SHA-256 payload ternormalisasi, replay (`201`), payload mismatch (`409`), TTL 24 jam + pembersihan saat cek request baru tanpa Redis/worker/scheduler, transaksi atomik, dan 8 skenario uji (lihat `docs/ARCHITECTURE.md` Bagian 5.3).
2. **Future Scope (Di Luar Target Finalisasi Saat Ini):**
   - Registrasi & login (JWT/session) dan middleware autentikasi/otorisasi di `middleware/`.
   - Endpoint CRUD manajemen user & penugasan `approver_rooms`.
   - Transactional Outbox (`outbox_events`), Outbox Relay, Redis, Asynq, dan Notification Worker.

---

## 8. Checklist Review Git Master (Sebelum Merge ke `main`)

- [ ] Perubahan sesuai pembagian package Modul 4 dan ownership anggota (`dev/marsha`, `dev/robithoh`, `dev/arvi`).
- [ ] Tidak ada folder/layer `controller`, `handler`, `usecase`, atau `delivery`.
- [ ] Tidak ada dependency baru (`jwt/v5`, `x/crypto`, Redis, Asynq) di `go.mod` tanpa persetujuan Arvi.
- [ ] Tidak ada `.env` asli, `password_hash` terekspos JSON, atau credential di kode/commit.
- [ ] Integration test aman memakai `campus_space_test` (tidak pernah default ke `campus_space`).
- [ ] `gofmt` bersih, `go vet ./...`, `go build ./...`, unit test (`go test -count=1 ./...`), dan integration test (`TEST_DB_NAME=campus_space_test go test -tags=integration -v ./app/repository`) lulus sesuai ruang lingkup PR.
- [ ] Dokumentasi diperbarui jujur sesuai status aktual yang teruji.
