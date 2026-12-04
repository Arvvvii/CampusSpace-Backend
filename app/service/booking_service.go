package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/Arvvvii/CampusSpace-Backend/app/model"
	"github.com/Arvvvii/CampusSpace-Backend/app/repository"
)

var (
	// ErrInvalidUserID menandakan ID pengguna tidak valid (<= 0).
	ErrInvalidUserID = errors.New("invalid user id")

	// ErrInvalidRoomID menandakan ID ruangan tidak valid (<= 0).
	ErrInvalidRoomID = errors.New("invalid room id")

	// ErrInvalidBookingID menandakan ID booking tidak valid (<= 0).
	ErrInvalidBookingID = errors.New("invalid booking id")

	// ErrPurposeRequired menandakan tujuan peminjaman kosong atau hanya spasi.
	ErrPurposeRequired = errors.New("purpose is required and cannot be empty")

	// ErrTimestampRequired menandakan waktu mulai atau waktu selesai bernilai kosong (zero time).
	ErrTimestampRequired = errors.New("start_time and end_time are required")

	// ErrInvalidTimeRange menandakan waktu mulai tidak lebih awal dari waktu selesai.
	ErrInvalidTimeRange = errors.New("start time must be before end time")

	// ErrInvalidStatus menandakan status booking yang diberikan tidak valid.
	ErrInvalidStatus = errors.New("invalid booking status (must be pending, approved, rejected, or cancelled)")

	// ErrNilBookingRequest menandakan request payload booking bernilai nil.
	ErrNilBookingRequest = errors.New("booking request payload cannot be nil")

	// ErrActorRequired menandakan ID aktor yang mengubah status tidak valid.
	ErrActorRequired = errors.New("actor id is required")

	// ErrUserInactive menandakan akun pengguna berstatus nonaktif.
	ErrUserInactive = errors.New("user account is inactive")

	// ErrForbiddenRole menandakan role pengguna tidak berhak melakukan operasi ini.
	ErrForbiddenRole = errors.New("user role is not authorized for this operation")

	// ErrForbiddenAction menandakan aksi status tidak diperbolehkan bagi role aktor.
	ErrForbiddenAction = errors.New("actor is not allowed to perform this status action")

	// ErrNotBookingOwner menandakan student mencoba membatalkan booking milik user lain.
	ErrNotBookingOwner = errors.New("student can only cancel their own booking")

	// ErrApproverNotAssigned menandakan approver tidak ditugaskan untuk mengelola ruangan tersebut.
	ErrApproverNotAssigned = errors.New("approver is not assigned to this room")

	// ErrIdempotencyKeyRequired menandakan header Idempotency-Key tidak dikirim atau kosong.
	ErrIdempotencyKeyRequired = errors.New("idempotency key is required")

	// ErrIdempotencyKeyTooLong menandakan panjang Idempotency-Key melebihi batas 128 karakter.
	ErrIdempotencyKeyTooLong = errors.New("idempotency key must not exceed 128 characters")
)

// approverRoomChecker memungkinkan pengecekan IsApproverAssigned tanpa memodifikasi kontrak repository di branch paralel.
type approverRoomChecker interface {
	IsApproverAssigned(ctx context.Context, approverID, roomID int64) (bool, error)
}

// BookingService mendefinisikan kontrak logika bisnis reservasi ruangan.
type BookingService interface {
	CreateBooking(ctx context.Context, req *model.CreateBookingRequest) (*model.Booking, error)
	CreateBookingWithIdempotency(ctx context.Context, req *model.CreateBookingRequest, idempotencyKey string) (*model.IdempotentBookingResult, error)
	GetBookingByID(ctx context.Context, id int64) (*model.Booking, error)
	GetAllBookings(ctx context.Context) ([]model.Booking, error)
	GetBookingsByUserID(ctx context.Context, userID int64) ([]model.Booking, error)
	GetBookingsByRoomID(ctx context.Context, roomID int64) ([]model.Booking, error)
	CheckRoomAvailability(ctx context.Context, roomID int64, startTime, endTime time.Time) (bool, error)
	UpdateBookingStatus(ctx context.Context, bookingID int64, req *model.UpdateBookingStatusRequest) error
	GetBookingLogs(ctx context.Context, bookingID int64) ([]model.BookingLog, error)
}

type bookingService struct {
	bookingRepo repository.BookingRepository
	userRepo    repository.UserRepository
	roomRepo    repository.RoomRepository
}

// NewBookingService membuat instance baru BookingService dengan dependency booking, user, dan room repository.
func NewBookingService(
	bookingRepo repository.BookingRepository,
	userRepo repository.UserRepository,
	roomRepo repository.RoomRepository,
) BookingService {
	return &bookingService{
		bookingRepo: bookingRepo,
		userRepo:    userRepo,
		roomRepo:    roomRepo,
	}
}

// validateCreateBooking memvalidasi aturan bisnis payload pengajuan reservasi.
func validateCreateBooking(req *model.CreateBookingRequest) error {
	if req == nil {
		return ErrNilBookingRequest
	}
	if req.UserID <= 0 {
		return ErrInvalidUserID
	}
	if req.RoomID <= 0 {
		return ErrInvalidRoomID
	}
	if strings.TrimSpace(req.Purpose) == "" {
		return ErrPurposeRequired
	}
	if req.StartTime.IsZero() || req.EndTime.IsZero() {
		return ErrTimestampRequired
	}
	if !req.StartTime.Before(req.EndTime) {
		return ErrInvalidTimeRange
	}
	return nil
}

// isValidBookingStatus memeriksa apakah status termasuk dalam nilai status yang dikenal.
func isValidBookingStatus(status string) bool {
	switch status {
	case "pending", "approved", "rejected", "cancelled":
		return true
	default:
		return false
	}
}

func (s *bookingService) CreateBooking(ctx context.Context, req *model.CreateBookingRequest) (*model.Booking, error) {
	if err := validateCreateBooking(req); err != nil {
		return nil, err
	}

	user, err := s.userRepo.GetByID(ctx, req.UserID)
	if err != nil {
		return nil, err
	}
	if !user.IsActive {
		return nil, ErrUserInactive
	}
	if user.Role != "student" {
		return nil, ErrForbiddenRole
	}

	room, err := s.roomRepo.GetByID(ctx, req.RoomID)
	if err != nil {
		return nil, err
	}
	if !room.IsActive {
		return nil, repository.ErrRoomNotActive
	}

	booking := &model.Booking{
		UserID:    req.UserID,
		RoomID:    req.RoomID,
		Purpose:   strings.TrimSpace(req.Purpose),
		StartTime: req.StartTime,
		EndTime:   req.EndTime,
		Status:    "pending",
	}

	initialLog := &model.BookingLog{
		ActorID:  req.UserID,
		ToStatus: "pending",
		Note:     nil,
	}

	if err := s.bookingRepo.CreateWithLock(ctx, booking, initialLog); err != nil {
		return nil, err
	}

	return booking, nil
}

// normalizedCreateBookingPayload memastikan urutan field JSON deterministik sebelum di-hash SHA-256.
type normalizedCreateBookingPayload struct {
	UserID    int64  `json:"user_id"`
	RoomID    int64  `json:"room_id"`
	Purpose   string `json:"purpose"`
	StartTime string `json:"start_time"`
	EndTime   string `json:"end_time"`
}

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

func (s *bookingService) CreateBookingWithIdempotency(
	ctx context.Context,
	req *model.CreateBookingRequest,
	idempotencyKey string,
) (*model.IdempotentBookingResult, error) {
	key := strings.TrimSpace(idempotencyKey)
	if key == "" {
		return nil, ErrIdempotencyKeyRequired
	}
	if len(key) > 128 {
		return nil, ErrIdempotencyKeyTooLong
	}

	if err := validateCreateBooking(req); err != nil {
		return nil, err
	}

	user, err := s.userRepo.GetByID(ctx, req.UserID)
	if err != nil {
		return nil, err
	}
	if !user.IsActive {
		return nil, ErrUserInactive
	}
	if user.Role != "student" {
		return nil, ErrForbiddenRole
	}

	room, err := s.roomRepo.GetByID(ctx, req.RoomID)
	if err != nil {
		return nil, err
	}
	if !room.IsActive {
		return nil, repository.ErrRoomNotActive
	}

	requestHash, err := computeCreateBookingHash(req)
	if err != nil {
		return nil, err
	}

	booking := &model.Booking{
		UserID:    req.UserID,
		RoomID:    req.RoomID,
		Purpose:   strings.TrimSpace(req.Purpose),
		StartTime: req.StartTime,
		EndTime:   req.EndTime,
		Status:    "pending",
	}

	initialLog := &model.BookingLog{
		ActorID:  req.UserID,
		ToStatus: "pending",
		Note:     nil,
	}

	idemInput := &model.IdempotencyInput{
		Key:         key,
		Endpoint:    "POST /bookings/",
		RequestHash: requestHash,
		TTL:         24 * time.Hour,
	}

	buildResponse := func(created *model.Booking) (int, []byte, error) {
		body, marshalErr := json.Marshal(model.APIResponseEnvelope{
			Success: true,
			Message: "Reservasi berhasil diajukan",
			Data:    created,
			Errors:  nil,
		})
		if marshalErr != nil {
			return 0, nil, marshalErr
		}
		return 201, body, nil
	}

	return s.bookingRepo.CreateWithLockAndIdempotency(ctx, booking, initialLog, idemInput, buildResponse)
}

func (s *bookingService) GetBookingByID(ctx context.Context, id int64) (*model.Booking, error) {
	if id <= 0 {
		return nil, ErrInvalidBookingID
	}
	return s.bookingRepo.GetByID(ctx, id)
}

func (s *bookingService) GetAllBookings(ctx context.Context) ([]model.Booking, error) {
	return s.bookingRepo.GetAll(ctx)
}

func (s *bookingService) GetBookingsByUserID(ctx context.Context, userID int64) ([]model.Booking, error) {
	if userID <= 0 {
		return nil, ErrInvalidUserID
	}
	return s.bookingRepo.GetByUserID(ctx, userID)
}

func (s *bookingService) GetBookingsByRoomID(ctx context.Context, roomID int64) ([]model.Booking, error) {
	if roomID <= 0 {
		return nil, ErrInvalidRoomID
	}
	return s.bookingRepo.GetByRoomID(ctx, roomID)
}

func (s *bookingService) CheckRoomAvailability(ctx context.Context, roomID int64, startTime, endTime time.Time) (bool, error) {
	if roomID <= 0 {
		return false, ErrInvalidRoomID
	}
	if startTime.IsZero() || endTime.IsZero() {
		return false, ErrTimestampRequired
	}
	if !startTime.Before(endTime) {
		return false, ErrInvalidTimeRange
	}

	room, err := s.roomRepo.GetByID(ctx, roomID)
	if err != nil {
		return false, err
	}
	if !room.IsActive {
		return false, repository.ErrRoomNotActive
	}

	return s.bookingRepo.CheckAvailability(ctx, roomID, startTime, endTime)
}

func (s *bookingService) UpdateBookingStatus(ctx context.Context, bookingID int64, req *model.UpdateBookingStatusRequest) error {
	if bookingID <= 0 {
		return ErrInvalidBookingID
	}
	if req == nil {
		return ErrNilBookingRequest
	}
	if req.ActorID <= 0 {
		return ErrActorRequired
	}
	if !isValidBookingStatus(req.Status) {
		return ErrInvalidStatus
	}

	actor, err := s.userRepo.GetByID(ctx, req.ActorID)
	if err != nil {
		return err
	}
	if !actor.IsActive {
		return ErrUserInactive
	}
	if actor.Role == "admin" {
		return ErrForbiddenRole
	}

	booking, err := s.bookingRepo.GetByID(ctx, bookingID)
	if err != nil {
		return err
	}

	switch actor.Role {
	case "student":
		if req.Status != "cancelled" {
			return ErrForbiddenAction
		}
		if booking.UserID != actor.ID {
			return ErrNotBookingOwner
		}
		if booking.Status != "pending" && booking.Status != "approved" {
			return repository.ErrInvalidStatusTransition
		}
	case "approver":
		if req.Status != "approved" && req.Status != "rejected" {
			return ErrForbiddenAction
		}
		checker, ok := any(s.bookingRepo).(approverRoomChecker)
		if !ok {
			return errors.New("approver assignment checker is not implemented in repository")
		}
		assigned, err := checker.IsApproverAssigned(ctx, actor.ID, booking.RoomID)
		if err != nil {
			return err
		}
		if !assigned {
			return ErrApproverNotAssigned
		}
		if booking.Status != "pending" {
			return repository.ErrInvalidStatusTransition
		}
	default:
		return ErrForbiddenRole
	}

	logEntry := &model.BookingLog{
		ActorID:  req.ActorID,
		ToStatus: req.Status,
		Note:     req.Note,
	}

	return s.bookingRepo.UpdateStatus(ctx, bookingID, req.Status, logEntry)
}

func (s *bookingService) GetBookingLogs(ctx context.Context, bookingID int64) ([]model.BookingLog, error) {
	if bookingID <= 0 {
		return nil, ErrInvalidBookingID
	}
	if _, err := s.bookingRepo.GetByID(ctx, bookingID); err != nil {
		return nil, err
	}
	return s.bookingRepo.GetLogsByBookingID(ctx, bookingID)
}
