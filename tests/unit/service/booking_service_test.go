package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Arvvvii/CampusSpace-Backend/app/model"
	"github.com/Arvvvii/CampusSpace-Backend/app/repository"
	"github.com/Arvvvii/CampusSpace-Backend/app/service"
)

type mockBookingRepository struct {
	createWithLockFunc               func(ctx context.Context, booking *model.Booking, initialLog *model.BookingLog) error
	createWithLockAndIdempotencyFunc func(ctx context.Context, booking *model.Booking, initialLog *model.BookingLog, idem *model.IdempotencyInput, buildResponse func(created *model.Booking) (int, []byte, error)) (*model.IdempotentBookingResult, error)
	getByIDFunc                      func(ctx context.Context, id int64) (*model.Booking, error)
	getAllFunc                       func(ctx context.Context) ([]model.Booking, error)
	getByUserIDFunc                  func(ctx context.Context, userID int64) ([]model.Booking, error)
	getByRoomIDFunc                  func(ctx context.Context, roomID int64) ([]model.Booking, error)
	checkAvailabilityFunc            func(ctx context.Context, roomID int64, startTime, endTime time.Time, excludeID ...int64) (bool, error)
	updateStatusFunc                 func(ctx context.Context, bookingID int64, toStatus string, log *model.BookingLog) error
	getLogsByBookingIDFunc           func(ctx context.Context, bookingID int64) ([]model.BookingLog, error)
	isApproverAssignedFunc           func(ctx context.Context, approverID, roomID int64) (bool, error)
}

func (m *mockBookingRepository) CreateWithLock(ctx context.Context, booking *model.Booking, initialLog *model.BookingLog) error {
	if m.createWithLockFunc != nil {
		return m.createWithLockFunc(ctx, booking, initialLog)
	}
	return nil
}

func (m *mockBookingRepository) CreateWithLockAndIdempotency(
	ctx context.Context,
	booking *model.Booking,
	initialLog *model.BookingLog,
	idem *model.IdempotencyInput,
	buildResponse func(created *model.Booking) (int, []byte, error),
) (*model.IdempotentBookingResult, error) {
	if m.createWithLockAndIdempotencyFunc != nil {
		return m.createWithLockAndIdempotencyFunc(ctx, booking, initialLog, idem, buildResponse)
	}
	return &model.IdempotentBookingResult{
		Booking:        booking,
		Replayed:       false,
		ResponseStatus: 201,
	}, nil
}

func (m *mockBookingRepository) GetByID(ctx context.Context, id int64) (*model.Booking, error) {
	if m.getByIDFunc != nil {
		return m.getByIDFunc(ctx, id)
	}
	return nil, nil
}

func (m *mockBookingRepository) GetAll(ctx context.Context) ([]model.Booking, error) {
	if m.getAllFunc != nil {
		return m.getAllFunc(ctx)
	}
	return nil, nil
}

func (m *mockBookingRepository) GetByUserID(ctx context.Context, userID int64) ([]model.Booking, error) {
	if m.getByUserIDFunc != nil {
		return m.getByUserIDFunc(ctx, userID)
	}
	return nil, nil
}

func (m *mockBookingRepository) GetByRoomID(ctx context.Context, roomID int64) ([]model.Booking, error) {
	if m.getByRoomIDFunc != nil {
		return m.getByRoomIDFunc(ctx, roomID)
	}
	return nil, nil
}

func (m *mockBookingRepository) CheckAvailability(ctx context.Context, roomID int64, startTime, endTime time.Time, excludeID ...int64) (bool, error) {
	if m.checkAvailabilityFunc != nil {
		return m.checkAvailabilityFunc(ctx, roomID, startTime, endTime, excludeID...)
	}
	return true, nil
}

func (m *mockBookingRepository) UpdateStatus(ctx context.Context, bookingID int64, toStatus string, log *model.BookingLog) error {
	if m.updateStatusFunc != nil {
		return m.updateStatusFunc(ctx, bookingID, toStatus, log)
	}
	return nil
}

func (m *mockBookingRepository) GetLogsByBookingID(ctx context.Context, bookingID int64) ([]model.BookingLog, error) {
	if m.getLogsByBookingIDFunc != nil {
		return m.getLogsByBookingIDFunc(ctx, bookingID)
	}
	return nil, nil
}

func (m *mockBookingRepository) IsApproverAssigned(ctx context.Context, approverID, roomID int64) (bool, error) {
	if m.isApproverAssignedFunc != nil {
		return m.isApproverAssignedFunc(ctx, approverID, roomID)
	}
	return false, nil
}

type mockUserRepository struct {
	getByIDFunc func(ctx context.Context, id int64) (*model.User, error)
}

func (m *mockUserRepository) Create(ctx context.Context, user *model.User) error {
	return nil
}

func (m *mockUserRepository) GetByID(ctx context.Context, id int64) (*model.User, error) {
	if m.getByIDFunc != nil {
		return m.getByIDFunc(ctx, id)
	}
	return &model.User{ID: id, Role: "student", IsActive: true}, nil
}

func (m *mockUserRepository) GetByEmail(ctx context.Context, email string) (*model.User, error) {
	return nil, nil
}

type mockBookingRoomRepository struct {
	getByIDFunc func(ctx context.Context, id int64) (*model.Room, error)
}

func (m *mockBookingRoomRepository) Create(ctx context.Context, room *model.Room) error {
	return nil
}

func (m *mockBookingRoomRepository) GetAll(ctx context.Context) ([]model.Room, error) {
	return nil, nil
}

func (m *mockBookingRoomRepository) GetByID(ctx context.Context, id int64) (*model.Room, error) {
	if m.getByIDFunc != nil {
		return m.getByIDFunc(ctx, id)
	}
	return &model.Room{ID: id, IsActive: true}, nil
}

func (m *mockBookingRoomRepository) Update(ctx context.Context, room *model.Room) error {
	return nil
}

func (m *mockBookingRoomRepository) Deactivate(ctx context.Context, id int64) error {
	return nil
}

func TestCreateBooking_ValidationRules(t *testing.T) {
	svc := service.NewBookingService(&mockBookingRepository{}, &mockUserRepository{}, &mockBookingRoomRepository{})
	ctx := context.Background()
	now := time.Now()

	tests := []struct {
		name        string
		req         *model.CreateBookingRequest
		expectedErr error
	}{
		{
			name:        "nil request",
			req:         nil,
			expectedErr: service.ErrNilBookingRequest,
		},
		{
			name: "invalid user id",
			req: &model.CreateBookingRequest{
				UserID:    0,
				RoomID:    1,
				Purpose:   "Kuliah Umum",
				StartTime: now,
				EndTime:   now.Add(2 * time.Hour),
			},
			expectedErr: service.ErrInvalidUserID,
		},
		{
			name: "invalid room id",
			req: &model.CreateBookingRequest{
				UserID:    1,
				RoomID:    0,
				Purpose:   "Kuliah Umum",
				StartTime: now,
				EndTime:   now.Add(2 * time.Hour),
			},
			expectedErr: service.ErrInvalidRoomID,
		},
		{
			name: "empty purpose",
			req: &model.CreateBookingRequest{
				UserID:    1,
				RoomID:    1,
				Purpose:   "   ",
				StartTime: now,
				EndTime:   now.Add(2 * time.Hour),
			},
			expectedErr: service.ErrPurposeRequired,
		},
		{
			name: "zero start time",
			req: &model.CreateBookingRequest{
				UserID:  1,
				RoomID:  1,
				Purpose: "Kuliah Umum",
				EndTime: now.Add(2 * time.Hour),
			},
			expectedErr: service.ErrTimestampRequired,
		},
		{
			name: "zero end time",
			req: &model.CreateBookingRequest{
				UserID:    1,
				RoomID:    1,
				Purpose:   "Kuliah Umum",
				StartTime: now,
			},
			expectedErr: service.ErrTimestampRequired,
		},
		{
			name: "end time before start time",
			req: &model.CreateBookingRequest{
				UserID:    1,
				RoomID:    1,
				Purpose:   "Kuliah Umum",
				StartTime: now.Add(2 * time.Hour),
				EndTime:   now,
			},
			expectedErr: service.ErrInvalidTimeRange,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := svc.CreateBooking(ctx, tt.req)
			if !errors.Is(err, tt.expectedErr) {
				t.Errorf("expected error %v, got %v", tt.expectedErr, err)
			}
		})
	}
}

func TestCreateBooking_RBACAndGuards(t *testing.T) {
	ctx := context.Background()
	now := time.Now()
	validReq := &model.CreateBookingRequest{
		UserID:    1,
		RoomID:    2,
		Purpose:   "Seminar Riset",
		StartTime: now,
		EndTime:   now.Add(2 * time.Hour),
	}

	t.Run("inactive user rejected", func(t *testing.T) {
		userRepo := &mockUserRepository{
			getByIDFunc: func(ctx context.Context, id int64) (*model.User, error) {
				return &model.User{ID: id, Role: "student", IsActive: false}, nil
			},
		}
		svc := service.NewBookingService(&mockBookingRepository{}, userRepo, &mockBookingRoomRepository{})
		_, err := svc.CreateBooking(ctx, validReq)
		if !errors.Is(err, service.ErrUserInactive) {
			t.Errorf("expected ErrUserInactive, got %v", err)
		}
	})

	t.Run("non-student role rejected", func(t *testing.T) {
		for _, role := range []string{"admin", "approver"} {
			userRepo := &mockUserRepository{
				getByIDFunc: func(ctx context.Context, id int64) (*model.User, error) {
					return &model.User{ID: id, Role: role, IsActive: true}, nil
				},
			}
			svc := service.NewBookingService(&mockBookingRepository{}, userRepo, &mockBookingRoomRepository{})
			_, err := svc.CreateBooking(ctx, validReq)
			if !errors.Is(err, service.ErrForbiddenRole) {
				t.Errorf("role %s: expected ErrForbiddenRole, got %v", role, err)
			}
		}
	})

	t.Run("inactive room rejected", func(t *testing.T) {
		roomRepo := &mockBookingRoomRepository{
			getByIDFunc: func(ctx context.Context, id int64) (*model.Room, error) {
				return &model.Room{ID: id, IsActive: false}, nil
			},
		}
		svc := service.NewBookingService(&mockBookingRepository{}, &mockUserRepository{}, roomRepo)
		_, err := svc.CreateBooking(ctx, validReq)
		if !errors.Is(err, repository.ErrRoomNotActive) {
			t.Errorf("expected ErrRoomNotActive, got %v", err)
		}
	})

	t.Run("conflict error propagated", func(t *testing.T) {
		bookingRepo := &mockBookingRepository{
			createWithLockFunc: func(ctx context.Context, booking *model.Booking, initialLog *model.BookingLog) error {
				return repository.ErrBookingConflict
			},
		}
		svc := service.NewBookingService(bookingRepo, &mockUserRepository{}, &mockBookingRoomRepository{})
		_, err := svc.CreateBooking(ctx, validReq)
		if !errors.Is(err, repository.ErrBookingConflict) {
			t.Errorf("expected ErrBookingConflict, got %v", err)
		}
	})

	t.Run("success by active student", func(t *testing.T) {
		bookingRepo := &mockBookingRepository{
			createWithLockFunc: func(ctx context.Context, booking *model.Booking, initialLog *model.BookingLog) error {
				booking.ID = 10
				booking.CreatedAt = time.Now()
				booking.UpdatedAt = booking.CreatedAt
				return nil
			},
		}
		svc := service.NewBookingService(bookingRepo, &mockUserRepository{}, &mockBookingRoomRepository{})
		booking, err := svc.CreateBooking(ctx, validReq)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if booking.ID != 10 || booking.Status != "pending" {
			t.Errorf("unexpected booking result: %+v", booking)
		}
	})
}

func TestCheckRoomAvailability(t *testing.T) {
	ctx := context.Background()
	now := time.Now()

	t.Run("zero timestamp returns ErrTimestampRequired", func(t *testing.T) {
		svc := service.NewBookingService(&mockBookingRepository{}, &mockUserRepository{}, &mockBookingRoomRepository{})
		_, err := svc.CheckRoomAvailability(ctx, 1, time.Time{}, now)
		if !errors.Is(err, service.ErrTimestampRequired) {
			t.Errorf("expected ErrTimestampRequired, got %v", err)
		}
	})

	t.Run("room not found", func(t *testing.T) {
		roomRepo := &mockBookingRoomRepository{
			getByIDFunc: func(ctx context.Context, id int64) (*model.Room, error) {
				return nil, repository.ErrRoomNotFound
			},
		}
		svc := service.NewBookingService(&mockBookingRepository{}, &mockUserRepository{}, roomRepo)
		_, err := svc.CheckRoomAvailability(ctx, 99, now, now.Add(time.Hour))
		if !errors.Is(err, repository.ErrRoomNotFound) {
			t.Errorf("expected ErrRoomNotFound, got %v", err)
		}
	})

	t.Run("inactive room returns ErrRoomNotActive", func(t *testing.T) {
		roomRepo := &mockBookingRoomRepository{
			getByIDFunc: func(ctx context.Context, id int64) (*model.Room, error) {
				return &model.Room{ID: id, IsActive: false}, nil
			},
		}
		svc := service.NewBookingService(&mockBookingRepository{}, &mockUserRepository{}, roomRepo)
		_, err := svc.CheckRoomAvailability(ctx, 1, now, now.Add(time.Hour))
		if !errors.Is(err, repository.ErrRoomNotActive) {
			t.Errorf("expected ErrRoomNotActive, got %v", err)
		}
	})
}

func TestUpdateBookingStatus_RBACAndTransitions(t *testing.T) {
	ctx := context.Background()

	t.Run("validation errors", func(t *testing.T) {
		svc := service.NewBookingService(&mockBookingRepository{}, &mockUserRepository{}, &mockBookingRoomRepository{})
		if err := svc.UpdateBookingStatus(ctx, 0, &model.UpdateBookingStatusRequest{ActorID: 1, Status: "approved"}); !errors.Is(err, service.ErrInvalidBookingID) {
			t.Errorf("expected ErrInvalidBookingID, got %v", err)
		}
		if err := svc.UpdateBookingStatus(ctx, 1, &model.UpdateBookingStatusRequest{ActorID: 0, Status: "approved"}); !errors.Is(err, service.ErrActorRequired) {
			t.Errorf("expected ErrActorRequired, got %v", err)
		}
		if err := svc.UpdateBookingStatus(ctx, 1, &model.UpdateBookingStatusRequest{ActorID: 1, Status: "unknown"}); !errors.Is(err, service.ErrInvalidStatus) {
			t.Errorf("expected ErrInvalidStatus, got %v", err)
		}
	})

	t.Run("admin cannot mutate booking status", func(t *testing.T) {
		userRepo := &mockUserRepository{
			getByIDFunc: func(ctx context.Context, id int64) (*model.User, error) {
				return &model.User{ID: id, Role: "admin", IsActive: true}, nil
			},
		}
		svc := service.NewBookingService(&mockBookingRepository{}, userRepo, &mockBookingRoomRepository{})
		err := svc.UpdateBookingStatus(ctx, 1, &model.UpdateBookingStatusRequest{ActorID: 3, Status: "approved"})
		if !errors.Is(err, service.ErrForbiddenRole) {
			t.Errorf("expected ErrForbiddenRole, got %v", err)
		}
	})

	t.Run("student cannot cancel another user's booking", func(t *testing.T) {
		userRepo := &mockUserRepository{
			getByIDFunc: func(ctx context.Context, id int64) (*model.User, error) {
				return &model.User{ID: 1, Role: "student", IsActive: true}, nil
			},
		}
		bookingRepo := &mockBookingRepository{
			getByIDFunc: func(ctx context.Context, id int64) (*model.Booking, error) {
				return &model.Booking{ID: id, UserID: 2, RoomID: 1, Status: "pending"}, nil
			},
		}
		svc := service.NewBookingService(bookingRepo, userRepo, &mockBookingRoomRepository{})
		err := svc.UpdateBookingStatus(ctx, 1, &model.UpdateBookingStatusRequest{ActorID: 1, Status: "cancelled"})
		if !errors.Is(err, service.ErrNotBookingOwner) {
			t.Errorf("expected ErrNotBookingOwner, got %v", err)
		}
	})

	t.Run("student owner can cancel pending or approved booking", func(t *testing.T) {
		userRepo := &mockUserRepository{
			getByIDFunc: func(ctx context.Context, id int64) (*model.User, error) {
				return &model.User{ID: 1, Role: "student", IsActive: true}, nil
			},
		}
		for _, currentStatus := range []string{"pending", "approved"} {
			bookingRepo := &mockBookingRepository{
				getByIDFunc: func(ctx context.Context, id int64) (*model.Booking, error) {
					return &model.Booking{ID: id, UserID: 1, RoomID: 1, Status: currentStatus}, nil
				},
			}
			svc := service.NewBookingService(bookingRepo, userRepo, &mockBookingRoomRepository{})
			if err := svc.UpdateBookingStatus(ctx, 1, &model.UpdateBookingStatusRequest{ActorID: 1, Status: "cancelled"}); err != nil {
				t.Errorf("status %s: unexpected error %v", currentStatus, err)
			}
		}
	})

	t.Run("approver unassigned to room rejected", func(t *testing.T) {
		userRepo := &mockUserRepository{
			getByIDFunc: func(ctx context.Context, id int64) (*model.User, error) {
				return &model.User{ID: 2, Role: "approver", IsActive: true}, nil
			},
		}
		bookingRepo := &mockBookingRepository{
			getByIDFunc: func(ctx context.Context, id int64) (*model.Booking, error) {
				return &model.Booking{ID: id, UserID: 1, RoomID: 5, Status: "pending"}, nil
			},
			isApproverAssignedFunc: func(ctx context.Context, approverID, roomID int64) (bool, error) {
				return false, nil
			},
		}
		svc := service.NewBookingService(bookingRepo, userRepo, &mockBookingRoomRepository{})
		err := svc.UpdateBookingStatus(ctx, 1, &model.UpdateBookingStatusRequest{ActorID: 2, Status: "approved"})
		if !errors.Is(err, service.ErrApproverNotAssigned) {
			t.Errorf("expected ErrApproverNotAssigned, got %v", err)
		}
	})

	t.Run("assigned approver cannot change terminal rejected/cancelled status", func(t *testing.T) {
		userRepo := &mockUserRepository{
			getByIDFunc: func(ctx context.Context, id int64) (*model.User, error) {
				return &model.User{ID: 2, Role: "approver", IsActive: true}, nil
			},
		}
		for _, terminal := range []string{"rejected", "cancelled"} {
			bookingRepo := &mockBookingRepository{
				getByIDFunc: func(ctx context.Context, id int64) (*model.Booking, error) {
					return &model.Booking{ID: id, UserID: 1, RoomID: 5, Status: terminal}, nil
				},
				isApproverAssignedFunc: func(ctx context.Context, approverID, roomID int64) (bool, error) {
					return true, nil
				},
			}
			svc := service.NewBookingService(bookingRepo, userRepo, &mockBookingRoomRepository{})
			err := svc.UpdateBookingStatus(ctx, 1, &model.UpdateBookingStatusRequest{ActorID: 2, Status: "approved"})
			if !errors.Is(err, repository.ErrInvalidStatusTransition) {
				t.Errorf("terminal %s: expected ErrInvalidStatusTransition, got %v", terminal, err)
			}
		}
	})

	t.Run("assigned approver can approve pending booking", func(t *testing.T) {
		userRepo := &mockUserRepository{
			getByIDFunc: func(ctx context.Context, id int64) (*model.User, error) {
				return &model.User{ID: 2, Role: "approver", IsActive: true}, nil
			},
		}
		bookingRepo := &mockBookingRepository{
			getByIDFunc: func(ctx context.Context, id int64) (*model.Booking, error) {
				return &model.Booking{ID: id, UserID: 1, RoomID: 5, Status: "pending"}, nil
			},
			isApproverAssignedFunc: func(ctx context.Context, approverID, roomID int64) (bool, error) {
				return true, nil
			},
		}
		svc := service.NewBookingService(bookingRepo, userRepo, &mockBookingRoomRepository{})
		if err := svc.UpdateBookingStatus(ctx, 1, &model.UpdateBookingStatusRequest{ActorID: 2, Status: "approved"}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}
