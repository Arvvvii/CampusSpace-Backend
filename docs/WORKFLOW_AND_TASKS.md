# WORKFLOW_AND_TASKS.md — Kontrak Kerja, Ownership, dan Panduan Tim CampusSpace Backend

Dokumen ini adalah **single source of truth** bagi **Arvi, Marsha, dan Robithoh** untuk menyelesaikan **CampusSpace Backend** berdasarkan kondisi aktual repository (`main` pada `56a099e`), hasil audit kode dan `stash@{0}`, kontrak Modul 4, serta Git workflow tim.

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

## 2. Status Implementasi Jujur Saat Ini (Basis `main` = `f9e33e0`)

| Komponen | Status Jujur | Keterangan Aktual |
|---|---|---|
| Fondasi, `config/`, `database/`, `main.go` Health Check `GET /` | **Sudah terintegrasi di `main`** | Aktif melayani `GET /` melalui `route/route.go`. |
| Modul Rooms (`migrations/001`, `room.go`, `room_repository.go`, `room_service.go`, `route/room.go`) | **Sudah terintegrasi di `main`** | Terhubung melalui `route/route.go`, terverifikasi unit, integration, & live Postman. |
| Model, Service, Route, & Unit Test Booking (Robithoh — PR #23 `c5f6e18`, PR #30 `f9e33e0`) | **Sudah terintegrasi di `main`** | `User.IsActive`, `Booking.UpdatedAt`, `ApproverRoom`, RBAC + zero-time + availability guards di `booking_service.go`, strict filter & error mapping di `route/booking.go`, serta unit test di `tests/unit/service/`. |
| Wiring Booking di `main.go` & Postman Collection (Arvi — PR #24 `bf21cb0`) | **Sudah terintegrasi di `main`** | `main.go` me-wire `UserRepository`, `BookingRepository`, `BookingService`, dan `RegisterRoutes`; `docs/CampusSpace_Postman_Collection.json` sudah terverifikasi live end-to-end. |
| Migration `002`–`004`, Repository Booking/User, & Pengaman Test DB (Marsha — PR #26 `56a099e`) | **Sudah terintegrasi di `main`** | `migrations/002` (`is_active`), `003` (`updated_at` + composite index), `004` (`approver_rooms`), `UserRepository`, `BookingRepository` (`IsApproverAssigned`, locking, error mapping), dan `openSafeTestDB` (`campus_space_test`) sudah lulus integration test penuh. |
| Satu pintu registrasi `route/route.go` & middleware aplikasi + auth/RBAC (`middleware/middleware.go`, `middleware/auth.go`) | **Sudah diimplementasikan** | `route/route.go` (`RegisterRoutes`) menjadi satu-satunya tempat registrasi seluruh URL & pemasangan middleware (`Recover`, `RequestID`, `Logger`, `Authenticate` via `X-User-ID`, `AuthorizeRoles`); struct route dirapikan menjadi `RoomRoute` & `BookingRoute` (bebas istilah `Handler`). |
| Struktur folder testing `tests/unit/` & `tests/integration/` (PR #28 `3750e38`, PR #30 `f9e33e0`) | **Sudah terintegrasi di `main`** | Integration test di `tests/integration/repository/` (`campus_space_test`, termasuk `idempotency_repository_test.go`) dan unit test di `tests/unit/service/` & `tests/unit/middleware/`; seluruh unit test sudah dijalankan & lulus. |
| `Idempotency-Key` (`idempotency_keys`, `migrations/005`) | **Sudah diimplementasikan** | `005_create_idempotency_keys_table.sql`, `app/model/idempotency.go`, `CreateWithLockAndIdempotency`, `CreateBookingWithIdempotency` (SHA-256 deterministik, TTL 24 jam), wajib header di `POST /bookings/`, serta unit & integration test telah selesai dibuat. *(Pastikan migration `005` & integration test dijalankan terhadap `campus_space_test` sebelum merge PR akhir).* |
| Registrasi/Login JWT, API manajemen user/approver, Transactional Outbox, Outbox Relay, Redis, Asynq, Notification Worker | **Future scope (di luar target saat ini)** | Jangan dikerjakan dan jangan menambahkan dependency terkait (`jwt/v5`, `x/crypto`, Redis, Asynq) tanpa persetujuan. |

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

### E. Kontrak Dependency, Route/Middleware, & Rencana Migrasi Struktur Test
- **Persetujuan Dependency:** Dilarang menambah dependency ke `go.mod` tanpa persetujuan Arvi. **Jangan** memulihkan `github.com/golang-jwt/jwt/v5` atau `golang.org/x/crypto` dari `stash@{0}` karena autentikasi/JWT masih *future scope*.
- **Route & Middleware (Sudah Diimplementasikan):**
  - `route/route.go` (`RegisterRoutes`) menjadi satu-satunya pintu registrasi seluruh endpoint (`GET /`, `/rooms/*`, `/bookings/*`) dan pemasangan middleware, memanggil `RoomRoute` (`route/room.go`) dan `BookingRoute` (`route/booking.go`).
  - `middleware/middleware.go` menyediakan middleware dasar (`Recover`, `RequestID`, `Logger`), sedangkan `middleware/auth.go` menyediakan `Authenticate` (header `X-User-ID` ke PostgreSQL) dan `AuthorizeRoles` (RBAC). *(Login/JWT kriptografis tetap future scope).*
- **Struktur Test (`tests/unit/` & `tests/integration/`):**
  - **Integration tests (`tests/integration/repository/`):** Mencakup `booking_repository_test.go`, `room_repository_test.go`, `user_repository_test.go`, `idempotency_repository_test.go`, dan `test_helper_test.go` (`//go:build integration`, `package repository_test`, `openSafeTestDB` → `campus_space_test`). Command: `$env:TEST_DB_NAME="campus_space_test"; go test -tags=integration -count=1 -v ./tests/integration/repository`.
  - **Unit tests (`tests/unit/`):** Mencakup `tests/unit/service/` (`room_service_test.go`, `booking_service_test.go`, `idempotency_service_test.go`) dan `tests/unit/middleware/` (`auth_middleware_test.go`). Command: `go test -count=1 -v ./tests/unit/...`.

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

### Marsha — **SELESAI TAHAP BOOKING & MERGED KE `main`** (PR #26 `56a099e`)
- [x] **1.** Audit `migrations/002_create_users_table.sql`, `003_create_bookings_and_logs_table.sql`, dan schema DB.
- [x] **2.** Lengkapi `002` (`is_active`), `003` (`updated_at` + index komposit), dan buat `004_create_approver_rooms_table.sql`.
- [x] **3.** Perbarui `UserRepository` (`is_active`) dan `BookingRepository` (`IsApproverAssigned`, `FOR SHARE`/`FOR UPDATE`, `updated_at`, error mapping).
- [x] **4.** Amankan integration test DB melalui `test_helper_test.go` (`openSafeTestDB` -> `campus_space_test`) dan perluas integration tests, lalu merge PR #26 ke `main` *(file integration test telah dipindahkan ke `tests/integration/repository/` pada PR #28)*.
- [ ] **5. (Fase berikutnya):** Lanjut ke fase `Idempotency-Key` (`migrations/005` + repository) setelah kontrak disepakati tim.

### Robithoh — **SELESAI TAHAP BOOKING & MIGRASI UNIT TEST KE `main`** (PR #23 `c5f6e18`, PR #30 `f9e33e0`)
- [x] **1.** Selaraskan model `User` (`IsActive`), `Booking` (`UpdatedAt`), `BookingLog`, dan `ApproverRoom` di `app/model/`.
- [x] **2.** Perbarui `NewBookingService(bookingRepo, userRepo, roomRepo)` dengan validasi zero timestamp, RBAC penuh, ownership cancel, `approver_rooms`, dan `CheckRoomAvailability`.
- [x] **3.** Perbarui `route/booking.go` (strict filter `400`, error mapping `400`/`403`/`404`/`409`/`422`/`500`, `resolveActorID`) dan lengkapi unit tests, lalu merge PR #23 ke `main`.
- [x] **4.** Migrasi unit test ke `tests/unit/service/` (`package service_test`) dan merge PR #30 ke `main`.
- [ ] **5. (Fase berikutnya):** Lanjut ke fase `Idempotency-Key` (service & route) setelah kontrak disepakati tim.

### Arvi — **SELESAI TAHAP INTEGRASI, MIDDLEWARE, TESTING, & VERIFIKASI LIVE** (PR #22, #24, #27, #28, #29 Merged ke `main`)
- [x] **1.** Penyelarasan dokumentasi kontrak & workflow (PR #22 `edfc3ca`, PR #27 `bec4590`) dan audit keselarasan panduan dosen.
- [x] **2.** Wiring Booking di `main.go` & pembuatan `docs/CampusSpace_Postman_Collection.json` (PR #24 `bf21cb0`), serta review & merge PR #23 Robithoh dan PR #26 Marsha ke `main`.
- [x] **3.** Migrasi integration test ke `tests/integration/repository/` (PR #28 `3750e38`) dan implementasi satu pintu registrasi `route/route.go` + middleware dasar non-JWT `middleware/middleware.go` (PR #29 `85b77a9`), serta merge PR #30 Robithoh (`tests/unit/service/`).
- [x] **4.** Jalankan verifikasi gabungan penuh (`go build ./...`, `go vet ./...`, unit test `./tests/unit/...`, integration test `./tests/integration/repository` pada `campus_space_test`, dan uji live Postman 23 request end-to-end).
- [x] **5. (Finalisasi di `dev/arvi`):** Implementasi penuh `Idempotency-Key` (`migrations/005`, `app/model/idempotency.go`, repository, service, route, unit & integration test), middleware autentikasi `X-User-ID` & otorisasi `AuthorizeRoles` (`middleware/auth.go`), penyatuan penuh registrasi URL di `route/route.go` (`RoomRoute` & `BookingRoute`), diagram ERD di `README.md`, dan sinkronisasi seluruh dokumentasi. *(Tinggal jalankan migration `005` & integration test di `campus_space_test` lalu merge PR akhir ke `main`).*

---

## 7. Fase Berikutnya: Kontrak Final `Idempotency-Key` & Future Scope

### A. Kontrak Go Final `Idempotency-Key` (Disetujui Git Master — Siap Implementasi)

Keputusan teknis berikut melengkapi `docs/ARCHITECTURE.md` Bagian 5.3 dan menjadi acuan tunggal lintas layer (`app/model`, `app/repository`, `app/service`, `route`, dan `migrations/005`):

1. **Struct Bersama Fiber-Neutral (`app/model/idempotency.go`):**
   ```go
   // APIResponseEnvelope adalah representasi response envelope standar yang netral terhadap Fiber.
   type APIResponseEnvelope struct {
       Success bool   `json:"success"`
       Message string `json:"message"`
       Data    any    `json:"data"`
       Errors  any    `json:"errors"`
   }

   // IdempotencyRecord merepresentasikan baris pada tabel idempotency_keys.
   type IdempotencyRecord struct {
       ID             int64           `json:"id" db:"id"`
       UserID         int64           `json:"user_id" db:"user_id"`
       Endpoint       string          `json:"endpoint" db:"endpoint"`
       IdempotencyKey string          `json:"idempotency_key" db:"idempotency_key"`
       RequestHash    string          `json:"request_hash" db:"request_hash"`
       ResponseStatus *int            `json:"response_status" db:"response_status"`
       ResponseBody   json.RawMessage `json:"response_body" db:"response_body"`
       CreatedAt      time.Time       `json:"created_at" db:"created_at"`
       ExpiresAt      time.Time       `json:"expires_at" db:"expires_at"`
   }

   // IdempotencyInput membawa metadata key untuk operasi idempotent di repository.
   type IdempotencyInput struct {
       Key         string        // nilai header Idempotency-Key (sudah di-trim, 1..128 karakter)
       Endpoint    string        // default: "POST /bookings/"
       RequestHash string        // SHA-256 hex lowercase 64 karakter
       TTL         time.Duration // default: 24 * time.Hour
   }

   // IdempotentBookingResult membedakan hasil booking baru vs replay response tersimpan.
   type IdempotentBookingResult struct {
       Booking        *Booking        // terisi jika booking baru dibuat (Replayed == false)
       Replayed       bool            // true jika hasil replay dari idempotency_keys
       ResponseStatus int             // HTTP status code (201)
       ResponseBody   json.RawMessage // JSON response envelope tersimpan
   }
   ```
2. **Signature Method & Sentinel Errors (Additive — Method Lama Tetap Dipertahankan):**
   - **Repository (`app/repository/booking_repository.go`):**
     - Sentinel error baru: `ErrIdempotencyKeyConflict = errors.New("idempotency key already used with different request payload")` (`409 Conflict`).
     - Method baru pada `BookingRepository`:
       ```go
       CreateWithLockAndIdempotency(
           ctx context.Context,
           booking *model.Booking,
           initialLog *model.BookingLog,
           idem *model.IdempotencyInput,
           buildResponse func(created *model.Booking) (status int, body []byte, err error),
       ) (*model.IdempotentBookingResult, error)
       ```
       *(Jika `buildResponse == nil`, repository fallback membuat `201` + `json.Marshal(model.APIResponseEnvelope{Success: true, Message: "Reservasi berhasil diajukan", Data: booking, Errors: nil})` sehingga repository tidak pernah mengimpor Fiber).*
   - **Service (`app/service/booking_service.go`):**
     - Sentinel error baru: `ErrIdempotencyKeyRequired = errors.New("idempotency key is required")` (`400 Bad Request`) dan `ErrIdempotencyKeyTooLong = errors.New("idempotency key must not exceed 128 characters")` (`400 Bad Request`).
     - Method baru pada `BookingService`:
       ```go
       CreateBookingWithIdempotency(
           ctx context.Context,
           req *model.CreateBookingRequest,
           idempotencyKey string,
       ) (*model.IdempotentBookingResult, error)
       ```
   - **Route (`route/booking.go`):**
     - Header `Idempotency-Key` baru **diwajibkan** setelah `route/booking.go` beralih memanggil `CreateBookingWithIdempotency`.
     - Jika `result.Replayed == true`, tulis langsung `c.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSONCharsetUTF8)` dan `return c.Status(result.ResponseStatus).Send(result.ResponseBody)`.
3. **Normalisasi & SHA-256 `request_hash` Deterministik:**
   - Gunakan struct (bukan `map`) agar urutan field JSON deterministik: `user_id`, `room_id`, `purpose` (`strings.TrimSpace`), `start_time` (`UTC().Format(time.RFC3339)`), `end_time` (`UTC().Format(time.RFC3339)`).
   - Hash menggunakan `crypto/sha256` + `encoding/hex` (lowercase 64 karakter).
4. **Alur Transaksi PostgreSQL Atomik & Anti-Race (`CreateWithLockAndIdempotency`):**
   - `BEGIN` → klaim key dengan `INSERT INTO idempotency_keys (user_id, endpoint, idempotency_key, request_hash, expires_at) VALUES (...) ON CONFLICT (user_id, endpoint, idempotency_key) DO NOTHING RETURNING id`.
   - Jika konflik (`sql.ErrNoRows`), lakukan `SELECT ... (expires_at < NOW()) AS is_expired FROM idempotency_keys WHERE user_id = $1 AND endpoint = $2 AND idempotency_key = $3 FOR UPDATE` (jika `sql.ErrNoRows` karena transaksi paralel rollback, ulangi klaim `INSERT` maksimal 1x).
   - Jika baris aktif (`!is_expired`): `request_hash` beda → `ROLLBACK` + `ErrIdempotencyKeyConflict` (`409`); `request_hash` sama → return `Replayed: true` dengan `response_status` & `response_body` tersimpan.
   - Jika baris kedaluwarsa (`is_expired`): update in-place baris terkunci (`request_hash`, `response_status = NULL`, `response_body = NULL`, `created_at = NOW()`, `expires_at = NOW() + TTL`), lalu lanjut buat booking.
   - Lanjutkan alur booking (`FOR SHARE` user, `FOR UPDATE` room, cek overlap, `INSERT bookings RETURNING id, created_at, updated_at`, `INSERT booking_logs`), panggil `buildResponse(booking)`, `UPDATE idempotency_keys SET response_status = $1, response_body = $2 WHERE id = $3`, lalu `COMMIT`. Setiap kegagalan wajib `ROLLBACK` penuh.
5. **Pembagian Implementasi & Koordinasi:**
   - **Langkah awal (koordinasi karena laptop Robithoh sedang bermasalah):** `app/model/idempotency.go` dapat dimasukkan sebagai PR kecil kontrak model terlebih dahulu oleh Arvi (atau Marsha dengan persetujuan Arvi) tanpa menyentuh file Robithoh lainnya, agar Marsha bisa langsung mengerjakan `migrations/005` + repository tanpa terblokir.
   - **Marsha (`dev/marsha`):** `migrations/005_create_idempotency_keys_table.sql`, implementasi `CreateWithLockAndIdempotency` di `app/repository/booking_repository.go`, dan 8 skenario integration test di `tests/integration/repository/`.
   - **Robithoh (`dev/robithoh`):** `CreateBookingWithIdempotency` + helper normalisasi/SHA-256 di `app/service/booking_service.go`, pembacaan header `Idempotency-Key` & replay response di `route/booking.go`, dan unit tests di `tests/unit/service/`.
   - **Arvi (`dev/arvi`):** Update `docs/API_SPEC.md` & `docs/CampusSpace_Postman_Collection.json`, review/merge PR, dan verifikasi end-to-end.

### B. Future Scope (Di Luar Target Finalisasi Saat Ini)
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
- [ ] `gofmt` bersih, `go vet ./...`, `go build ./...`, unit test (`go test -count=1 ./...`), dan integration test (`TEST_DB_NAME=campus_space_test go test -tags=integration -count=1 -v ./tests/integration/repository`) lulus sesuai ruang lingkup PR.
- [ ] Dokumentasi diperbarui jujur sesuai status aktual yang teruji.
