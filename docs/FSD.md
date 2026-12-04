# FSD.md — Functional Specification Document (CampusSpace Backend)

## 1. Tujuan Dokumen

Dokumen *Functional Specification Document* (FSD) ini menjabarkan **perilaku fungsional sistem secara rinci** — bagaimana setiap fitur bekerja dari sisi aktor, input, proses validasi, aturan transisi status, hingga output HTTP yang dihasilkan oleh **CampusSpace Backend**. Dokumen ini berpasangan dengan [SRS.md](SRS.md) (*apa* kebutuhan sistem) dan [ARCHITECTURE.md](ARCHITECTURE.md) (*bagaimana* arsitektur teknisnya).

---

## 2. Aktor & Matriks Hak Akses (RBAC)

Identitas pengguna diverifikasi pada gerbang `middleware.Authenticate` melalui header `X-User-ID` terhadap tabel `users` (`is_active = TRUE`), lalu diperiksa hak aksesnya oleh `middleware.AuthorizeRoles` dan aturan bisnis di `app/service/`.

| Operasi Fungsional | Endpoint | Publik | `student` | `approver` | `admin` |
| --- | --- | :---: | :---: | :---: | :---: |
| Cek kesehatan server | `GET /` | Ya | Ya | Ya | Ya |
| Lihat daftar & detail ruangan | `GET /rooms/`, `GET /rooms/:id` | Ya | Ya | Ya | Ya |
| Tambah, ubah, & nonaktifkan ruangan | `POST /rooms/`, `PUT /rooms/:id`, `DELETE /rooms/:id` | Tidak | Tidak (`403`) | Tidak (`403`) | **Ya** |
| Cek ketersediaan jadwal ruangan | `GET /bookings/availability` | Ya | Ya | Ya | Ya |
| Ajukan reservasi ruangan baru | `POST /bookings/` (+ `Idempotency-Key`) | Tidak (`401`) | **Ya** | Tidak (`403`) | Tidak (`403`) |
| Lihat daftar, detail, & log reservasi | `GET /bookings/`, `/:id`, `/:id/logs` | Tidak (`401`) | Ya | Ya | Ya |
| Setujui / tolak reservasi (`pending`) | `PATCH /bookings/:id/status` | Tidak (`401`) | Tidak (`403`) | **Ya** *(khusus ruangan di `approver_rooms`)* | Tidak (`403`) |
| Batalkan reservasi (`cancelled`) | `PATCH /bookings/:id/status` | Tidak (`401`) | **Ya** *(khusus milik sendiri)* | Tidak (`403`) | Tidak (`403`) |

---

## 3. Spesifikasi Alur Fungsional Utama

### 3.1 Alur 1 — Manajemen Data Ruangan & *Soft Delete* (`Admin`)

1. **Tambah Ruangan (`POST /rooms/`):**
   - Admin mengirim header `X-User-ID` (role `admin`) dan body JSON `{ "code", "name", "building", "capacity" }`.
   - `RoomService` memangkas spasi (`strings.TrimSpace`) dan memvalidasi bahwa `code`, `name`, `building` tidak kosong serta `capacity > 0` (jika gagal → `422 Unprocessable Entity`).
   - `RoomRepository` menyimpan baris baru dengan `is_active = TRUE`. Jika `code` sudah dipakai ruangan lain (`SQLSTATE 23505`), sistem mengembalikan `409 Conflict`.
2. **Perbarui Ruangan (`PUT /rooms/:id`):**
   - Admin memperbarui data ruangan termasuk status `is_active` (`true`/`false`), sehingga ruangan yang sempat dinonaktifkan dapat diaktifkan kembali.
3. **Nonaktifkan Ruangan / *Soft Delete* (`DELETE /rooms/:id`):**
   - Sistem **tidak menghapus baris fisik** di tabel `rooms` agar riwayat `bookings` lama tetap utuh (integritas *foreign key* terjaga).
   - Sistem mengubah `is_active = FALSE`. Ruangan yang berstatus `is_active = FALSE` otomatis ditolak (`409 Conflict`) bila dipesan baru atau dicek ketersediaannya.

---

### 3.2 Alur 2 — Pengecekan Ketersediaan Ruangan (`GET /bookings/availability`)

1. Klien mengirim query parameter `room_id`, `start_time` (RFC3339), dan `end_time` (RFC3339).
2. Jika format parameter tidak valid → `400 Bad Request`; jika `start_time >= end_time` → `422 Unprocessable Entity`.
3. `BookingService` memeriksa keberadaan ruangan (`404` bila tidak ditemukan) dan status aktifnya (`409` bila nonaktif).
4. `BookingRepository` mengecek apakah ada booking berstatus `pending` atau `approved` pada ruangan tersebut yang memenuhi rumus irisan waktu:
   ```text
   existing.start_time < requested.end_time AND existing.end_time > requested.start_time
   ```
5. Sistem mengembalikan `200 OK` dengan `{ "room_id": <id>, "available": true | false }`. Slot yang bersebelahan persis (misal `09:00–11:00` lalu `11:00–13:00`) dinyatakan **tersedia (`available: true`)**.

---

### 3.3 Alur 3 — Pengajuan Reservasi dengan Anti-*Double Booking* & `Idempotency-Key` (`Student`)

```mermaid
sequenceDiagram
    participant S as Student (Client)
    participant MW as Middleware (Auth + Role)
    participant R as BookingRoute
    participant SVC as BookingService
    participant REPO as BookingRepository
    participant DB as PostgreSQL

    S->>MW: POST /bookings/ (X-User-ID, Idempotency-Key, JSON)
    MW->>DB: Cek user aktif & role = student
    MW->>R: Teruskan (c.Locals user_id & user_role)
    R->>SVC: CreateBookingWithIdempotency(req, key)
    SVC->>SVC: Validasi input + hitung SHA-256 request_hash
    SVC->>REPO: CreateWithLockAndIdempotency(...)
    REPO->>DB: BEGIN
    REPO->>DB: Klaim key (INSERT idempotency_keys ON CONFLICT DO NOTHING)
    alt Key sudah ada & belum expired
        DB-->>REPO: Baris existing (SELECT ... FOR UPDATE)
        alt Hash sama
            REPO-->>R: Replay response tersimpan (201 Created)
        else Hash berbeda
            REPO-->>R: ErrIdempotencyKeyConflict (409 Conflict)
        end
    else Key baru atau sudah expired
        REPO->>DB: SELECT user FOR SHARE & SELECT room FOR UPDATE
        REPO->>DB: Cek overlap jadwal (pending / approved)
        REPO->>DB: INSERT bookings (status='pending')
        REPO->>DB: INSERT booking_logs (from=NULL, to='pending')
        REPO->>DB: UPDATE idempotency_keys (simpan response 201)
        REPO->>DB: COMMIT
        REPO-->>R: Booking baru (201 Created)
    end
    R-->>S: JSON Response Envelope
```

**Aturan penting pada alur ini:**
- **Kewajiban `Idempotency-Key`:** Tanpa header atau `> 128` karakter langsung ditolak `400 Bad Request`.
- **Normalisasi Hash:** `purpose` di-*trim* dan `start_time`/`end_time` dikonversi ke UTC RFC3339 sebelum di-hash SHA-256, sehingga perbedaan zona waktu penulisan (misal `+07:00` vs `Z`) untuk jam yang sama tetap dikenali sebagai payload identik.
- **Atomisitas Penuh:** Jika ruangan penuh (`409`) atau nonaktif (`409`), `ROLLBACK` membatalkan klaim `idempotency_keys`, `bookings`, dan `booking_logs` sekaligus.

---

### 3.4 Alur 4 — Siklus Hidup Status Reservasi (`PATCH /bookings/:id/status`)

```mermaid
stateDiagram-v2
    [*] --> pending : Student mengajukan (POST /bookings/)
    pending --> approved : Approver ruangan menyetujui
    pending --> rejected : Approver ruangan menolak
    pending --> cancelled : Student pemilik membatalkan
    approved --> cancelled : Student pemilik membatalkan
    rejected --> [*]
    cancelled --> [*]
```

**Aturan transisi & otorisasi detail di `BookingService`:**
1. **`pending → approved` atau `pending → rejected`:**
   - Hanya boleh dilakukan oleh `approver` aktif yang **ditugaskan pada ruangan tersebut** di tabel `approver_rooms` (jika belum ditugaskan → `403 Forbidden`).
2. **`pending → cancelled` atau `approved → cancelled`:**
   - Hanya boleh dilakukan oleh `student` aktif yang merupakan **pemilik booking tersebut** (`booking.UserID == actorID`; jika milik orang lain → `403 Forbidden`).
3. **Status Terminal (`rejected` & `cancelled`):**
   - Tidak dapat diubah lagi ke status apa pun (`409 Conflict`). Setiap ruangan yang booking-nya menjadi `rejected` atau `cancelled` otomatis melepaskan slot waktunya agar bisa dipesan mahasiswa lain.
4. **Audit Trail Atomik:**
   - Di dalam transaksi `UpdateStatus`, baris booking dikunci (`SELECT status FROM bookings WHERE id = $1 FOR UPDATE`), kolom `status` & `updated_at` diperbarui, dan 1 baris riwayat baru (`from_status`, `to_status`, `actor_id`, `note`) ditambahkan ke `booking_logs`.

---

### 3.5 Alur 5 — Daftar, Filter Tunggal, Detail, & Riwayat Audit Log

1. **`GET /bookings/`:**
   - Tanpa query parameter: mengembalikan seluruh daftar booking terurut dari yang terbaru.
   - Dengan `?user_id=<id>`: menampilkan daftar booking milik satu user.
   - Dengan `?room_id=<id>`: menampilkan daftar booking pada satu ruangan.
   - Mengirim `user_id` dan `room_id` bersamaan, atau mengirim nilai non-angka/`<= 0`, ditolak tegas dengan `400 Bad Request` (tidak pernah diam-diam fallback menampilkan semua data).
2. **`GET /bookings/:id` & `GET /bookings/:id/logs`:**
   - Mengembalikan detail reservasi atau daftar kronologis `booking_logs` (`ORDER BY created_at ASC, id ASC`). Jika ID booking tidak ditemukan di database, keduanya konsisten mengembalikan `404 Not Found`.

---

## 4. Standar Format Respons Fungsional

Seluruh respons sukses maupun gagal dikeluarkan melalui `helper.Success` dan `helper.Error` (`helper/response.go`) dengan struktur seragam:

```json
{
  "success": true,
  "message": "Reservasi berhasil diajukan",
  "data": {
    "id": 1,
    "user_id": 1,
    "room_id": 1,
    "purpose": "Praktikum Pemrograman Backend",
    "start_time": "2026-11-25T09:00:00Z",
    "end_time": "2026-11-25T11:00:00Z",
    "status": "pending",
    "created_at": "2026-11-20T08:00:00Z",
    "updated_at": "2026-11-20T08:00:00Z"
  },
  "errors": null
}
```

