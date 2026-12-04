//go:build integration

package repository_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/Arvvvii/CampusSpace-Backend/app/model"
	"github.com/Arvvvii/CampusSpace-Backend/app/repository"
)

func makeTestHash(seed string) string {
	sum := sha256.Sum256([]byte(seed))
	return hex.EncodeToString(sum[:])
}

func cleanupIdempotencyKey(t *testing.T, tc *bookingTestContext, userID int64, key string) {
	t.Helper()
	t.Cleanup(func() {
		_, _ = tc.db.Exec(
			"DELETE FROM idempotency_keys WHERE user_id = $1 AND idempotency_key = $2",
			userID, key,
		)
	})
}

func TestBookingRepository_Idempotency_CreateAndReplay(t *testing.T) {
	tc := setupBookingTestDB(t)
	ctx := context.Background()

	student := createTestUserHelper(t, tc, "student")
	room := createTestRoomHelper(t, tc, true)

	key := fmt.Sprintf("idem-replay-%d", time.Now().UnixNano())
	cleanupIdempotencyKey(t, tc, student.ID, key)

	start := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	end := time.Date(2026, 12, 10, 11, 0, 0, 0, time.UTC)
	hash := makeTestHash("same-payload")

	// Request 1: membuat booking baru + initial log + record idempotency
	booking1 := &model.Booking{
		UserID:    student.ID,
		RoomID:    room.ID,
		Purpose:   "Praktikum Basis Data",
		StartTime: start,
		EndTime:   end,
		Status:    "pending",
	}
	log1 := &model.BookingLog{ActorID: student.ID, ToStatus: "pending"}

	res1, err := tc.bookingRepo.CreateWithLockAndIdempotency(ctx, booking1, log1, &model.IdempotencyInput{
		Key:         key,
		Endpoint:    "POST /bookings/",
		RequestHash: hash,
		TTL:         24 * time.Hour,
	}, nil)
	if err != nil {
		t.Fatalf("Request pertama gagal: %v", err)
	}
	t.Cleanup(func() {
		if booking1.ID > 0 {
			_, _ = tc.db.Exec("DELETE FROM booking_logs WHERE booking_id = $1", booking1.ID)
			_, _ = tc.db.Exec("DELETE FROM bookings WHERE id = $1", booking1.ID)
		}
	})

	if res1.Replayed || res1.ResponseStatus != 201 || len(res1.ResponseBody) == 0 {
		t.Fatalf("Hasil request pertama tidak sesuai: %+v", res1)
	}

	// Pastikan initial log ikut terbuat atomik
	logs, err := tc.bookingRepo.GetLogsByBookingID(ctx, booking1.ID)
	if err != nil || len(logs) != 1 {
		t.Fatalf("Expected 1 initial booking log, got len=%d err=%v", len(logs), err)
	}

	// Request 2 (retry): key & hash sama -> harus replay tanpa duplikasi booking
	booking2 := &model.Booking{
		UserID:    student.ID,
		RoomID:    room.ID,
		Purpose:   "Praktikum Basis Data",
		StartTime: start,
		EndTime:   end,
		Status:    "pending",
	}
	log2 := &model.BookingLog{ActorID: student.ID, ToStatus: "pending"}

	res2, err := tc.bookingRepo.CreateWithLockAndIdempotency(ctx, booking2, log2, &model.IdempotencyInput{
		Key:         key,
		Endpoint:    "POST /bookings/",
		RequestHash: hash,
		TTL:         24 * time.Hour,
	}, nil)
	if err != nil {
		t.Fatalf("Request replay gagal: %v", err)
	}
	if !res2.Replayed || res2.ResponseStatus != 201 {
		t.Fatalf("Expected replayed 201, got %+v", res2)
	}

	// Verifikasi hanya ada 1 booking di database untuk ruangan tersebut
	bookings, err := tc.bookingRepo.GetByRoomID(ctx, room.ID)
	if err != nil || len(bookings) != 1 {
		t.Fatalf("Expected 1 booking in DB after replay, got len=%d err=%v", len(bookings), err)
	}
}

func TestBookingRepository_Idempotency_PayloadMismatchConflict(t *testing.T) {
	tc := setupBookingTestDB(t)
	ctx := context.Background()

	student := createTestUserHelper(t, tc, "student")
	room := createTestRoomHelper(t, tc, true)

	key := fmt.Sprintf("idem-conflict-%d", time.Now().UnixNano())
	cleanupIdempotencyKey(t, tc, student.ID, key)

	start := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
	end := time.Date(2026, 12, 11, 11, 0, 0, 0, time.UTC)

	booking1 := &model.Booking{
		UserID:    student.ID,
		RoomID:    room.ID,
		Purpose:   "Rapat A",
		StartTime: start,
		EndTime:   end,
		Status:    "pending",
	}
	log1 := &model.BookingLog{ActorID: student.ID, ToStatus: "pending"}

	_, err := tc.bookingRepo.CreateWithLockAndIdempotency(ctx, booking1, log1, &model.IdempotencyInput{
		Key:         key,
		Endpoint:    "POST /bookings/",
		RequestHash: makeTestHash("payload-A"),
		TTL:         24 * time.Hour,
	}, nil)
	if err != nil {
		t.Fatalf("Request pertama gagal: %v", err)
	}
	t.Cleanup(func() {
		if booking1.ID > 0 {
			_, _ = tc.db.Exec("DELETE FROM booking_logs WHERE booking_id = $1", booking1.ID)
			_, _ = tc.db.Exec("DELETE FROM bookings WHERE id = $1", booking1.ID)
		}
	})

	// Key sama tapi hash payload berbeda -> ErrIdempotencyKeyConflict
	booking2 := &model.Booking{
		UserID:    student.ID,
		RoomID:    room.ID,
		Purpose:   "Rapat B",
		StartTime: start,
		EndTime:   end,
		Status:    "pending",
	}
	log2 := &model.BookingLog{ActorID: student.ID, ToStatus: "pending"}

	_, err = tc.bookingRepo.CreateWithLockAndIdempotency(ctx, booking2, log2, &model.IdempotencyInput{
		Key:         key,
		Endpoint:    "POST /bookings/",
		RequestHash: makeTestHash("payload-B"),
		TTL:         24 * time.Hour,
	}, nil)
	if !errors.Is(err, repository.ErrIdempotencyKeyConflict) {
		t.Fatalf("Expected ErrIdempotencyKeyConflict, got %v", err)
	}
}

func TestBookingRepository_Idempotency_ConcurrentRequests(t *testing.T) {
	tc := setupBookingTestDB(t)
	ctx := context.Background()

	student := createTestUserHelper(t, tc, "student")
	room := createTestRoomHelper(t, tc, true)

	key := fmt.Sprintf("idem-concurrent-%d", time.Now().UnixNano())
	cleanupIdempotencyKey(t, tc, student.ID, key)

	start := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	end := time.Date(2026, 12, 12, 11, 0, 0, 0, time.UTC)
	hash := makeTestHash("concurrent-payload")

	var wg sync.WaitGroup
	results := make([]*model.IdempotentBookingResult, 2)
	errs := make([]error, 2)

	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			b := &model.Booking{
				UserID:    student.ID,
				RoomID:    room.ID,
				Purpose:   "Concurrent Booking",
				StartTime: start,
				EndTime:   end,
				Status:    "pending",
			}
			l := &model.BookingLog{ActorID: student.ID, ToStatus: "pending"}
			results[idx], errs[idx] = tc.bookingRepo.CreateWithLockAndIdempotency(ctx, b, l, &model.IdempotencyInput{
				Key:         key,
				Endpoint:    "POST /bookings/",
				RequestHash: hash,
				TTL:         24 * time.Hour,
			}, nil)
		}(i)
	}
	wg.Wait()

	t.Cleanup(func() {
		_, _ = tc.db.Exec("DELETE FROM booking_logs WHERE booking_id IN (SELECT id FROM bookings WHERE room_id = $1)", room.ID)
		_, _ = tc.db.Exec("DELETE FROM bookings WHERE room_id = $1", room.ID)
	})

	createdCount := 0
	replayedCount := 0
	for i := 0; i < 2; i++ {
		if errs[i] != nil {
			t.Fatalf("Goroutine %d gagal: %v", i, errs[i])
		}
		if results[i].Replayed {
			replayedCount++
		} else {
			createdCount++
		}
	}

	if createdCount != 1 || replayedCount != 1 {
		t.Fatalf("Expected 1 created & 1 replayed, got created=%d replayed=%d", createdCount, replayedCount)
	}

	bookings, err := tc.bookingRepo.GetByRoomID(ctx, room.ID)
	if err != nil || len(bookings) != 1 {
		t.Fatalf("Expected exactly 1 booking in DB, got len=%d err=%v", len(bookings), err)
	}
}

func TestBookingRepository_Idempotency_RollbackOnBookingFailure(t *testing.T) {
	tc := setupBookingTestDB(t)
	ctx := context.Background()

	student := createTestUserHelper(t, tc, "student")
	inactiveRoom := createTestRoomHelper(t, tc, false)

	key := fmt.Sprintf("idem-rollback-%d", time.Now().UnixNano())
	cleanupIdempotencyKey(t, tc, student.ID, key)

	b := &model.Booking{
		UserID:    student.ID,
		RoomID:    inactiveRoom.ID,
		Purpose:   "Booking Ruangan Nonaktif",
		StartTime: time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC),
		EndTime:   time.Date(2026, 12, 13, 11, 0, 0, 0, time.UTC),
		Status:    "pending",
	}
	l := &model.BookingLog{ActorID: student.ID, ToStatus: "pending"}

	_, err := tc.bookingRepo.CreateWithLockAndIdempotency(ctx, b, l, &model.IdempotencyInput{
		Key:         key,
		Endpoint:    "POST /bookings/",
		RequestHash: makeTestHash("rollback-payload"),
		TTL:         24 * time.Hour,
	}, nil)
	if !errors.Is(err, repository.ErrRoomNotActive) {
		t.Fatalf("Expected ErrRoomNotActive, got %v", err)
	}

	// Pastikan tidak ada record idempotency tersisa setelah rollback
	var count int
	err = tc.db.QueryRowContext(
		ctx,
		"SELECT COUNT(*) FROM idempotency_keys WHERE user_id = $1 AND idempotency_key = $2",
		student.ID, key,
	).Scan(&count)
	if err != nil {
		t.Fatalf("Gagal cek tabel idempotency_keys: %v", err)
	}
	if count != 0 {
		t.Fatalf("Expected 0 idempotency records after rollback, got %d", count)
	}
}

func TestBookingRepository_Idempotency_ExpiredKeyReusedSafely(t *testing.T) {
	tc := setupBookingTestDB(t)
	ctx := context.Background()

	student := createTestUserHelper(t, tc, "student")
	room := createTestRoomHelper(t, tc, true)

	key := fmt.Sprintf("idem-expired-%d", time.Now().UnixNano())
	cleanupIdempotencyKey(t, tc, student.ID, key)

	// Masukkan key lama yang sudah kedaluwarsa (expires_at < NOW())
	_, err := tc.db.ExecContext(
		ctx,
		`INSERT INTO idempotency_keys (user_id, endpoint, idempotency_key, request_hash, response_status, response_body, created_at, expires_at)
		 VALUES ($1, 'POST /bookings/', $2, $3, 201, '{"success":true}'::jsonb, NOW() - INTERVAL '25 hours', NOW() - INTERVAL '1 hour')`,
		student.ID, key, makeTestHash("old-expired-payload"),
	)
	if err != nil {
		t.Fatalf("Gagal seed expired key: %v", err)
	}

	// Key yang sama sekarang boleh dipakai ulang dengan payload baru karena sudah expired
	b := &model.Booking{
		UserID:    student.ID,
		RoomID:    room.ID,
		Purpose:   "Booking Baru Setelah Expired",
		StartTime: time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC),
		EndTime:   time.Date(2026, 12, 14, 11, 0, 0, 0, time.UTC),
		Status:    "pending",
	}
	l := &model.BookingLog{ActorID: student.ID, ToStatus: "pending"}

	res, err := tc.bookingRepo.CreateWithLockAndIdempotency(ctx, b, l, &model.IdempotencyInput{
		Key:         key,
		Endpoint:    "POST /bookings/",
		RequestHash: makeTestHash("new-payload-after-expired"),
		TTL:         24 * time.Hour,
	}, nil)
	if err != nil {
		t.Fatalf("Expected expired key to be reused safely, got error: %v", err)
	}
	t.Cleanup(func() {
		if b.ID > 0 {
			_, _ = tc.db.Exec("DELETE FROM booking_logs WHERE booking_id = $1", b.ID)
			_, _ = tc.db.Exec("DELETE FROM bookings WHERE id = $1", b.ID)
		}
	})

	if res.Replayed || res.ResponseStatus != 201 || res.Booking == nil || res.Booking.ID == 0 {
		t.Fatalf("Expected new booking created after expired key, got %+v", res)
	}
}

