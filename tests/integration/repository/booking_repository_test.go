//go:build integration

package repository_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/Arvvvii/CampusSpace-Backend/app/model"
	"github.com/Arvvvii/CampusSpace-Backend/app/repository"
)

type bookingTestContext struct {
	db          *sql.DB
	bookingRepo repository.BookingRepository
	roomRepo    repository.RoomRepository
	userRepo    repository.UserRepository
}

func setupBookingTestDB(t *testing.T) *bookingTestContext {
	t.Helper()

	db := openSafeTestDB(t)

	return &bookingTestContext{
		db:          db,
		bookingRepo: repository.NewBookingRepository(db),
		roomRepo:    repository.NewRoomRepository(db),
		userRepo:    repository.NewUserRepository(db),
	}
}

func createTestUserWithActiveHelper(t *testing.T, tc *bookingTestContext, role string, isActive bool) *model.User {
	t.Helper()
	ctx := context.Background()

	user := &model.User{
		Name:         "User Test " + role,
		Email:        fmt.Sprintf("user_%s_%d@test.campus.ac.id", role, time.Now().UnixNano()),
		PasswordHash: "hashpassword",
		Role:         role,
		IsActive:     isActive,
	}

	err := tc.userRepo.Create(ctx, user)
	if err != nil {
		t.Fatalf("Gagal membuat user uji: %v", err)
	}

	t.Cleanup(func() {
		if user.ID > 0 {
			_, _ = tc.db.Exec("DELETE FROM users WHERE id = $1", user.ID)
		}
	})

	return user
}

func createTestUserHelper(t *testing.T, tc *bookingTestContext, role string) *model.User {
	t.Helper()
	return createTestUserWithActiveHelper(t, tc, role, true)
}

func createTestRoomHelper(t *testing.T, tc *bookingTestContext, isActive bool) *model.Room {
	t.Helper()
	ctx := context.Background()

	room := &model.Room{
		Code:     fmt.Sprintf("RM-%d", time.Now().UnixNano()),
		Name:     "Ruang Uji Booking",
		Building: "Gedung Uji Lt. 2",
		Capacity: 50,
		IsActive: isActive,
	}

	err := tc.roomRepo.Create(ctx, room)
	if err != nil {
		t.Fatalf("Gagal membuat ruangan uji: %v", err)
	}

	t.Cleanup(func() {
		if room.ID > 0 {
			_, _ = tc.db.Exec("DELETE FROM rooms WHERE id = $1", room.ID)
		}
	})

	return room
}

func newInitialLog(actorID int64) *model.BookingLog {
	return &model.BookingLog{
		ActorID:  actorID,
		ToStatus: "pending",
	}
}

func newStatusLog(actorID int64, note *string) *model.BookingLog {
	return &model.BookingLog{
		ActorID: actorID,
		Note:    note,
	}
}

// 1. Uji CreateWithLock berhasil dan menghasilkan initial booking log serta CreatedAt/UpdatedAt
func TestBookingRepository_CreateWithLock(t *testing.T) {
	tc := setupBookingTestDB(t)
	ctx := context.Background()

	user := createTestUserHelper(t, tc, "student")
	room := createTestRoomHelper(t, tc, true)

	startTime := time.Now().Add(24 * time.Hour).Truncate(time.Second)
	endTime := startTime.Add(2 * time.Hour)

	booking := &model.Booking{
		UserID:    user.ID,
		RoomID:    room.ID,
		Purpose:   "Kegiatan Uji CreateWithLock",
		StartTime: startTime,
		EndTime:   endTime,
		Status:    "pending",
	}

	initialLog := newInitialLog(user.ID)

	err := tc.bookingRepo.CreateWithLock(ctx, booking, initialLog)
	if err != nil {
		t.Fatalf("CreateWithLock gagal: %v", err)
	}

	t.Cleanup(func() {
		if booking.ID > 0 {
			_, _ = tc.db.Exec("DELETE FROM booking_logs WHERE booking_id = $1", booking.ID)
			_, _ = tc.db.Exec("DELETE FROM bookings WHERE id = $1", booking.ID)
		}
	})

	if booking.ID <= 0 {
		t.Errorf("ID booking harus > 0, didapat: %d", booking.ID)
	}
	if booking.CreatedAt.IsZero() {
		t.Error("CreatedAt tidak boleh zero time")
	}
	if booking.UpdatedAt.IsZero() {
		t.Error("UpdatedAt tidak boleh zero time")
	}
	if initialLog.ID <= 0 {
		t.Errorf("ID initial log harus > 0, didapat: %d", initialLog.ID)
	}
	if initialLog.BookingID != booking.ID {
		t.Errorf("BookingID pada initial log harus %d, didapat %d", booking.ID, initialLog.BookingID)
	}
	if initialLog.ToStatus != "pending" {
		t.Errorf("ToStatus pada initial log harus 'pending', didapat %q", initialLog.ToStatus)
	}
	if initialLog.FromStatus != nil {
		t.Errorf("FromStatus pada initial log harus nil, didapat %v", initialLog.FromStatus)
	}
}

// 2. Uji GetByID berhasil (termasuk UpdatedAt) dan penanganan Not Found
func TestBookingRepository_GetByID(t *testing.T) {
	tc := setupBookingTestDB(t)
	ctx := context.Background()

	user := createTestUserHelper(t, tc, "student")
	room := createTestRoomHelper(t, tc, true)

	startTime := time.Now().Add(48 * time.Hour).Truncate(time.Second)
	endTime := startTime.Add(3 * time.Hour)

	booking := &model.Booking{
		UserID:    user.ID,
		RoomID:    room.ID,
		Purpose:   "Uji GetByID",
		StartTime: startTime,
		EndTime:   endTime,
		Status:    "pending",
	}

	err := tc.bookingRepo.CreateWithLock(ctx, booking, newInitialLog(user.ID))
	if err != nil {
		t.Fatalf("CreateWithLock gagal: %v", err)
	}

	t.Cleanup(func() {
		if booking.ID > 0 {
			_, _ = tc.db.Exec("DELETE FROM booking_logs WHERE booking_id = $1", booking.ID)
			_, _ = tc.db.Exec("DELETE FROM bookings WHERE id = $1", booking.ID)
		}
	})

	found, err := tc.bookingRepo.GetByID(ctx, booking.ID)
	if err != nil {
		t.Fatalf("GetByID gagal: %v", err)
	}

	if found.ID != booking.ID {
		t.Errorf("ID tidak cocok: ekspektasi %d, didapat %d", booking.ID, found.ID)
	}
	if found.Purpose != booking.Purpose {
		t.Errorf("Purpose tidak cocok: ekspektasi %q, didapat %q", booking.Purpose, found.Purpose)
	}
	if found.UpdatedAt.IsZero() {
		t.Error("UpdatedAt hasil GetByID tidak boleh zero time")
	}

	// Uji NotFound
	nonExistent, err := tc.bookingRepo.GetByID(ctx, 99999999)
	if !errors.Is(err, repository.ErrBookingNotFound) {
		t.Fatalf("Ekspektasi ErrBookingNotFound, didapat: %v", err)
	}
	if nonExistent != nil {
		t.Fatalf("Ekspektasi nil saat not found, didapat: %+v", nonExistent)
	}
}

// 3. Uji GetAll, GetByUserID, dan GetByRoomID
func TestBookingRepository_ListQueries(t *testing.T) {
	tc := setupBookingTestDB(t)
	ctx := context.Background()

	user1 := createTestUserHelper(t, tc, "student")
	user2 := createTestUserHelper(t, tc, "student")
	room := createTestRoomHelper(t, tc, true)

	start1 := time.Now().Add(72 * time.Hour).Truncate(time.Second)
	end1 := start1.Add(2 * time.Hour)

	start2 := end1.Add(1 * time.Hour)
	end2 := start2.Add(2 * time.Hour)

	b1 := &model.Booking{
		UserID:    user1.ID,
		RoomID:    room.ID,
		Purpose:   "Booking User 1",
		StartTime: start1,
		EndTime:   end1,
		Status:    "pending",
	}
	b2 := &model.Booking{
		UserID:    user2.ID,
		RoomID:    room.ID,
		Purpose:   "Booking User 2",
		StartTime: start2,
		EndTime:   end2,
		Status:    "pending",
	}

	if err := tc.bookingRepo.CreateWithLock(ctx, b1, newInitialLog(user1.ID)); err != nil {
		t.Fatalf("Create b1 gagal: %v", err)
	}
	if err := tc.bookingRepo.CreateWithLock(ctx, b2, newInitialLog(user2.ID)); err != nil {
		t.Fatalf("Create b2 gagal: %v", err)
	}

	t.Cleanup(func() {
		_, _ = tc.db.Exec("DELETE FROM booking_logs WHERE booking_id IN ($1, $2)", b1.ID, b2.ID)
		_, _ = tc.db.Exec("DELETE FROM bookings WHERE id IN ($1, $2)", b1.ID, b2.ID)
	})

	// GetAll
	all, err := tc.bookingRepo.GetAll(ctx)
	if err != nil {
		t.Fatalf("GetAll gagal: %v", err)
	}
	if len(all) < 2 {
		t.Errorf("GetAll harus mengembalikan minimal 2 booking, didapat: %d", len(all))
	}

	// GetByUserID
	user1Bookings, err := tc.bookingRepo.GetByUserID(ctx, user1.ID)
	if err != nil {
		t.Fatalf("GetByUserID gagal: %v", err)
	}
	if len(user1Bookings) != 1 || user1Bookings[0].ID != b1.ID {
		t.Errorf("GetByUserID tidak mengembalikan booking milik user1")
	}

	// GetByRoomID
	roomBookings, err := tc.bookingRepo.GetByRoomID(ctx, room.ID)
	if err != nil {
		t.Fatalf("GetByRoomID gagal: %v", err)
	}
	if len(roomBookings) != 2 {
		t.Errorf("GetByRoomID harus mengembalikan 2 booking, didapat: %d", len(roomBookings))
	}
}

// 4. Uji CheckAvailability — slot tersedia dan tidak tersedia
func TestBookingRepository_CheckAvailability(t *testing.T) {
	tc := setupBookingTestDB(t)
	ctx := context.Background()

	user := createTestUserHelper(t, tc, "student")
	room := createTestRoomHelper(t, tc, true)

	start := time.Now().Add(100 * time.Hour).Truncate(time.Second)
	end := start.Add(2 * time.Hour)

	// Sebelum booking dibuat, slot harus tersedia
	avail, err := tc.bookingRepo.CheckAvailability(ctx, room.ID, start, end)
	if err != nil {
		t.Fatalf("CheckAvailability gagal: %v", err)
	}
	if !avail {
		t.Error("Ekspektasi slot tersedia sebelum booking dibuat")
	}

	// Buat booking pada slot tersebut
	booking := &model.Booking{
		UserID:    user.ID,
		RoomID:    room.ID,
		Purpose:   "Uji Availability",
		StartTime: start,
		EndTime:   end,
		Status:    "pending",
	}
	if err := tc.bookingRepo.CreateWithLock(ctx, booking, newInitialLog(user.ID)); err != nil {
		t.Fatalf("Create booking gagal: %v", err)
	}

	t.Cleanup(func() {
		if booking.ID > 0 {
			_, _ = tc.db.Exec("DELETE FROM booking_logs WHERE booking_id = $1", booking.ID)
			_, _ = tc.db.Exec("DELETE FROM bookings WHERE id = $1", booking.ID)
		}
	})

	// Setelah booking pending dibuat, slot harus menjadi tidak tersedia
	avail, err = tc.bookingRepo.CheckAvailability(ctx, room.ID, start, end)
	if err != nil {
		t.Fatalf("CheckAvailability kedua gagal: %v", err)
	}
	if avail {
		t.Error("Ekspektasi slot tidak tersedia setelah booking pending tersimpan")
	}

	// Pengecualian ID sendiri (misal saat validasi update) harus mengembalikan true
	avail, err = tc.bookingRepo.CheckAvailability(ctx, room.ID, start, end, booking.ID)
	if err != nil {
		t.Fatalf("CheckAvailability dengan exclude ID gagal: %v", err)
	}
	if !avail {
		t.Error("Ekspektasi slot tersedia jika mengecualikan ID booking sendiri")
	}
}

// 5. Uji Batas Waktu Bersinggungan (Adjacent Slots) — 09:00-10:00 dan 10:00-11:00 diperbolehkan
func TestBookingRepository_AdjacentSlotsAllowed(t *testing.T) {
	tc := setupBookingTestDB(t)
	ctx := context.Background()

	user := createTestUserHelper(t, tc, "student")
	approver := createTestUserHelper(t, tc, "approver")
	room := createTestRoomHelper(t, tc, true)

	t1 := time.Now().Add(120 * time.Hour).Truncate(time.Second)
	t2 := t1.Add(1 * time.Hour) // t1 - t2 (09:00 - 10:00)
	t3 := t2.Add(1 * time.Hour) // t2 - t3 (10:00 - 11:00)

	b1 := &model.Booking{
		UserID:    user.ID,
		RoomID:    room.ID,
		Purpose:   "Slot Pertama",
		StartTime: t1,
		EndTime:   t2,
		Status:    "pending",
	}
	if err := tc.bookingRepo.CreateWithLock(ctx, b1, newInitialLog(user.ID)); err != nil {
		t.Fatalf("Booking slot pertama gagal: %v", err)
	}
	if err := tc.bookingRepo.UpdateStatus(ctx, b1.ID, "approved", newStatusLog(approver.ID, nil)); err != nil {
		t.Fatalf("Approve slot pertama gagal: %v", err)
	}

	b2 := &model.Booking{
		UserID:    user.ID,
		RoomID:    room.ID,
		Purpose:   "Slot Kedua Bersinggungan",
		StartTime: t2, // Mulai tepat saat slot pertama selesai
		EndTime:   t3,
		Status:    "pending",
	}

	err := tc.bookingRepo.CreateWithLock(ctx, b2, newInitialLog(user.ID))
	if err != nil {
		t.Fatalf("Slot bersinggungan seharusnya diizinkan, tetapi ditolak: %v", err)
	}

	t.Cleanup(func() {
		_, _ = tc.db.Exec("DELETE FROM booking_logs WHERE booking_id IN ($1, $2)", b1.ID, b2.ID)
		_, _ = tc.db.Exec("DELETE FROM bookings WHERE id IN ($1, $2)", b1.ID, b2.ID)
	})
}

// 6. Uji Overlap Ditolak — ErrBookingConflict
func TestBookingRepository_OverlapConflict(t *testing.T) {
	tc := setupBookingTestDB(t)
	ctx := context.Background()

	user := createTestUserHelper(t, tc, "student")
	room := createTestRoomHelper(t, tc, true)

	t1 := time.Now().Add(140 * time.Hour).Truncate(time.Second)
	t2 := t1.Add(2 * time.Hour) // 10:00 - 12:00

	b1 := &model.Booking{
		UserID:    user.ID,
		RoomID:    room.ID,
		Purpose:   "Booking Pertama",
		StartTime: t1,
		EndTime:   t2,
		Status:    "pending",
	}
	if err := tc.bookingRepo.CreateWithLock(ctx, b1, newInitialLog(user.ID)); err != nil {
		t.Fatalf("Create b1 gagal: %v", err)
	}

	t.Cleanup(func() {
		if b1.ID > 0 {
			_, _ = tc.db.Exec("DELETE FROM booking_logs WHERE booking_id = $1", b1.ID)
			_, _ = tc.db.Exec("DELETE FROM bookings WHERE id = $1", b1.ID)
		}
	})

	// Coba buat booking yang bertabrakan di tengah: t1 + 30m s/d t2 + 30m
	bOverlap := &model.Booking{
		UserID:    user.ID,
		RoomID:    room.ID,
		Purpose:   "Booking Tabrakan",
		StartTime: t1.Add(30 * time.Minute),
		EndTime:   t2.Add(30 * time.Minute),
		Status:    "pending",
	}

	err := tc.bookingRepo.CreateWithLock(ctx, bOverlap, newInitialLog(user.ID))
	if !errors.Is(err, repository.ErrBookingConflict) {
		t.Fatalf("Ekspektasi ErrBookingConflict, didapat: %v", err)
	}
}

// 7. Uji Ruangan Non-Aktif Ditolak — ErrRoomNotActive
func TestBookingRepository_InactiveRoomRejected(t *testing.T) {
	tc := setupBookingTestDB(t)
	ctx := context.Background()

	user := createTestUserHelper(t, tc, "student")
	inactiveRoom := createTestRoomHelper(t, tc, false) // is_active = FALSE

	start := time.Now().Add(160 * time.Hour).Truncate(time.Second)
	end := start.Add(2 * time.Hour)

	booking := &model.Booking{
		UserID:    user.ID,
		RoomID:    inactiveRoom.ID,
		Purpose:   "Coba Booking Ruang Nonaktif",
		StartTime: start,
		EndTime:   end,
		Status:    "pending",
	}

	err := tc.bookingRepo.CreateWithLock(ctx, booking, newInitialLog(user.ID))
	if !errors.Is(err, repository.ErrRoomNotActive) {
		t.Fatalf("Ekspektasi ErrRoomNotActive, didapat: %v", err)
	}
}

// 8. Uji UpdateStatus Sah: pending -> approved, pending -> rejected, pending -> cancelled
func TestBookingRepository_UpdateStatus_PendingTransitions(t *testing.T) {
	tc := setupBookingTestDB(t)
	ctx := context.Background()

	approver := createTestUserHelper(t, tc, "approver")
	student := createTestUserHelper(t, tc, "student")
	room := createTestRoomHelper(t, tc, true)

	transitions := []string{"approved", "rejected", "cancelled"}

	for i, targetStatus := range transitions {
		t.Run("pending_to_"+targetStatus, func(t *testing.T) {
			start := time.Now().Add(time.Duration(180+i*10) * time.Hour).Truncate(time.Second)
			end := start.Add(2 * time.Hour)

			booking := &model.Booking{
				UserID:    student.ID,
				RoomID:    room.ID,
				Purpose:   "Uji transisi " + targetStatus,
				StartTime: start,
				EndTime:   end,
				Status:    "pending",
			}
			if err := tc.bookingRepo.CreateWithLock(ctx, booking, newInitialLog(student.ID)); err != nil {
				t.Fatalf("Create booking gagal: %v", err)
			}

			t.Cleanup(func() {
				_, _ = tc.db.Exec("DELETE FROM booking_logs WHERE booking_id = $1", booking.ID)
				_, _ = tc.db.Exec("DELETE FROM bookings WHERE id = $1", booking.ID)
			})

			note := "Catatan untuk " + targetStatus
			actorID := approver.ID
			if targetStatus == "cancelled" {
				actorID = student.ID
			}
			logEntry := newStatusLog(actorID, &note)

			err := tc.bookingRepo.UpdateStatus(ctx, booking.ID, targetStatus, logEntry)
			if err != nil {
				t.Fatalf("UpdateStatus ke %q gagal: %v", targetStatus, err)
			}

			// Verifikasi status booking diperbarui
			updated, err := tc.bookingRepo.GetByID(ctx, booking.ID)
			if err != nil {
				t.Fatalf("GetByID gagal: %v", err)
			}
			if updated.Status != targetStatus {
				t.Errorf("Status aktual %q tidak cocok dengan ekspektasi %q", updated.Status, targetStatus)
			}
		})
	}
}

// 9. Uji UpdateStatus: approved -> cancelled diperbolehkan
func TestBookingRepository_UpdateStatus_ApprovedToCancelled(t *testing.T) {
	tc := setupBookingTestDB(t)
	ctx := context.Background()

	approver := createTestUserHelper(t, tc, "approver")
	student := createTestUserHelper(t, tc, "student")
	room := createTestRoomHelper(t, tc, true)

	start := time.Now().Add(220 * time.Hour).Truncate(time.Second)
	end := start.Add(2 * time.Hour)

	booking := &model.Booking{
		UserID:    student.ID,
		RoomID:    room.ID,
		Purpose:   "Uji approved to cancelled",
		StartTime: start,
		EndTime:   end,
		Status:    "pending",
	}
	if err := tc.bookingRepo.CreateWithLock(ctx, booking, newInitialLog(student.ID)); err != nil {
		t.Fatalf("Create booking gagal: %v", err)
	}

	t.Cleanup(func() {
		_, _ = tc.db.Exec("DELETE FROM booking_logs WHERE booking_id = $1", booking.ID)
		_, _ = tc.db.Exec("DELETE FROM bookings WHERE id = $1", booking.ID)
	})

	// Ubah pending -> approved
	approveNote := "Disetujui oleh approver"
	if err := tc.bookingRepo.UpdateStatus(ctx, booking.ID, "approved", newStatusLog(approver.ID, &approveNote)); err != nil {
		t.Fatalf("Approve booking gagal: %v", err)
	}

	// Ubah approved -> cancelled
	cancelNote := "Dibatalkan oleh mahasiswa"
	err := tc.bookingRepo.UpdateStatus(ctx, booking.ID, "cancelled", newStatusLog(student.ID, &cancelNote))
	if err != nil {
		t.Fatalf("approved to cancelled seharusnya diizinkan, tetapi gagal: %v", err)
	}

	updated, _ := tc.bookingRepo.GetByID(ctx, booking.ID)
	if updated.Status != "cancelled" {
		t.Errorf("Ekspektasi status 'cancelled', didapat: %q", updated.Status)
	}
}

// 10. Uji Transisi Status Ilegal Ditolak — ErrInvalidStatusTransition
func TestBookingRepository_UpdateStatus_InvalidTransitions(t *testing.T) {
	tc := setupBookingTestDB(t)
	ctx := context.Background()

	student := createTestUserHelper(t, tc, "student")
	approver := createTestUserHelper(t, tc, "approver")
	room := createTestRoomHelper(t, tc, true)

	start := time.Now().Add(240 * time.Hour).Truncate(time.Second)
	end := start.Add(2 * time.Hour)

	booking := &model.Booking{
		UserID:    student.ID,
		RoomID:    room.ID,
		Purpose:   "Uji invalid transitions",
		StartTime: start,
		EndTime:   end,
		Status:    "pending",
	}
	if err := tc.bookingRepo.CreateWithLock(ctx, booking, newInitialLog(student.ID)); err != nil {
		t.Fatalf("Create booking gagal: %v", err)
	}

	t.Cleanup(func() {
		_, _ = tc.db.Exec("DELETE FROM booking_logs WHERE booking_id = $1", booking.ID)
		_, _ = tc.db.Exec("DELETE FROM bookings WHERE id = $1", booking.ID)
	})

	// 10a. pending -> pending (status sama ditolak)
	err := tc.bookingRepo.UpdateStatus(ctx, booking.ID, "pending", newStatusLog(student.ID, nil))
	if !errors.Is(err, repository.ErrInvalidStatusTransition) {
		t.Errorf("Ekspektasi ErrInvalidStatusTransition untuk pending->pending, didapat: %v", err)
	}

	// 10b. pending -> target status tidak valid (misal: "completed")
	err = tc.bookingRepo.UpdateStatus(ctx, booking.ID, "completed", newStatusLog(approver.ID, nil))
	if !errors.Is(err, repository.ErrInvalidStatusTransition) {
		t.Errorf("Ekspektasi ErrInvalidStatusTransition untuk pending->completed, didapat: %v", err)
	}

	// Ubah ke approved
	if err := tc.bookingRepo.UpdateStatus(ctx, booking.ID, "approved", newStatusLog(approver.ID, nil)); err != nil {
		t.Fatalf("Approve gagal: %v", err)
	}

	// 10c. approved -> approved (status sama ditolak)
	err = tc.bookingRepo.UpdateStatus(ctx, booking.ID, "approved", newStatusLog(approver.ID, nil))
	if !errors.Is(err, repository.ErrInvalidStatusTransition) {
		t.Errorf("Ekspektasi ErrInvalidStatusTransition untuk approved->approved, didapat: %v", err)
	}

	// 10d. approved -> rejected (dilarang)
	err = tc.bookingRepo.UpdateStatus(ctx, booking.ID, "rejected", newStatusLog(approver.ID, nil))
	if !errors.Is(err, repository.ErrInvalidStatusTransition) {
		t.Errorf("Ekspektasi ErrInvalidStatusTransition untuk approved->rejected, didapat: %v", err)
	}

	// 10e. approved -> pending (dilarang)
	err = tc.bookingRepo.UpdateStatus(ctx, booking.ID, "pending", newStatusLog(approver.ID, nil))
	if !errors.Is(err, repository.ErrInvalidStatusTransition) {
		t.Errorf("Ekspektasi ErrInvalidStatusTransition untuk approved->pending, didapat: %v", err)
	}
}

// 11. Uji Status Terminal Tidak Dapat Diaktifkan Kembali (rejected / cancelled -> anything)
func TestBookingRepository_TerminalStatesImmutable(t *testing.T) {
	tc := setupBookingTestDB(t)
	ctx := context.Background()

	student := createTestUserHelper(t, tc, "student")
	approver := createTestUserHelper(t, tc, "approver")
	room := createTestRoomHelper(t, tc, true)

	// Kasus Rejected
	start1 := time.Now().Add(260 * time.Hour).Truncate(time.Second)
	end1 := start1.Add(2 * time.Hour)

	bRejected := &model.Booking{
		UserID:    student.ID,
		RoomID:    room.ID,
		Purpose:   "Booking Rejected",
		StartTime: start1,
		EndTime:   end1,
		Status:    "pending",
	}
	if err := tc.bookingRepo.CreateWithLock(ctx, bRejected, newInitialLog(student.ID)); err != nil {
		t.Fatalf("Create bRejected gagal: %v", err)
	}
	if err := tc.bookingRepo.UpdateStatus(ctx, bRejected.ID, "rejected", newStatusLog(approver.ID, nil)); err != nil {
		t.Fatalf("Reject gagal: %v", err)
	}

	t.Cleanup(func() {
		_, _ = tc.db.Exec("DELETE FROM booking_logs WHERE booking_id = $1", bRejected.ID)
		_, _ = tc.db.Exec("DELETE FROM bookings WHERE id = $1", bRejected.ID)
	})

	// Coba ubah rejected -> approved
	err := tc.bookingRepo.UpdateStatus(ctx, bRejected.ID, "approved", newStatusLog(approver.ID, nil))
	if !errors.Is(err, repository.ErrInvalidStatusTransition) {
		t.Errorf("Ekspektasi ErrInvalidStatusTransition saat rejected->approved, didapat: %v", err)
	}

	// Coba ubah rejected -> pending
	err = tc.bookingRepo.UpdateStatus(ctx, bRejected.ID, "pending", newStatusLog(approver.ID, nil))
	if !errors.Is(err, repository.ErrInvalidStatusTransition) {
		t.Errorf("Ekspektasi ErrInvalidStatusTransition saat rejected->pending, didapat: %v", err)
	}

	// Kasus Cancelled
	start2 := end1.Add(2 * time.Hour)
	end2 := start2.Add(2 * time.Hour)

	bCancelled := &model.Booking{
		UserID:    student.ID,
		RoomID:    room.ID,
		Purpose:   "Booking Cancelled",
		StartTime: start2,
		EndTime:   end2,
		Status:    "pending",
	}
	if err := tc.bookingRepo.CreateWithLock(ctx, bCancelled, newInitialLog(student.ID)); err != nil {
		t.Fatalf("Create bCancelled gagal: %v", err)
	}
	if err := tc.bookingRepo.UpdateStatus(ctx, bCancelled.ID, "cancelled", newStatusLog(student.ID, nil)); err != nil {
		t.Fatalf("Cancel gagal: %v", err)
	}

	t.Cleanup(func() {
		_, _ = tc.db.Exec("DELETE FROM booking_logs WHERE booking_id = $1", bCancelled.ID)
		_, _ = tc.db.Exec("DELETE FROM bookings WHERE id = $1", bCancelled.ID)
	})

	// Coba ubah cancelled -> approved
	err = tc.bookingRepo.UpdateStatus(ctx, bCancelled.ID, "approved", newStatusLog(approver.ID, nil))
	if !errors.Is(err, repository.ErrInvalidStatusTransition) {
		t.Errorf("Ekspektasi ErrInvalidStatusTransition saat cancelled->approved, didapat: %v", err)
	}
}

// 12. Uji GetLogsByBookingID — riwayat audit kronologis dan NotFound untuk booking tidak terdaftar
func TestBookingRepository_GetLogsByBookingID(t *testing.T) {
	tc := setupBookingTestDB(t)
	ctx := context.Background()

	student := createTestUserHelper(t, tc, "student")
	approver := createTestUserHelper(t, tc, "approver")
	room := createTestRoomHelper(t, tc, true)

	start := time.Now().Add(280 * time.Hour).Truncate(time.Second)
	end := start.Add(2 * time.Hour)

	booking := &model.Booking{
		UserID:    student.ID,
		RoomID:    room.ID,
		Purpose:   "Uji Kronologi Log",
		StartTime: start,
		EndTime:   end,
		Status:    "pending",
	}

	if err := tc.bookingRepo.CreateWithLock(ctx, booking, newInitialLog(student.ID)); err != nil {
		t.Fatalf("Create booking gagal: %v", err)
	}

	t.Cleanup(func() {
		_, _ = tc.db.Exec("DELETE FROM booking_logs WHERE booking_id = $1", booking.ID)
		_, _ = tc.db.Exec("DELETE FROM bookings WHERE id = $1", booking.ID)
	})

	// Transisi 1: pending -> approved
	noteApprove := "Disetujui untuk kegiatan akademik"
	if err := tc.bookingRepo.UpdateStatus(ctx, booking.ID, "approved", newStatusLog(approver.ID, &noteApprove)); err != nil {
		t.Fatalf("Approve gagal: %v", err)
	}

	// Transisi 2: approved -> cancelled
	noteCancel := "Dibatalkan mendadak"
	if err := tc.bookingRepo.UpdateStatus(ctx, booking.ID, "cancelled", newStatusLog(student.ID, &noteCancel)); err != nil {
		t.Fatalf("Cancel gagal: %v", err)
	}

	logs, err := tc.bookingRepo.GetLogsByBookingID(ctx, booking.ID)
	if err != nil {
		t.Fatalf("GetLogsByBookingID gagal: %v", err)
	}

	if len(logs) != 3 {
		t.Fatalf("Ekspektasi 3 entri audit log, didapat: %d", len(logs))
	}

	// Verifikasi urutan log 1: initial pending
	if logs[0].ToStatus != "pending" || logs[0].FromStatus != nil {
		t.Errorf("Log 0 tidak valid: from=%v, to=%s", logs[0].FromStatus, logs[0].ToStatus)
	}

	// Verifikasi urutan log 2: pending -> approved
	if logs[1].ToStatus != "approved" || logs[1].FromStatus == nil || *logs[1].FromStatus != "pending" {
		t.Errorf("Log 1 tidak valid: from=%v, to=%s", logs[1].FromStatus, logs[1].ToStatus)
	}

	// Verifikasi urutan log 3: approved -> cancelled
	if logs[2].ToStatus != "cancelled" || logs[2].FromStatus == nil || *logs[2].FromStatus != "approved" {
		t.Errorf("Log 2 tidak valid: from=%v, to=%s", logs[2].FromStatus, logs[2].ToStatus)
	}

	// Verifikasi NotFound untuk booking ID yang tidak ada
	nonExistentLogs, err := tc.bookingRepo.GetLogsByBookingID(ctx, 999999999)
	if !errors.Is(err, repository.ErrBookingNotFound) {
		t.Fatalf("Ekspektasi ErrBookingNotFound, didapat: %v", err)
	}
	if nonExistentLogs != nil {
		t.Errorf("Ekspektasi nil saat booking tidak ditemukan, didapat: %+v", nonExistentLogs)
	}
}

// 13. Uji Concurrency CreateWithLock — dua goroutine mencoba memesan jadwal yang sama persis
func TestBookingRepository_Concurrency_DoubleBookingPrevention(t *testing.T) {
	tc := setupBookingTestDB(t)
	ctx := context.Background()

	user1 := createTestUserHelper(t, tc, "student")
	user2 := createTestUserHelper(t, tc, "student")
	room := createTestRoomHelper(t, tc, true)

	start := time.Now().Add(300 * time.Hour).Truncate(time.Second)
	end := start.Add(2 * time.Hour)

	var wg sync.WaitGroup
	var successCount int32
	var conflictCount int32
	var mu sync.Mutex

	var createdBookingIDs []int64

	runBooking := func(user *model.User) {
		defer wg.Done()

		b := &model.Booking{
			UserID:    user.ID,
			RoomID:    room.ID,
			Purpose:   "Booking Concurrent",
			StartTime: start,
			EndTime:   end,
			Status:    "pending",
		}

		err := tc.bookingRepo.CreateWithLock(ctx, b, newInitialLog(user.ID))
		mu.Lock()
		defer mu.Unlock()

		if err == nil {
			successCount++
			createdBookingIDs = append(createdBookingIDs, b.ID)
		} else if errors.Is(err, repository.ErrBookingConflict) {
			conflictCount++
		}
	}

	wg.Add(2)
	go runBooking(user1)
	go runBooking(user2)
	wg.Wait()

	t.Cleanup(func() {
		for _, id := range createdBookingIDs {
			_, _ = tc.db.Exec("DELETE FROM booking_logs WHERE booking_id = $1", id)
			_, _ = tc.db.Exec("DELETE FROM bookings WHERE id = $1", id)
		}
	})

	if successCount != 1 {
		t.Errorf("Ekspektasi tepat 1 booking yang berhasil, didapat: %d", successCount)
	}
	if conflictCount != 1 {
		t.Errorf("Ekspektasi tepat 1 booking ditolak konflik, didapat: %d", conflictCount)
	}
}

// 14. Uji Concurrency UpdateStatus — verifikasi status asal yang diharapkan (optimistic check)
func TestBookingRepository_UpdateStatus_ExpectedFromStatus(t *testing.T) {
	tc := setupBookingTestDB(t)
	ctx := context.Background()

	student := createTestUserHelper(t, tc, "student")
	approver := createTestUserHelper(t, tc, "approver")
	room := createTestRoomHelper(t, tc, true)

	start := time.Now().Add(320 * time.Hour).Truncate(time.Second)
	end := start.Add(2 * time.Hour)

	booking := &model.Booking{
		UserID:    student.ID,
		RoomID:    room.ID,
		Purpose:   "Uji Expected FromStatus",
		StartTime: start,
		EndTime:   end,
		Status:    "pending",
	}
	if err := tc.bookingRepo.CreateWithLock(ctx, booking, newInitialLog(student.ID)); err != nil {
		t.Fatalf("Create booking gagal: %v", err)
	}

	t.Cleanup(func() {
		_, _ = tc.db.Exec("DELETE FROM booking_logs WHERE booking_id = $1", booking.ID)
		_, _ = tc.db.Exec("DELETE FROM bookings WHERE id = $1", booking.ID)
	})

	// Transaksi lain mendahului membatalkan booking (status menjadi 'cancelled')
	if err := tc.bookingRepo.UpdateStatus(ctx, booking.ID, "cancelled", newStatusLog(student.ID, nil)); err != nil {
		t.Fatalf("Cancel pendahulu gagal: %v", err)
	}

	// Approver mencoba approve dengan menyertakan ekspektasi FromStatus = 'pending'
	expectedFrom := "pending"
	logApprover := &model.BookingLog{
		ActorID:    approver.ID,
		FromStatus: &expectedFrom,
	}

	err := tc.bookingRepo.UpdateStatus(ctx, booking.ID, "approved", logApprover)
	if !errors.Is(err, repository.ErrInvalidStatusTransition) {
		t.Fatalf("Ekspektasi ErrInvalidStatusTransition saat status aktual di DB telah berubah, didapat: %v", err)
	}
}

// 15. Uji Rollback Atomik Transaksi (CreateWithLock & UpdateStatus)
func TestBookingRepository_AtomicRollback(t *testing.T) {
	tc := setupBookingTestDB(t)
	ctx := context.Background()

	user := createTestUserHelper(t, tc, "student")
	room := createTestRoomHelper(t, tc, true)

	start := time.Now().Add(340 * time.Hour).Truncate(time.Second)
	end := start.Add(2 * time.Hour)

	// Skenario A: CreateWithLock rollback saat insert initial log gagal (FK actor_id tidak ada)
	booking := &model.Booking{
		UserID:    user.ID,
		RoomID:    room.ID,
		Purpose:   "Uji Rollback",
		StartTime: start,
		EndTime:   end,
		Status:    "pending",
	}

	invalidLog := &model.BookingLog{
		ActorID:  99999999, // User actor tidak terdaftar -> FK violation 23503 di DB
		ToStatus: "pending",
	}

	err := tc.bookingRepo.CreateWithLock(ctx, booking, invalidLog)
	if err == nil {
		t.Fatal("Ekspektasi error FK violation pada insert initial log, tetapi sukses")
	}

	// Pastikan row booking TIDAK pernah tersimpan karena transaksi di-rollback secara atomik
	var count int
	_ = tc.db.QueryRowContext(ctx, "SELECT count(*) FROM bookings WHERE room_id = $1 AND start_time = $2",
		room.ID, start).Scan(&count)

	if count != 0 {
		t.Errorf("Ekspektasi row booking di-rollback (count = 0), didapat: %d", count)
	}

	// Skenario B: UpdateStatus rollback saat insert log audit gagal (FK actor_id tidak ada)
	validBooking := &model.Booking{
		UserID:    user.ID,
		RoomID:    room.ID,
		Purpose:   "Uji Rollback UpdateStatus",
		StartTime: start,
		EndTime:   end,
		Status:    "pending",
	}
	if err := tc.bookingRepo.CreateWithLock(ctx, validBooking, newInitialLog(user.ID)); err != nil {
		t.Fatalf("Create validBooking gagal: %v", err)
	}
	t.Cleanup(func() {
		_, _ = tc.db.Exec("DELETE FROM booking_logs WHERE booking_id = $1", validBooking.ID)
		_, _ = tc.db.Exec("DELETE FROM bookings WHERE id = $1", validBooking.ID)
	})

	err = tc.bookingRepo.UpdateStatus(ctx, validBooking.ID, "approved", newStatusLog(99999999, nil))
	if err == nil {
		t.Fatal("Ekspektasi error FK violation pada UpdateStatus, tetapi sukses")
	}

	afterRollback, err := tc.bookingRepo.GetByID(ctx, validBooking.ID)
	if err != nil {
		t.Fatalf("GetByID gagal: %v", err)
	}
	if afterRollback.Status != "pending" {
		t.Errorf("Status harus tetap 'pending' setelah rollback, didapat: %q", afterRollback.Status)
	}
}

// 16. Uji User Nonaktif Ditolak di Repository — ErrUserNotActive
func TestBookingRepository_InactiveUser(t *testing.T) {
	tc := setupBookingTestDB(t)
	ctx := context.Background()

	inactiveStudent := createTestUserWithActiveHelper(t, tc, "student", false)
	room := createTestRoomHelper(t, tc, true)

	start := time.Now().Add(360 * time.Hour).Truncate(time.Second)
	end := start.Add(2 * time.Hour)

	booking := &model.Booking{
		UserID:    inactiveStudent.ID,
		RoomID:    room.ID,
		Purpose:   "Booking oleh user nonaktif",
		StartTime: start,
		EndTime:   end,
		Status:    "pending",
	}

	err := tc.bookingRepo.CreateWithLock(ctx, booking, newInitialLog(inactiveStudent.ID))
	if !errors.Is(err, repository.ErrUserNotActive) {
		t.Fatalf("Ekspektasi ErrUserNotActive, didapat: %v", err)
	}
}

// 17. Uji Guard CreateWithLock dan UpdateStatus — nil log, status awal ilegal, role non-student, dan data invalid
func TestBookingRepository_CreateWithLock_Guards(t *testing.T) {
	tc := setupBookingTestDB(t)
	ctx := context.Background()

	student := createTestUserHelper(t, tc, "student")
	approver := createTestUserHelper(t, tc, "approver")
	admin := createTestUserHelper(t, tc, "admin")
	room := createTestRoomHelper(t, tc, true)

	start := time.Now().Add(380 * time.Hour).Truncate(time.Second)
	end := start.Add(2 * time.Hour)

	// 17a. nil initialLog -> ErrBookingLogRequired
	err := tc.bookingRepo.CreateWithLock(ctx, &model.Booking{
		UserID:    student.ID,
		RoomID:    room.ID,
		Purpose:   "Tanpa log",
		StartTime: start,
		EndTime:   end,
		Status:    "pending",
	}, nil)
	if !errors.Is(err, repository.ErrBookingLogRequired) {
		t.Errorf("Ekspektasi ErrBookingLogRequired, didapat: %v", err)
	}

	// 17b. status awal bukan pending -> ErrInvalidInitialStatus
	err = tc.bookingRepo.CreateWithLock(ctx, &model.Booking{
		UserID:    student.ID,
		RoomID:    room.ID,
		Purpose:   "Status awal approved",
		StartTime: start,
		EndTime:   end,
		Status:    "approved",
	}, newInitialLog(student.ID))
	if !errors.Is(err, repository.ErrInvalidInitialStatus) {
		t.Errorf("Ekspektasi ErrInvalidInitialStatus, didapat: %v", err)
	}

	// 17c. user tidak ditemukan -> ErrUserNotFound
	err = tc.bookingRepo.CreateWithLock(ctx, &model.Booking{
		UserID:    99999999,
		RoomID:    room.ID,
		Purpose:   "User tidak ada",
		StartTime: start,
		EndTime:   end,
		Status:    "pending",
	}, newInitialLog(99999999))
	if !errors.Is(err, repository.ErrUserNotFound) {
		t.Errorf("Ekspektasi ErrUserNotFound, didapat: %v", err)
	}

	// 17d. role bukan student (approver & admin) -> ErrInvalidUserRole
	for _, nonStudent := range []*model.User{approver, admin} {
		err = tc.bookingRepo.CreateWithLock(ctx, &model.Booking{
			UserID:    nonStudent.ID,
			RoomID:    room.ID,
			Purpose:   "Role tidak berhak",
			StartTime: start,
			EndTime:   end,
			Status:    "pending",
		}, newInitialLog(nonStudent.ID))
		if !errors.Is(err, repository.ErrInvalidUserRole) {
			t.Errorf("Role %q harus menghasilkan ErrInvalidUserRole, didapat: %v", nonStudent.Role, err)
		}
	}

	// 17e. data invalid (purpose kosong / zero timestamp) -> ErrInvalidBookingData
	err = tc.bookingRepo.CreateWithLock(ctx, &model.Booking{
		UserID:    student.ID,
		RoomID:    room.ID,
		Purpose:   "   ",
		StartTime: start,
		EndTime:   end,
	}, newInitialLog(student.ID))
	if !errors.Is(err, repository.ErrInvalidBookingData) {
		t.Errorf("Purpose kosong harus menghasilkan ErrInvalidBookingData, didapat: %v", err)
	}

	// 17f. UpdateStatus tanpa log -> ErrBookingLogRequired
	err = tc.bookingRepo.UpdateStatus(ctx, 1, "approved", nil)
	if !errors.Is(err, repository.ErrBookingLogRequired) {
		t.Errorf("UpdateStatus dengan log nil harus menghasilkan ErrBookingLogRequired, didapat: %v", err)
	}
}

// 18. Uji Aturan Overlap Berdasarkan Status — pending & approved menahan slot, rejected & cancelled membebaskan slot
func TestBookingRepository_OverlapRulesByStatus(t *testing.T) {
	tc := setupBookingTestDB(t)
	ctx := context.Background()

	student := createTestUserHelper(t, tc, "student")
	approver := createTestUserHelper(t, tc, "approver")
	room := createTestRoomHelper(t, tc, true)

	// Kasus 1: rejected membebaskan slot
	s1 := time.Now().Add(400 * time.Hour).Truncate(time.Second)
	e1 := s1.Add(2 * time.Hour)

	b1 := &model.Booking{
		UserID:    student.ID,
		RoomID:    room.ID,
		Purpose:   "Booking Akan Ditolak",
		StartTime: s1,
		EndTime:   e1,
		Status:    "pending",
	}
	if err := tc.bookingRepo.CreateWithLock(ctx, b1, newInitialLog(student.ID)); err != nil {
		t.Fatalf("Create b1 gagal: %v", err)
	}
	if err := tc.bookingRepo.UpdateStatus(ctx, b1.ID, "rejected", newStatusLog(approver.ID, nil)); err != nil {
		t.Fatalf("Reject b1 gagal: %v", err)
	}

	b1Reuse := &model.Booking{
		UserID:    student.ID,
		RoomID:    room.ID,
		Purpose:   "Booking Ulang Setelah Rejected",
		StartTime: s1,
		EndTime:   e1,
		Status:    "pending",
	}
	if err := tc.bookingRepo.CreateWithLock(ctx, b1Reuse, newInitialLog(student.ID)); err != nil {
		t.Fatalf("Slot setelah rejected seharusnya tersedia, tetapi gagal: %v", err)
	}

	// Kasus 2: approved menahan slot, lalu cancelled membebaskan slot
	if err := tc.bookingRepo.UpdateStatus(ctx, b1Reuse.ID, "approved", newStatusLog(approver.ID, nil)); err != nil {
		t.Fatalf("Approve b1Reuse gagal: %v", err)
	}

	bConflict := &model.Booking{
		UserID:    student.ID,
		RoomID:    room.ID,
		Purpose:   "Konflik Dengan Approved",
		StartTime: s1,
		EndTime:   e1,
		Status:    "pending",
	}
	if err := tc.bookingRepo.CreateWithLock(ctx, bConflict, newInitialLog(student.ID)); !errors.Is(err, repository.ErrBookingConflict) {
		t.Fatalf("Ekspektasi ErrBookingConflict terhadap booking approved, didapat: %v", err)
	}

	if err := tc.bookingRepo.UpdateStatus(ctx, b1Reuse.ID, "cancelled", newStatusLog(student.ID, nil)); err != nil {
		t.Fatalf("Cancel b1Reuse gagal: %v", err)
	}

	bAfterCancel := &model.Booking{
		UserID:    student.ID,
		RoomID:    room.ID,
		Purpose:   "Booking Ulang Setelah Cancelled",
		StartTime: s1,
		EndTime:   e1,
		Status:    "pending",
	}
	if err := tc.bookingRepo.CreateWithLock(ctx, bAfterCancel, newInitialLog(student.ID)); err != nil {
		t.Fatalf("Slot setelah cancelled seharusnya tersedia, tetapi gagal: %v", err)
	}

	t.Cleanup(func() {
		_, _ = tc.db.Exec("DELETE FROM booking_logs WHERE booking_id IN ($1, $2, $3)", b1.ID, b1Reuse.ID, bAfterCancel.ID)
		_, _ = tc.db.Exec("DELETE FROM bookings WHERE id IN ($1, $2, $3)", b1.ID, b1Reuse.ID, bAfterCancel.ID)
	})
}

// 19. Uji UpdatedAt Benar-Benar Berubah Saat Status Diperbarui
func TestBookingRepository_UpdateStatus_UpdatedAtChanged(t *testing.T) {
	tc := setupBookingTestDB(t)
	ctx := context.Background()

	student := createTestUserHelper(t, tc, "student")
	approver := createTestUserHelper(t, tc, "approver")
	room := createTestRoomHelper(t, tc, true)

	start := time.Now().Add(420 * time.Hour).Truncate(time.Second)
	end := start.Add(2 * time.Hour)

	booking := &model.Booking{
		UserID:    student.ID,
		RoomID:    room.ID,
		Purpose:   "Uji UpdatedAt",
		StartTime: start,
		EndTime:   end,
		Status:    "pending",
	}
	if err := tc.bookingRepo.CreateWithLock(ctx, booking, newInitialLog(student.ID)); err != nil {
		t.Fatalf("Create booking gagal: %v", err)
	}
	t.Cleanup(func() {
		_, _ = tc.db.Exec("DELETE FROM booking_logs WHERE booking_id = $1", booking.ID)
		_, _ = tc.db.Exec("DELETE FROM bookings WHERE id = $1", booking.ID)
	})

	initialUpdatedAt := booking.UpdatedAt
	time.Sleep(15 * time.Millisecond)

	note := "Approved untuk menguji updated_at"
	if err := tc.bookingRepo.UpdateStatus(ctx, booking.ID, "approved", newStatusLog(approver.ID, &note)); err != nil {
		t.Fatalf("UpdateStatus gagal: %v", err)
	}

	updated, err := tc.bookingRepo.GetByID(ctx, booking.ID)
	if err != nil {
		t.Fatalf("GetByID gagal: %v", err)
	}

	if !updated.UpdatedAt.After(initialUpdatedAt) {
		t.Errorf("UpdatedAt harus bertambah setelah UpdateStatus: initial=%v, updated=%v",
			initialUpdatedAt, updated.UpdatedAt)
	}
}

// 20. Uji IsApproverAssigned — penugasan approver di tabel approver_rooms dan unique constraint
func TestBookingRepository_IsApproverAssigned(t *testing.T) {
	tc := setupBookingTestDB(t)
	ctx := context.Background()

	approver1 := createTestUserHelper(t, tc, "approver")
	approver2 := createTestUserHelper(t, tc, "approver")
	room1 := createTestRoomHelper(t, tc, true)
	room2 := createTestRoomHelper(t, tc, true)

	assigned, err := tc.bookingRepo.IsApproverAssigned(ctx, approver1.ID, room1.ID)
	if err != nil {
		t.Fatalf("IsApproverAssigned gagal: %v", err)
	}
	if assigned {
		t.Error("Ekspektasi false sebelum approver ditugaskan ke ruangan")
	}

	var assignmentID int64
	err = tc.db.QueryRowContext(
		ctx,
		`INSERT INTO approver_rooms (approver_id, room_id) VALUES ($1, $2) RETURNING id`,
		approver1.ID,
		room1.ID,
	).Scan(&assignmentID)
	if err != nil {
		t.Fatalf("Insert approver_rooms gagal: %v", err)
	}

	t.Cleanup(func() {
		if assignmentID > 0 {
			_, _ = tc.db.Exec("DELETE FROM approver_rooms WHERE id = $1", assignmentID)
		}
	})

	assigned, err = tc.bookingRepo.IsApproverAssigned(ctx, approver1.ID, room1.ID)
	if err != nil {
		t.Fatalf("IsApproverAssigned setelah penugasan gagal: %v", err)
	}
	if !assigned {
		t.Error("Ekspektasi true setelah approver ditugaskan ke room1")
	}

	assignedOtherRoom, err := tc.bookingRepo.IsApproverAssigned(ctx, approver1.ID, room2.ID)
	if err != nil {
		t.Fatalf("IsApproverAssigned untuk room2 gagal: %v", err)
	}
	if assignedOtherRoom {
		t.Error("Ekspektasi false untuk room2 yang tidak ditugaskan")
	}

	assignedOtherApprover, err := tc.bookingRepo.IsApproverAssigned(ctx, approver2.ID, room1.ID)
	if err != nil {
		t.Fatalf("IsApproverAssigned untuk approver2 gagal: %v", err)
	}
	if assignedOtherApprover {
		t.Error("Ekspektasi false untuk approver2 yang tidak ditugaskan")
	}

	// Verifikasi UNIQUE (approver_id, room_id) menolak duplikasi
	_, dupErr := tc.db.ExecContext(
		ctx,
		`INSERT INTO approver_rooms (approver_id, room_id) VALUES ($1, $2)`,
		approver1.ID,
		room1.ID,
	)
	if dupErr == nil {
		t.Error("Ekspektasi error unique constraint saat memasukkan pasangan (approver_id, room_id) duplikat")
	}
}

// 21. Uji Pengamanan Nama Database Test — hanya campus_space_test yang diizinkan
func TestIntegrationDB_SafeNameGuard(t *testing.T) {
	if dbName, allowed := resolveSafeTestDBName(""); !allowed || dbName != "campus_space_test" {
		t.Errorf("Env kosong harus fallback ke campus_space_test, got (%q, %v)", dbName, allowed)
	}
	if dbName, allowed := resolveSafeTestDBName("campus_space_test"); !allowed || dbName != "campus_space_test" {
		t.Errorf("campus_space_test harus diizinkan, got (%q, %v)", dbName, allowed)
	}
	for _, unsafeName := range []string{"campus_space", "campus_space_dev_test", "my_test_db", "postgres"} {
		if _, allowed := resolveSafeTestDBName(unsafeName); allowed {
			t.Errorf("Nama database %q seharusnya DITOLAK oleh pengaman test DB", unsafeName)
		}
	}
}
