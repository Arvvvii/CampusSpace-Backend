package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Arvvvii/CampusSpace-Backend/app/model"
	"github.com/Arvvvii/CampusSpace-Backend/app/repository"
	"github.com/Arvvvii/CampusSpace-Backend/app/service"
)

func TestCreateBookingWithIdempotency_Validation(t *testing.T) {
	svc := service.NewBookingService(&mockBookingRepository{}, &mockUserRepository{}, &mockRoomRepository{})
	start := time.Date(2026, 11, 25, 9, 0, 0, 0, time.UTC)
	end := time.Date(2026, 11, 25, 11, 0, 0, 0, time.UTC)

	req := &model.CreateBookingRequest{
		UserID:    1,
		RoomID:    1,
		Purpose:   "Praktikum Backend",
		StartTime: start,
		EndTime:   end,
	}

	if _, err := svc.CreateBookingWithIdempotency(context.Background(), req, "   "); !errors.Is(err, service.ErrIdempotencyKeyRequired) {
		t.Fatalf("expected ErrIdempotencyKeyRequired, got %v", err)
	}

	tooLongKey := strings.Repeat("a", 129)
	if _, err := svc.CreateBookingWithIdempotency(context.Background(), req, tooLongKey); !errors.Is(err, service.ErrIdempotencyKeyTooLong) {
		t.Fatalf("expected ErrIdempotencyKeyTooLong, got %v", err)
	}
}

func TestCreateBookingWithIdempotency_DeterministicHashAndReplay(t *testing.T) {
	var capturedHashes []string

	userRepo := &mockUserRepository{
		getByIDFunc: func(ctx context.Context, id int64) (*model.User, error) {
			return &model.User{ID: id, Role: "student", IsActive: true}, nil
		},
	}
	roomRepo := &mockRoomRepository{
		getByIDFunc: func(ctx context.Context, id int64) (*model.Room, error) {
			return &model.Room{ID: id, IsActive: true}, nil
		},
	}

	bookingRepo := &mockBookingRepository{
		createWithLockAndIdempotencyFunc: func(
			ctx context.Context,
			booking *model.Booking,
			initialLog *model.BookingLog,
			idem *model.IdempotencyInput,
			buildResponse func(created *model.Booking) (int, []byte, error),
		) (*model.IdempotentBookingResult, error) {
			capturedHashes = append(capturedHashes, idem.RequestHash)
			if len(capturedHashes) == 1 {
				booking.ID = 77
				status, body, err := buildResponse(booking)
				if err != nil {
					return nil, err
				}
				return &model.IdempotentBookingResult{
					Booking:        booking,
					Replayed:       false,
					ResponseStatus: status,
					ResponseBody:   json.RawMessage(body),
				}, nil
			}
			return &model.IdempotentBookingResult{
				Replayed:       true,
				ResponseStatus: 201,
				ResponseBody:   json.RawMessage(`{"success":true,"message":"Reservasi berhasil diajukan","data":{"id":77},"errors":null}`),
			}, nil
		},
	}

	svc := service.NewBookingService(bookingRepo, userRepo, roomRepo)

	// Request pertama: UTC, purpose tanpa spasi ekstra
	req1 := &model.CreateBookingRequest{
		UserID:    1,
		RoomID:    1,
		Purpose:   "Praktikum Backend",
		StartTime: time.Date(2026, 11, 25, 9, 0, 0, 0, time.UTC),
		EndTime:   time.Date(2026, 11, 25, 11, 0, 0, 0, time.UTC),
	}
	res1, err := svc.CreateBookingWithIdempotency(context.Background(), req1, "key-booking-001")
	if err != nil {
		t.Fatalf("unexpected error on first call: %v", err)
	}
	if res1.Replayed || res1.ResponseStatus != 201 || res1.Booking == nil || res1.Booking.ID != 77 {
		t.Fatalf("unexpected first result: %+v", res1)
	}

	// Request kedua: WIB (+07:00) waktu ekuivalen + spasi di sekitar purpose -> hash harus identik
	wib := time.FixedZone("WIB", 7*3600)
	req2 := &model.CreateBookingRequest{
		UserID:    1,
		RoomID:    1,
		Purpose:   "  Praktikum Backend  ",
		StartTime: time.Date(2026, 11, 25, 16, 0, 0, 0, wib),
		EndTime:   time.Date(2026, 11, 25, 18, 0, 0, 0, wib),
	}
	res2, err := svc.CreateBookingWithIdempotency(context.Background(), req2, "key-booking-001")
	if err != nil {
		t.Fatalf("unexpected error on replay call: %v", err)
	}
	if !res2.Replayed || res2.ResponseStatus != 201 {
		t.Fatalf("expected replayed 201 result, got %+v", res2)
	}

	if len(capturedHashes) != 2 || capturedHashes[0] != capturedHashes[1] {
		t.Fatalf("expected identical deterministic hashes, got %v", capturedHashes)
	}
	if len(capturedHashes[0]) != 64 {
		t.Fatalf("expected 64-char SHA-256 hex hash, got len=%d", len(capturedHashes[0]))
	}
}

func TestCreateBookingWithIdempotency_PayloadConflict(t *testing.T) {
	userRepo := &mockUserRepository{
		getByIDFunc: func(ctx context.Context, id int64) (*model.User, error) {
			return &model.User{ID: id, Role: "student", IsActive: true}, nil
		},
	}
	roomRepo := &mockRoomRepository{
		getByIDFunc: func(ctx context.Context, id int64) (*model.Room, error) {
			return &model.Room{ID: id, IsActive: true}, nil
		},
	}
	bookingRepo := &mockBookingRepository{
		createWithLockAndIdempotencyFunc: func(
			ctx context.Context,
			booking *model.Booking,
			initialLog *model.BookingLog,
			idem *model.IdempotencyInput,
			buildResponse func(created *model.Booking) (int, []byte, error),
		) (*model.IdempotentBookingResult, error) {
			return nil, repository.ErrIdempotencyKeyConflict
		},
	}

	svc := service.NewBookingService(bookingRepo, userRepo, roomRepo)
	req := &model.CreateBookingRequest{
		UserID:    1,
		RoomID:    1,
		Purpose:   "Payload Berbeda",
		StartTime: time.Date(2026, 11, 25, 9, 0, 0, 0, time.UTC),
		EndTime:   time.Date(2026, 11, 25, 11, 0, 0, 0, time.UTC),
	}

	_, err := svc.CreateBookingWithIdempotency(context.Background(), req, "key-booking-001")
	if !errors.Is(err, repository.ErrIdempotencyKeyConflict) {
		t.Fatalf("expected ErrIdempotencyKeyConflict, got %v", err)
	}
}

