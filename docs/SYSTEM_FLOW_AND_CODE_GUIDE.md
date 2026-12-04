# Panduan Lengkap Arsitektur, Alur Sistem, & Bedah Kode CampusSpace Backend

Dokumen ini disusun khusus sebagai panduan penguasaan penuh sistem **CampusSpace Backend** (alasan pemilihan proyek, arsitektur Clean Architecture Modul 4, alur data dari HTTP sampai PostgreSQL, serta bedah kode tiap layer).

---

## 1. Kenapa Memilih Proyek CampusSpace?

### Masalah Nyata di Kampus
Peminjaman ruang kelas, laboratorium komputer, aula, dan ruang sekretariat di kampus sering mengalami 4 masalah klasik:
1. **Bentrok Jadwal (*Double Booking*):** Dua organisasi atau kelas memesan ruangan dan jam yang sama hampir bersamaan karena pencatatan masih manual (chat/spreadsheet) tanpa penguncian database.
2. **Duplikasi Akibat Koneksi Lambat (*Retry*):** Mahasiswa menekan tombol *"Ajukan"* berkali-kali saat Wi-Fi kampus lambat sehingga terbuat banyak pengajuan ganda.
3. **Persetujuan Tidak Terkontrol:** Tidak jelas siapa pengelola yang berhak menyetujui ruangan tertentu, atau admin ikut mengubah status pengajuan tanpa jejak.
4. **Tidak Ada *Audit Trail*:** Saat terjadi sengketa jadwal, tidak ada catatan kronologis siapa yang menyetujui, menolak, atau membatalkan dan kapan waktunya.

### Solusi Teknis CampusSpace
CampusSpace menyelesaikan keempat masalah tersebut di sisi backend menggunakan **Go + Fiber v2 + PostgreSQL**:
- **Anti-*Double Booking* dengan Pessimistic Locking (`SELECT ... FOR UPDATE`):** Mengunci baris ruangan di PostgreSQL saat transaksi pengecekan bentrok berlangsung sehingga dua request bersamaan dieksekusi berurutan (serial).
- **Anti-Duplikasi Retry dengan `Idempotency-Key`:** Menyimpan hash SHA-256 payload dan hasil respons di tabel `idempotency_keys` (TTL 24 jam) dalam transaksi yang sama.
- **RBAC Berlapis (*Defense in Depth*):** Gerbang `middleware/auth.go` menolak user tak dikenal (`401`) dan role tidak berhak (`403`), lalu `app/service/` memverifikasi kepemilikan booking & penugasan pengelola di `approver_rooms`.
- **Audit Log Atomik (`booking_logs`):** Setiap pembuatan maupun perubahan status booking wajib mencatat log dalam 1 transaksi database yang sama — jika gagal catat log, perubahan booking ikut *rollback*.

---

## 2. Peta Arsitektur Lengkap (Clean Architecture Modul 4)

### Diagram Alur Layer & Arah Ketergantungan

```mermaid
flowchart TD
    Client["Client / Postman\n(HTTP Request + Header X-User-ID & Idempotency-Key)"]
    MW["1. Layer Middleware (middleware/)\nRecover -> RequestID -> Logger -> Authenticate -> AuthorizeRoles"]
    Route["2. Layer Route (route/)\nroute.go (Satu Pintu URL) -> room.go / booking.go\n(Baca HTTP param/body, panggil Service, kirim JSON via helper/)"]
    Service["3. Layer Service (app/service/)\nroom_service.go & booking_service.go\n(Validasi aturan bisnis, RBAC detail, SHA-256 Idempotency — Murni Go)"]
    Repo["4. Layer Repository (app/repository/)\nroom_repository.go, user_repository.go, booking_repository.go\n(Parameterized SQL, Transaksi ACID, Row Locking FOR UPDATE)"]
    DB[("5. PostgreSQL\nrooms, users, bookings,\nbooking_logs, approver_rooms, idempotency_keys")]

    Client --> MW --> Route --> Service --> Repo --> DB
```

### Tanggung Jawab Semua Folder di Proyek Ini

| Folder / File | Fungsi Nyata di Proyek | Boleh Import Fiber? | Boleh Ada SQL? |
| --- | --- | :---: | :---: |
| `main.go` | Merakit koneksi DB, repository, service, lalu memanggil `route.RegisterRoutes` dan menjalankan server. | Ya | Tidak |
| `config/` | Membaca environment variable (`APP_PORT`, `DB_HOST`, `DB_NAME`, dll.). | Tidak | Tidak |
| `database/` | Membuka koneksi PostgreSQL (`pgx/v5/stdlib`) dan mengatur *connection pool*. | Tidak | Ping saja |
| `helper/response.go` | Membungkus seluruh output JSON (`helper.Success` & `helper.Error`) agar format respons selalu seragam. | Ya | Tidak |
| `middleware/` | `middleware.go` (`Recover`, `RequestID`, `Logger`) & `auth.go` (`Authenticate` `X-User-ID`, `AuthorizeRoles` RBAC). | Ya | Lewat `UserRepository` |
| `route/` | `route.go` mendaftarkan **seluruh URL** di 1 tempat; `room.go` & `booking.go` membaca request HTTP & memetakan error dari `service` ke HTTP status code. | Ya | **Dilarang** |
| `app/service/` | **Otak aturan bisnis**: validasi input, aturan jam, kepemilikan cancel, `approver_rooms`, transisi status, hash `Idempotency-Key`. | **Dilarang** | **Dilarang** |
| `app/repository/` | Eksekusi SQL PostgreSQL (`$1, $2`), transaksi `BeginTx`/`Commit`/`Rollback`, `FOR SHARE`/`FOR UPDATE`, mapping error SQL ke Go error. | **Dilarang** | **Ya (Satu-satunya)** |
| `app/model/` | Definisi struct tabel & request/response JSON (`Room`, `User`, `Booking`, `BookingLog`, `IdempotencyRecord`). | Tidak | Tidak |
| `tests/unit/` | Menguji `service` & `middleware` memakai *mock/stub* tanpa menyentuh PostgreSQL (sangat cepat). | Khusus test middleware | Tidak |
| `tests/integration/` | Menguji `repository` langsung ke database uji `campus_space_test` (dicek dengan `openSafeTestDB`). | Tidak | Ya (setup/cleanup) |

---

## 3. Jawaban Atas Pertanyaan Kritis Arsitektur (Penting untuk Presentasi!)

### Q1: Di folder `route/` ada `route.go`, `room.go`, dan `booking.go` — apakah memecah 3 file membuang proses backend?
**Sama sekali TIDAK (0% overhead).**
Go adalah bahasa *compiled* (dikompilasi menjadi 1 file mesin `.exe`). Ketiga file tersebut berada dalam `package route` yang sama. Saat `go build`, compiler Go menyatukan ketiganya menjadi kode mesin yang **100% identik** seperti ditulis dalam 1 file. Alasan dipisah menjadi 3 file murni untuk **kerapian manusia (*maintainability*)**:
- `route/route.go` menjadi **peta tunggal seluruh URL dan middleware** (cukup buka 1 file untuk melihat semua endpoint).
- `route/room.go` dan `route/booking.go` menyimpan fungsi pembacaan HTTP per modul agar `route.go` tidak membengkak ratusan baris dan tidak *merge conflict* saat dikerjakan bertiga.

### Q2: Kenapa di contoh modul kadang hanya ada 1 file `route.go` tanpa `room.go`/`booking.go`?
Pada contoh sederhana di modul, `service` menerima langsung `*fiber.Ctx` sehingga parsing JSON HTTP bercampur di dalam `service`. Di **CampusSpace**, kita menerapkan Clean Architecture yang **lebih ketat dan sesuai standar industri**: `app/service/` **steril dari `*fiber.Ctx`**, sehingga seluruh aturan bisnis di `service` bisa di-unit-test murni di `tests/unit/service/` tanpa perlu membuat HTTP request palsu. Karena `service` tidak menyentuh Fiber, adaptor tipis HTTP diletakkan di `route/room.go` dan `route/booking.go`.

### Q3: Apa maksud catatan *"Route dijadikan satu, biar nanti menangkap errornya di service"*?
Artinya ada dua aturan yang harus dipenuhi (dan keduanya sekarang **sudah terpenuhi**):
1. **Pendaftaran route dijadikan satu pintu** di `route/route.go` (`RegisterRoutes`).
2. **Keputusan error bisnis harus berasal dari `app/service/`**, bukan dicek liar di `route/`. Contohnya: kapasitas ruangan `<= 0` (`service.ErrInvalidCapacity`), jam mulai `>=` jam selesai (`service.ErrInvalidTimeRange`), approver belum ditugaskan ke ruangan (`service.ErrApproverNotAssigned`), atau student membatalkan booking orang lain (`service.ErrNotBookingOwner`) — semuanya ditangkap dan dihasilkan oleh `service`, lalu `route` cukup menerjemahkan error `service` tersebut menjadi kode HTTP (`422`, `403`, `409`, `404`) lewat `helper.Error(...)`.

### Q4: Kenapa di `app/service/` hanya ada 2 file (`room_service.go` dan `booking_service.go`)?
**Karena jumlah file `service` mengikuti jumlah modul bisnis aktif (endpoint domain), bukan jumlah tabel database!**
- Tabel database kita ada 6 (`rooms`, `users`, `bookings`, `booking_logs`, `approver_rooms`, `idempotency_keys`), tetapi `booking_logs`, `approver_rooms`, dan `idempotency_keys` adalah bagian dari siklus bisnis **Booking**, sedangkan `users` dipakai oleh `BookingService` (lewat `userRepo`) dan `middleware.Authenticate` untuk memverifikasi akun & role.
- Karena endpoint manajemen CRUD `/users/*` masih *future scope*, membuat `user_service.go` kosong yang tidak dipakai justru melanggar prinsip industri (*YAGNI — You Aren't Gonna Need It*).

---

## 4. Bedah Kode Lengkap: Perjalanan 1 Request dari Awal Sampai Database

Mari kita ikuti perjalanan nyata saat mahasiswa mengirim **`POST /bookings/`** dari Postman sampai tersimpan di PostgreSQL:

### Tahap 0 — Perakitan Dependency di `main.go` (*Dependency Injection*)
Saat server dinyalakan (`go run .`), `main.go` membuka koneksi DB lalu merakit layer dari dalam ke luar (`DB → Repository → Service → Route`):

```go
roomRepo := repository.NewRoomRepository(db)
userRepo := repository.NewUserRepository(db)
bookingRepo := repository.NewBookingRepository(db)

roomService := service.NewRoomService(roomRepo)
bookingService := service.NewBookingService(bookingRepo, userRepo, roomRepo)

app := fiber.New(fiber.Config{AppName: cfg.App.Name})
route.RegisterRoutes(app, userRepo, roomService, bookingService)
```

---

### Tahap 1 — Pintu Tunggal `route/route.go` & Pemeriksaan `middleware/auth.go`
Request masuk ke `POST /bookings/`. Di `route/route.go`, endpoint ini dijaga oleh `auth` (`Authenticate`) dan `AuthorizeRoles("student")`:

```go
// route/route.go
bookings := app.Group("/bookings")
bookings.Post("/", auth, middleware.AuthorizeRoles("student"), bookingRoute.CreateBooking)
```

Di `middleware/auth.go`, middleware memeriksa header `X-User-ID` ke PostgreSQL sebelum mengizinkan request lanjut:

```go
// middleware/auth.go
user, err := userRepo.GetByID(c.Context(), userID)
if err != nil {
    if errors.Is(err, repository.ErrUserNotFound) {
        return helper.Error(c, fiber.StatusUnauthorized, "Autentikasi gagal: pengguna tidak ditemukan", nil)
    }
    return helper.Error(c, fiber.StatusInternalServerError, "Gagal memverifikasi autentikasi pengguna", nil)
}
if !user.IsActive {
    return helper.Error(c, fiber.StatusForbidden, "Akses ditolak: akun pengguna berstatus nonaktif", nil)
}
c.Locals("user_id", user.ID)
c.Locals("user_role", user.Role)
return c.Next()
```
Lalu `AuthorizeRoles("student")` memastikan `user_role == "student"`. Jika yang mengirim adalah `admin` (`X-User-ID: 3`), request langsung dihentikan di sini dengan `403 Forbidden`!

---

### Tahap 2 — Pembacaan HTTP & Pemetaan Error di `route/booking.go`
Setelah lolos middleware, `BookingRoute.CreateBooking` membaca header `Idempotency-Key` dan JSON body, mengambil `user_id` dari `c.Locals("user_id")`, lalu menyerahkan proses sepenuhnya ke `BookingService`:

```go
// route/booking.go
req.UserID = resolveActorID(c, req.UserID)

result, err := h.service.CreateBookingWithIdempotency(c.Context(), &req, idempotencyKey)
if err != nil {
    if errors.Is(err, service.ErrInvalidTimeRange) || errors.Is(err, service.ErrPurposeRequired) {
        return jsonError(c, fiber.StatusUnprocessableEntity, "Validasi pengajuan reservasi gagal", err.Error())
    }
    if errors.Is(err, repository.ErrIdempotencyKeyConflict) {
        return jsonError(c, fiber.StatusConflict, "Idempotency-Key sudah digunakan dengan payload yang berbeda", nil)
    }
    if errors.Is(err, repository.ErrBookingConflict) {
        return jsonError(c, fiber.StatusConflict, "Jadwal reservasi bertabrakan dengan reservasi lain", nil)
    }
    // ... pemetaan error lainnya ...
}

if result.Replayed {
    c.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSONCharsetUTF8)
    return c.Status(result.ResponseStatus).Send(result.ResponseBody)
}
return jsonSuccess(c, fiber.StatusCreated, "Reservasi berhasil diajukan", result.Booking)
```
Perhatikan: **tidak ada logika SQL atau perhitungan jam di `route/`** — tugasnya murni jembatan HTTP.

---

### Tahap 3 — Validasi Bisnis & Hash SHA-256 di `app/service/booking_service.go`
Di `BookingService`, semua aturan bisnis diperiksa dengan kode Go murni (tanpa Fiber), lalu payload dinormalisasi ke UTC RFC3339 dan di-hash dengan SHA-256:

```go
// app/service/booking_service.go
func computeCreateBookingHash(req *model.CreateBookingRequest) (string, error) {
    normalized := normalizedCreateBookingPayload{
        UserID:    req.UserID,
        RoomID:    req.RoomID,
        Purpose:   strings.TrimSpace(req.Purpose),
        StartTime: req.StartTime.UTC().Format(time.RFC3339),
        EndTime:   req.EndTime.UTC().Format(time.RFC3339),
    }
    raw, err := json.Marshal(normalized)
    if err != nil {
        return "", err
    }
    sum := sha256.Sum256(raw)
    return hex.EncodeToString(sum[:]), nil
}
```
Menggunakan `struct` (bukan `map`) menjamin urutan field JSON selalu sama persis sehingga hash SHA-256 100% deterministik.

---

### Tahap 4 — Transaksi ACID, Locking, & Idempotency di `app/repository/booking_repository.go`
Inilah inti keandalan database CampusSpace. Semuanya berjalan dalam **satu transaksi `tx` (`BeginTx` ... `Commit`, dengan `defer tx.Rollback()`)**:

1. **Klaim `Idempotency-Key` tanpa race condition:**
   ```sql
   INSERT INTO idempotency_keys (user_id, endpoint, idempotency_key, request_hash, expires_at)
   VALUES ($1, $2, $3, $4, NOW() + ($5 * INTERVAL '1 second'))
   ON CONFLICT (user_id, endpoint, idempotency_key) DO NOTHING
   RETURNING id
   ```
   Jika sudah ada, kunci barisnya dengan `SELECT ... FOR UPDATE`: bila `request_hash` sama kembalikan respons lama (*replay*), bila berbeda kembalikan `ErrIdempotencyKeyConflict` (`409`).
2. **Kunci baris ruangan (`SELECT ... FOR UPDATE`) agar anti-*double booking*:**
   ```sql
   SELECT id, is_active FROM rooms WHERE id = $1 FOR UPDATE
   ```
   Jika ada mahasiswa ke-2 memesan ruangan yang sama di milidetik yang sama, query mahasiswa ke-2 **antre menunggu** sampai transaksi mahasiswa ke-1 selesai `COMMIT`.
3. **Cek irisan jadwal pada booking aktif (`pending` / `approved`):**
   ```sql
   SELECT id FROM bookings
   WHERE room_id = $1
     AND status IN ('pending', 'approved')
     AND start_time < $3
     AND end_time > $2
   LIMIT 1
   ```
4. **Simpan `bookings` → simpan `booking_logs` → simpan JSON respons di `idempotency_keys` → `COMMIT`!**
   Jika salah satu langkah gagal, `defer tx.Rollback()` membatalkan semuanya sehingga database tidak pernah berisi data setengah jadi.

