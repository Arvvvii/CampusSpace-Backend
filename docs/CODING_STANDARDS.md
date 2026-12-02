
# CODING_STANDARDS.md — Konvensi Kode dan Kontrak Integrasi Go

Dokumen ini menetapkan kontrak bersama agar kode Arvi, Marsha, dan Robithoh dapat diintegrasikan. Jika implementasi yang sudah ada berbeda, jangan melakukan refactor besar diam-diam; laporkan perbedaannya dan sepakati perubahan.

## 1. Konvensi Go

- Nama file: `snake_case.go`, misalnya `room_repository.go`.
- Nama package: lowercase.
- Nama exported struct/interface/function: `PascalCase`.
- Nama variabel lokal: idiom Go, singkat dan jelas.
- Primary key di Go: `int64`, untuk memetakan PostgreSQL `BIGSERIAL`/`BIGINT`.
- JSON tag dan nama kolom database: `snake_case`.
- Format seluruh file Go dengan `gofmt`.
- Gunakan `context.Context` pada operasi repository yang berinteraksi dengan database.
- Jangan mengabaikan error; tangani atau teruskan dengan konteks yang memadai.

## 2. Kontrak Entity (Model)

Lokasi: `app/model/` (`room.go`, `user.go`, `booking.go`). Primary key memakai `int64`, dan tag `json` serta `db` memakai `snake_case`.

### Room (`app/model/room.go`)

```go
type Room struct {
	ID        int64     `json:"id" db:"id"`
	Code      string    `json:"code" db:"code"`
	Name      string    `json:"name" db:"name"`
	Building  string    `json:"building" db:"building"`
	Capacity  int       `json:"capacity" db:"capacity"`
	IsActive  bool      `json:"is_active" db:"is_active"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
}
```

### User, Booking, BookingLog, & ApproverRoom (`app/model/user.go`, `app/model/booking.go`)

Kontrak field lintas repository–service yang disepakati untuk penyelesaian modul Booking/User:

- `User`: `ID`, `Name`, `Email`, `PasswordHash` (`json:"-" db:"password_hash"` — tidak boleh diekspos ke JSON), `Role`, `IsActive bool` (`json:"is_active" db:"is_active"`), `CreatedAt`.
- `Booking`: `ID`, `UserID`, `RoomID`, `Purpose`, `StartTime`, `EndTime`, `Status`, `CreatedAt`, `UpdatedAt time.Time` (`json:"updated_at" db:"updated_at"`).
- `BookingLog`: `ID`, `BookingID`, `ActorID`, `FromStatus *string`, `ToStatus string`, `Note *string`, `CreatedAt`.
- `ApproverRoom`: `ID`, `ApproverID`, `RoomID`, `CreatedAt`.

Struct request DTO terpisah (`CreateRoomRequest`, `UpdateRoomRequest`, `CreateBookingRequest`, `UpdateBookingStatusRequest`) harus konsisten dengan `API_SPEC.md`. Jangan menambahkan field database yang belum disepakati.

## 3. Kontrak Repository

Lokasi: `app/repository/` (`room_repository.go`, `user_repository.go`, `booking_repository.go`).

```go
type RoomRepository interface {
	Create(ctx context.Context, room *model.Room) error
	GetAll(ctx context.Context) ([]model.Room, error)
	GetByID(ctx context.Context, id int64) (*model.Room, error)
	Update(ctx context.Context, room *model.Room) error
	Deactivate(ctx context.Context, id int64) error
}
```

Kontrak tambahan untuk penyelesaian Booking/User:
- `UserRepository`: `Create`, `GetByID`, `GetByEmail` (membaca & menyimpan `is_active` dan `role`, memetakan `ErrUserNotFound` & `ErrDuplicateEmail`).
- `BookingRepository`: `CreateWithLock`, `GetByID`, `GetAll`, `GetByUserID`, `GetByRoomID`, `CheckAvailability`, `UpdateStatus`, `GetLogsByBookingID`, dan `IsApproverAssigned(ctx context.Context, approverID, roomID int64) (bool, error)`.
- Operasi multi-query yang harus atomik (`CreateWithLock`, `UpdateStatus`) wajib berjalan dalam satu transaksi `BeginTx`/`Commit`/`Rollback` dan memetakan error DB (`sql.ErrNoRows`, `23505`, `23503`, `23514`) menjadi domain error yang dikenali service.

Tanggung jawab & aturan repository:

- Marsha membuat interface dan implementasi query PostgreSQL sesuai pembagian kerja.
- Robithoh menggunakan kontrak interface tersebut pada service; perubahan signature lintas layer harus dikoordinasikan sebelum mengubah implementasi.
- Repository tidak boleh mengimpor Fiber dan tidak mengirim HTTP response.
- Gunakan parameterized query; jangan menyisipkan input pengguna langsung ke string SQL.
- Jangan mengembalikan error database mentah ke client HTTP.

## 4. Business rules dan service

- Business rules berada di `app/service` mengikuti pola Modul 4.
- Fungsi validasi murni Go dan tidak menerima `*fiber.Ctx`.
- Validasi Room:
  - `code`, `name`, `building` tidak boleh kosong atau hanya spasi.
  - `capacity > 0`.
- Validasi & Business Rules Booking:
  - `UserID > 0`, `RoomID > 0`, `Purpose` tidak kosong/spasi, `StartTime` & `EndTime` tidak bernilai zero (`!IsZero()`), dan `StartTime.Before(EndTime)`.
  - `NewBookingService` menerima `(bookingRepo, userRepo, roomRepo)` untuk memeriksa user aktif, role (`student`, `approver`, `admin`), room aktif/eksistensi, kepemilikan cancel, dan `IsApproverAssigned`.
- Unit test business rules tidak boleh bergantung pada PostgreSQL atau HTTP request (gunakan mock/fake repository).
- Pola constructor/dependency injection mengikuti implementasi project yang disepakati; jangan membuat pola baru tanpa kebutuhan.

## 5. Route, Middleware, dan Batas Layer

- Route Fiber berada di `route/` dengan pembagian target:
  - `route/route.go` *(target satu pintu registrasi — belum dibuat di kode)*: mendaftarkan seluruh endpoint dan memasang middleware.
  - `route/room.go`: endpoint khusus Rooms.
  - `route/booking.go`: endpoint khusus Bookings.
  - Jangan menggabungkan seluruh implementasi endpoint ke satu file.
- Pada kode aktual `56a099e`, `main.go` masih memanggil `route.RegisterRoomRoutes` dan `route.RegisterBookingRoutes` secara langsung. Saat `route/route.go` diimplementasikan (dikoordinasikan Arvi), `main.go` cukup memanggil satu fungsi registrasi route terpusat.
- Middleware berada di `middleware/` (saat ini masih `.gitkeep`): bedakan middleware dasar aplikasi (logging/recovery/konteks request sesuai kebutuhan arsitektur tanpa dependency baru) dengan middleware autentikasi/otorisasi berbasis JWT/session yang masih *future scope*.
- Jangan memindahkan business rules atau query SQL ke route.
- Jangan menambahkan folder/layer `controller`, `handler`, `usecase`, atau `delivery`. *(Catatan audit: penamaan internal struct `RoomHandler`/`BookingHandler` pada implementasi existing sebaiknya tidak dijadikan pola baru dan dapat dirapikan bila tim sepakat).*
- Repository dan business rules tidak boleh bergantung pada Fiber context.

## 6. Standard JSON response envelope

Semua endpoint menggunakan bentuk konsisten. Endpoint health check `GET /` juga mengikuti envelope ini:

```json
{
  "success": true,
  "message": "Pesan deskriptif singkat",
  "data": {},
  "errors": null
}
```

Untuk error, `success` bernilai `false`; `data` bernilai `null`; `errors` dapat berisi informasi validasi yang aman untuk client. Bentuk detail `errors` belum ditetapkan secara final; jangan mengarang kontrak baru tanpa persetujuan tim.

Pemetaan status:

- `200 OK`: berhasil mengambil, memperbarui, atau menonaktifkan.
- `201 Created`: berhasil membuat (`POST /rooms`).
- `400 Bad Request`: JSON salah atau parameter ID bukan angka valid.
- `403 Forbidden`: aktor tidak memiliki hak akses atau user berstatus nonaktif pada operasi yang mensyaratkannya.
- `404 Not Found`: resource yang diminta tidak ditemukan (misalnya room, user, atau booking).
- `409 Conflict`: kode ruangan duplikat, konflik jadwal, ruangan nonaktif saat pemeriksaan/pengajuan booking, atau transisi status booking ilegal.
- `422 Unprocessable Entity`: business validation gagal, misalnya rentang waktu tidak valid atau field wajib tidak memenuhi aturan.
- `500 Internal Server Error`: kesalahan internal/database yang tidak terduga.

## 7. Database dan keamanan

- Jangan hardcode password, token, atau credential.
- Ambil konfigurasi dari environment melalui package `config`.
- File `.env` lokal wajib di-ignore; commit hanya `.env.example`.
- Jangan memasukkan secret ke log atau response.
- Gunakan query parameterized.
- Gunakan transaksi untuk operasi multi-query yang harus atomik.
- Implementasi saat ini menggunakan `database/sql` dengan driver PostgreSQL `github.com/jackc/pgx/v5/stdlib` (pgx v5). Koneksi dan connection pool dikelola di `database/postgres.go`.
- **Keamanan Integration Test DB:** Integration test PostgreSQL wajib memakai database uji terpisah (`campus_space_test` jika `TEST_DB_NAME` kosong, atau gagal dengan pesan aman); jangan pernah default ke database development (`campus_space`).
- **Persetujuan Dependency:** Jangan menambahkan dependency baru pada `go.mod` tanpa persetujuan Arvi (Git Master). Dependency JWT/crypto maupun Redis/Asynq **tidak** boleh ditambahkan selama fitur terkait masih *future scope*.

## 8. Error handling

- Bedakan error validasi, record tidak ditemukan, konflik unique, dan error internal.
- Jangan membocorkan SQL, stack trace, password, atau credential ke client.
- Bungkus error internal dengan konteks yang berguna untuk log.
- Jangan mengubah error menjadi sukses atau mengabaikannya.

## 9. Struktur Testing dan Pemeriksaan Kualitas

### Struktur Testing Aktual vs Target
- **Struktur aktual di `main` (`56a099e`):**
  - Unit tests: `app/service/room_service_test.go` dan `app/service/booking_service_test.go` (`package service`, murni Go dengan mock repository, tanpa PostgreSQL).
  - Integration tests: `app/repository/room_repository_test.go`, `user_repository_test.go`, `booking_repository_test.go`, dan `test_helper_test.go` (`//go:build integration`, `package repository_test`, menggunakan `openSafeTestDB` yang memaksa database uji `campus_space_test`).
- **Struktur target yang ditetapkan dokumentasi:**
  - `tests/unit/` (misal `tests/unit/service/` dengan `package service_test`, tanpa PostgreSQL, memakai mock/fake repository).
  - `tests/integration/` (misal `tests/integration/repository/` dengan `//go:build integration` & `package repository_test`, serta `tests/integration/route/` untuk E2E API test, wajib `campus_space_test`).
- **Rencana migrasi file test:** Jangan memindahkan file test pada tahap dokumentasi ini; perpindahan dilakukan secara terkoordinasi antara Arvi, Marsha (integration test), dan Robithoh (unit test) dalam PR terpisah setelah disepakati.

### Perintah Pemeriksaan (Sesuai Struktur Aktual `56a099e`)

```bash
gofmt -w <file-go-yang-diubah>
go vet ./...
go test -count=1 ./...
go build ./...
git diff --check
git status
```

Menjalankan integration test PostgreSQL (wajib diarahkan ke `campus_space_test`):

```bash
# Struktur aktual saat ini:
TEST_DB_NAME=campus_space_test go test -tags=integration -v ./app/repository

# Struktur target setelah migrasi folder tests/ disepakati:
TEST_DB_NAME=campus_space_test go test -tags=integration -v ./tests/integration/...
```

Jalankan perintah yang relevan; jika database test belum tersedia, laporkan bahwa test integrasi belum dijalankan dan jangan mengklaim semuanya lulus.

## 10. Aturan perubahan kontrak

Perubahan pada entity, nama field, tipe ID, interface repository, response envelope, endpoint, atau perilaku DELETE harus disepakati oleh anggota terkait dan Git Master. Perbarui dokumen terkait dalam PR yang sama atau PR dokumentasi yang disepakati.
