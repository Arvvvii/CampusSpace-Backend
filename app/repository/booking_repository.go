package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Arvvvii/CampusSpace-Backend/app/model"
)

var (
	// ErrBookingNotFound dikembalikan ketika data booking tidak ditemukan.
	ErrBookingNotFound = errors.New("booking not found")

	// ErrBookingConflict dikembalikan ketika jadwal reservasi bertabrakan dengan booking lain yang aktif.
	ErrBookingConflict = errors.New("room is already booked for the requested time slot")

	// ErrRoomNotActive dikembalikan ketika ruangan berstatus nonaktif saat mencoba melakukan reservasi.
	ErrRoomNotActive = errors.New("room is not active")

	// ErrUserNotActive dikembalikan ketika akun pengguna berstatus nonaktif.
	ErrUserNotActive = errors.New("user account is not active")

	// ErrInvalidStatusTransition dikembalikan ketika transisi status booking tidak valid atau melanggar aturan status.
	ErrInvalidStatusTransition = errors.New("invalid booking status transition")

	// ErrInvalidInitialStatus dikembalikan ketika booking baru dibuat dengan status awal selain pending.
	ErrInvalidInitialStatus = errors.New("initial booking status must be pending")

	// ErrBookingLogRequired dikembalikan ketika audit log wajib tidak disertakan pada operasi mutasi booking.
	ErrBookingLogRequired = errors.New("booking log is required")

	// ErrInvalidBookingData dikembalikan ketika data booking melanggar batasan integritas atau tidak valid.
	ErrInvalidBookingData = errors.New("invalid booking data")

	// ErrIdempotencyKeyConflict dikembalikan ketika Idempotency-Key yang sama dipakai dengan payload berbeda.
	ErrIdempotencyKeyConflict = errors.New("idempotency key already used with different request payload")
)

// BookingRepository mendefinisikan kontrak operasi akses data tabel bookings, booking_logs, approver_rooms, dan idempotency_keys pada PostgreSQL.
type BookingRepository interface {
	CreateWithLock(ctx context.Context, booking *model.Booking, initialLog *model.BookingLog) error
	CreateWithLockAndIdempotency(
		ctx context.Context,
		booking *model.Booking,
		initialLog *model.BookingLog,
		idem *model.IdempotencyInput,
		buildResponse func(created *model.Booking) (status int, body []byte, err error),
	) (*model.IdempotentBookingResult, error)
	GetByID(ctx context.Context, id int64) (*model.Booking, error)
	GetAll(ctx context.Context) ([]model.Booking, error)
	GetByUserID(ctx context.Context, userID int64) ([]model.Booking, error)
	GetByRoomID(ctx context.Context, roomID int64) ([]model.Booking, error)
	CheckAvailability(ctx context.Context, roomID int64, startTime, endTime time.Time, excludeBookingID ...int64) (bool, error)
	UpdateStatus(ctx context.Context, bookingID int64, toStatus string, log *model.BookingLog) error
	GetLogsByBookingID(ctx context.Context, bookingID int64) ([]model.BookingLog, error)
	IsApproverAssigned(ctx context.Context, approverID, roomID int64) (bool, error)
}

type bookingRepository struct {
	db *sql.DB
}

// NewBookingRepository membuat instance baru BookingRepository dengan dependency *sql.DB.
func NewBookingRepository(db *sql.DB) BookingRepository {
	return &bookingRepository{db: db}
}

func mapBookingConstraintError(err error, fkError error) error {
	if err == nil {
		return nil
	}

	var stateErr sqlStateGetter
	if errors.As(err, &stateErr) {
		switch stateErr.SQLState() {
		case "23503":
			if fkError != nil {
				return fmt.Errorf("%w: %v", fkError, err)
			}
			return fmt.Errorf("%w: %v", ErrInvalidBookingData, err)
		case "23514":
			return fmt.Errorf("%w: %v", ErrInvalidBookingData, err)
		}
	}

	return err
}

func scanBookingRow(scanner interface{ Scan(dest ...any) error }) (model.Booking, error) {
	var booking model.Booking
	err := scanner.Scan(
		&booking.ID,
		&booking.UserID,
		&booking.RoomID,
		&booking.Purpose,
		&booking.StartTime,
		&booking.EndTime,
		&booking.Status,
		&booking.CreatedAt,
		&booking.UpdatedAt,
	)
	return booking, err
}

func scanBookings(rows *sql.Rows) ([]model.Booking, error) {
	bookings := make([]model.Booking, 0)
	for rows.Next() {
		booking, err := scanBookingRow(rows)
		if err != nil {
			return nil, err
		}
		bookings = append(bookings, booking)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return bookings, nil
}

func validateBookingAndInitialLog(booking *model.Booking, initialLog *model.BookingLog) error {
	if booking == nil ||
		booking.UserID <= 0 ||
		booking.RoomID <= 0 ||
		strings.TrimSpace(booking.Purpose) == "" ||
		booking.StartTime.IsZero() ||
		booking.EndTime.IsZero() ||
		!booking.StartTime.Before(booking.EndTime) {
		return ErrInvalidBookingData
	}

	if booking.Status == "" {
		booking.Status = "pending"
	}
	if booking.Status != "pending" {
		return ErrInvalidInitialStatus
	}

	if initialLog == nil {
		return ErrBookingLogRequired
	}
	if initialLog.ActorID <= 0 {
		return ErrInvalidBookingData
	}
	if initialLog.ToStatus == "" {
		initialLog.ToStatus = "pending"
	}
	if initialLog.ToStatus != "pending" || initialLog.FromStatus != nil {
		return ErrInvalidInitialStatus
	}

	return nil
}

// createBookingInTx menjalankan lock user/ruangan, cek bentrok jadwal, insert booking, dan insert initial log dalam satu transaksi.
func createBookingInTx(ctx context.Context, tx *sql.Tx, booking *model.Booking, initialLog *model.BookingLog) error {
	// 1. Kunci baris user secara shared untuk memastikan user ada, aktif, dan berperan student
	var userActive bool
	var userRole string
	lockUserQuery := `
		SELECT is_active, role
		FROM users
		WHERE id = $1
		FOR SHARE
	`
	err := tx.QueryRowContext(ctx, lockUserQuery, booking.UserID).Scan(&userActive, &userRole)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrUserNotFound
		}
		return err
	}
	if !userActive {
		return ErrUserNotActive
	}
	if userRole != "student" {
		return ErrInvalidUserRole
	}

	// 2. Kunci baris ruangan dengan SELECT ... FOR UPDATE untuk mencegah race condition
	var roomID int64
	var roomActive bool
	lockRoomQuery := `
		SELECT id, is_active
		FROM rooms
		WHERE id = $1
		FOR UPDATE
	`
	err = tx.QueryRowContext(ctx, lockRoomQuery, booking.RoomID).Scan(&roomID, &roomActive)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrRoomNotFound
		}
		return err
	}
	if !roomActive {
		return ErrRoomNotActive
	}

	// 3. Periksa apakah ada booking berstatus pending atau approved yang bertabrakan waktu
	conflictQuery := `
		SELECT id
		FROM bookings
		WHERE room_id = $1
		  AND status IN ('pending', 'approved')
		  AND start_time < $3
		  AND end_time > $2
		LIMIT 1
	`
	var existingID int64
	err = tx.QueryRowContext(ctx, conflictQuery, booking.RoomID, booking.StartTime, booking.EndTime).Scan(&existingID)
	if err == nil {
		return ErrBookingConflict
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	// 4. Simpan booking baru
	booking.Purpose = strings.TrimSpace(booking.Purpose)
	insertBookingQuery := `
		INSERT INTO bookings (user_id, room_id, purpose, start_time, end_time, status)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, created_at, updated_at
	`
	err = tx.QueryRowContext(
		ctx,
		insertBookingQuery,
		booking.UserID,
		booking.RoomID,
		booking.Purpose,
		booking.StartTime,
		booking.EndTime,
		booking.Status,
	).Scan(&booking.ID, &booking.CreatedAt, &booking.UpdatedAt)
	if err != nil {
		return mapBookingConstraintError(err, ErrInvalidBookingData)
	}

	// 5. Simpan initial log wajib pada tabel booking_logs
	initialLog.BookingID = booking.ID
	insertLogQuery := `
		INSERT INTO booking_logs (booking_id, actor_id, from_status, to_status, note)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, created_at
	`
	err = tx.QueryRowContext(
		ctx,
		insertLogQuery,
		initialLog.BookingID,
		initialLog.ActorID,
		initialLog.FromStatus,
		initialLog.ToStatus,
		initialLog.Note,
	).Scan(&initialLog.ID, &initialLog.CreatedAt)
	if err != nil {
		return mapBookingConstraintError(err, ErrUserNotFound)
	}

	return nil
}

// CreateWithLock mengeksekusi transaksi atomic pencegahan double-booking dengan row-level lock pada ruangan dan verifikasi user aktif.
func (r *bookingRepository) CreateWithLock(ctx context.Context, booking *model.Booking, initialLog *model.BookingLog) error {
	if err := validateBookingAndInitialLog(booking, initialLog); err != nil {
		return err
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := createBookingInTx(ctx, tx, booking, initialLog); err != nil {
		return err
	}

	return tx.Commit()
}

// CreateWithLockAndIdempotency mengeksekusi pembuatan booking atomik dengan perlindungan Idempotency-Key di PostgreSQL.
func (r *bookingRepository) CreateWithLockAndIdempotency(
	ctx context.Context,
	booking *model.Booking,
	initialLog *model.BookingLog,
	idem *model.IdempotencyInput,
	buildResponse func(created *model.Booking) (status int, body []byte, err error),
) (*model.IdempotentBookingResult, error) {
	if err := validateBookingAndInitialLog(booking, initialLog); err != nil {
		return nil, err
	}
	if idem == nil || strings.TrimSpace(idem.Key) == "" || len(strings.TrimSpace(idem.Key)) > 128 || len(strings.TrimSpace(idem.RequestHash)) != 64 {
		return nil, ErrInvalidBookingData
	}

	key := strings.TrimSpace(idem.Key)
	endpoint := strings.TrimSpace(idem.Endpoint)
	if endpoint == "" {
		endpoint = "POST /bookings/"
	}
	ttlSeconds := int64(idem.TTL.Seconds())
	if ttlSeconds <= 0 {
		ttlSeconds = int64((24 * time.Hour).Seconds())
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	// 1. Klaim Idempotency-Key secara atomik (ON CONFLICT DO NOTHING + SELECT FOR UPDATE bila bentrok)
	var idemID int64
	claimQuery := `
		INSERT INTO idempotency_keys (user_id, endpoint, idempotency_key, request_hash, expires_at)
		VALUES ($1, $2, $3, $4, NOW() + ($5 * INTERVAL '1 second'))
		ON CONFLICT (user_id, endpoint, idempotency_key) DO NOTHING
		RETURNING id
	`

	for attempt := 0; attempt < 2; attempt++ {
		err = tx.QueryRowContext(ctx, claimQuery, booking.UserID, endpoint, key, idem.RequestHash, ttlSeconds).Scan(&idemID)
		if err == nil {
			break
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, mapBookingConstraintError(err, ErrUserNotFound)
		}

		// Key sudah ada: kunci barisnya agar request paralel menunggu hasil transaksi pertama
		var existingID int64
		var existingHash string
		var respStatus sql.NullInt64
		var respBody []byte
		var isExpired bool

		lockKeyQuery := `
			SELECT id, request_hash, response_status, response_body, (expires_at < NOW()) AS is_expired
			FROM idempotency_keys
			WHERE user_id = $1 AND endpoint = $2 AND idempotency_key = $3
			FOR UPDATE
		`
		err = tx.QueryRowContext(ctx, lockKeyQuery, booking.UserID, endpoint, key).Scan(
			&existingID,
			&existingHash,
			&respStatus,
			&respBody,
			&isExpired,
		)
		if errors.Is(err, sql.ErrNoRows) {
			// Transaksi paralel sebelumnya rollback, ulangi klaim key
			continue
		}
		if err != nil {
			return nil, err
		}

		// Jika key masih aktif (belum kedaluwarsa)
		if !isExpired {
			if existingHash != idem.RequestHash {
				return nil, ErrIdempotencyKeyConflict
			}
			if !respStatus.Valid || len(respBody) == 0 {
				return nil, ErrIdempotencyKeyConflict
			}
			return &model.IdempotentBookingResult{
				Replayed:       true,
				ResponseStatus: int(respStatus.Int64),
				ResponseBody:   json.RawMessage(respBody),
			}, nil
		}

		// Jika key sudah kedaluwarsa (expires_at < NOW()): perbarui baris terkunci secara in-place
		resetExpiredQuery := `
			UPDATE idempotency_keys
			SET request_hash = $1,
			    response_status = NULL,
			    response_body = NULL,
			    created_at = NOW(),
			    expires_at = NOW() + ($2 * INTERVAL '1 second')
			WHERE id = $3
		`
		if _, err := tx.ExecContext(ctx, resetExpiredQuery, idem.RequestHash, ttlSeconds, existingID); err != nil {
			return nil, err
		}
		idemID = existingID
		break
	}

	if idemID == 0 {
		return nil, ErrIdempotencyKeyConflict
	}

	// 2. Buat booking + initial log dalam transaksi yang sama
	if err := createBookingInTx(ctx, tx, booking, initialLog); err != nil {
		return nil, err
	}

	// 3. Bangun response JSONB yang netral terhadap Fiber
	var responseStatus int
	var responseBody []byte
	if buildResponse != nil {
		responseStatus, responseBody, err = buildResponse(booking)
		if err != nil {
			return nil, err
		}
	} else {
		responseStatus = 201
		responseBody, err = json.Marshal(model.APIResponseEnvelope{
			Success: true,
			Message: "Reservasi berhasil diajukan",
			Data:    booking,
			Errors:  nil,
		})
		if err != nil {
			return nil, err
		}
	}

	// 4. Simpan response_status & response_body sebelum COMMIT
	saveResponseQuery := `
		UPDATE idempotency_keys
		SET response_status = $1,
		    response_body = $2::jsonb
		WHERE id = $3
	`
	if _, err := tx.ExecContext(ctx, saveResponseQuery, responseStatus, string(responseBody), idemID); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return &model.IdempotentBookingResult{
		Booking:        booking,
		Replayed:       false,
		ResponseStatus: responseStatus,
		ResponseBody:   json.RawMessage(responseBody),
	}, nil
}

// GetByID mengambil satu data booking berdasarkan ID.
func (r *bookingRepository) GetByID(ctx context.Context, id int64) (*model.Booking, error) {
	query := `
		SELECT id, user_id, room_id, purpose, start_time, end_time, status, created_at, updated_at
		FROM bookings
		WHERE id = $1
	`

	booking, err := scanBookingRow(r.db.QueryRowContext(ctx, query, id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrBookingNotFound
		}
		return nil, err
	}

	return &booking, nil
}

// GetAll mengambil seluruh daftar booking diurutkan berdasarkan ID ascending.
func (r *bookingRepository) GetAll(ctx context.Context) ([]model.Booking, error) {
	query := `
		SELECT id, user_id, room_id, purpose, start_time, end_time, status, created_at, updated_at
		FROM bookings
		ORDER BY id ASC
	`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanBookings(rows)
}

// GetByUserID mengambil seluruh daftar booking milik pengguna tertentu.
func (r *bookingRepository) GetByUserID(ctx context.Context, userID int64) ([]model.Booking, error) {
	query := `
		SELECT id, user_id, room_id, purpose, start_time, end_time, status, created_at, updated_at
		FROM bookings
		WHERE user_id = $1
		ORDER BY id DESC
	`

	rows, err := r.db.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanBookings(rows)
}

// GetByRoomID mengambil daftar booking untuk suatu ruangan diurutkan berdasarkan start_time ascending.
func (r *bookingRepository) GetByRoomID(ctx context.Context, roomID int64) ([]model.Booking, error) {
	query := `
		SELECT id, user_id, room_id, purpose, start_time, end_time, status, created_at, updated_at
		FROM bookings
		WHERE room_id = $1
		ORDER BY start_time ASC
	`

	rows, err := r.db.QueryContext(ctx, query, roomID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanBookings(rows)
}

// CheckAvailability memeriksa apakah suatu ruangan tersedia (tidak ada bentrok jadwal dengan status pending/approved).
func (r *bookingRepository) CheckAvailability(ctx context.Context, roomID int64, startTime, endTime time.Time, excludeBookingID ...int64) (bool, error) {
	var excludeID *int64
	if len(excludeBookingID) > 0 && excludeBookingID[0] > 0 {
		excludeID = &excludeBookingID[0]
	}

	query := `
		SELECT EXISTS (
			SELECT 1
			FROM bookings
			WHERE room_id = $1
			  AND status IN ('pending', 'approved')
			  AND start_time < $3
			  AND end_time > $2
			  AND ($4::bigint IS NULL OR id != $4)
		)
	`

	var conflictExists bool
	err := r.db.QueryRowContext(ctx, query, roomID, startTime, endTime, excludeID).Scan(&conflictExists)
	if err != nil {
		return false, err
	}

	return !conflictExists, nil
}

// UpdateStatus mengubah status booking, memperbarui updated_at, dan mencatat log audit ke booking_logs secara atomik dalam satu transaksi.
func (r *bookingRepository) UpdateStatus(ctx context.Context, bookingID int64, toStatus string, log *model.BookingLog) error {
	if bookingID <= 0 {
		return ErrInvalidBookingData
	}
	if log == nil {
		return ErrBookingLogRequired
	}
	if log.ActorID <= 0 {
		return ErrInvalidBookingData
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// 1. Kunci baris booking dengan SELECT ... FOR UPDATE untuk mencegah race condition (TOCTOU)
	var currentStatus string
	lockBookingQuery := `
		SELECT status
		FROM bookings
		WHERE id = $1
		FOR UPDATE
	`
	err = tx.QueryRowContext(ctx, lockBookingQuery, bookingID).Scan(&currentStatus)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrBookingNotFound
		}
		return err
	}

	// 2. Validasi konsistensi status dan proteksi status terminal
	if currentStatus == toStatus {
		return ErrInvalidStatusTransition
	}

	if currentStatus == "rejected" || currentStatus == "cancelled" {
		return ErrInvalidStatusTransition
	}

	switch currentStatus {
	case "pending":
		if toStatus != "approved" && toStatus != "rejected" && toStatus != "cancelled" {
			return ErrInvalidStatusTransition
		}
	case "approved":
		if toStatus != "cancelled" {
			return ErrInvalidStatusTransition
		}
	default:
		return ErrInvalidStatusTransition
	}

	// Jika log menyertakan status asal yang diharapkan (optimistic check), verifikasi kesesuaiannya dengan status aktual di basis data
	if log.FromStatus != nil && *log.FromStatus != "" && *log.FromStatus != currentStatus {
		return ErrInvalidStatusTransition
	}

	// 3. Perbarui status booking dan timestamp updated_at
	updateQuery := `
		UPDATE bookings
		SET status = $1,
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = $2
	`
	_, err = tx.ExecContext(ctx, updateQuery, toStatus, bookingID)
	if err != nil {
		return mapBookingConstraintError(err, ErrInvalidBookingData)
	}

	// 4. Catat audit trail ke booking_logs
	log.BookingID = bookingID
	log.FromStatus = &currentStatus
	log.ToStatus = toStatus
	insertLogQuery := `
		INSERT INTO booking_logs (booking_id, actor_id, from_status, to_status, note)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, created_at
	`
	err = tx.QueryRowContext(
		ctx,
		insertLogQuery,
		log.BookingID,
		log.ActorID,
		log.FromStatus,
		log.ToStatus,
		log.Note,
	).Scan(&log.ID, &log.CreatedAt)
	if err != nil {
		return mapBookingConstraintError(err, ErrUserNotFound)
	}

	return tx.Commit()
}

// GetLogsByBookingID mengambil riwayat kronologis perubahan status booking setelah memverifikasi keberadaan booking.
func (r *bookingRepository) GetLogsByBookingID(ctx context.Context, bookingID int64) ([]model.BookingLog, error) {
	var exists bool
	existsQuery := `SELECT EXISTS (SELECT 1 FROM bookings WHERE id = $1)`
	if err := r.db.QueryRowContext(ctx, existsQuery, bookingID).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, ErrBookingNotFound
	}

	query := `
		SELECT id, booking_id, actor_id, from_status, to_status, note, created_at
		FROM booking_logs
		WHERE booking_id = $1
		ORDER BY created_at ASC, id ASC
	`

	rows, err := r.db.QueryContext(ctx, query, bookingID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	logs := make([]model.BookingLog, 0)
	for rows.Next() {
		var logEntry model.BookingLog
		err := rows.Scan(
			&logEntry.ID,
			&logEntry.BookingID,
			&logEntry.ActorID,
			&logEntry.FromStatus,
			&logEntry.ToStatus,
			&logEntry.Note,
			&logEntry.CreatedAt,
		)
		if err != nil {
			return nil, err
		}
		logs = append(logs, logEntry)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return logs, nil
}

// IsApproverAssigned memeriksa apakah approver ditugaskan untuk mengelola ruangan tertentu pada tabel approver_rooms.
func (r *bookingRepository) IsApproverAssigned(ctx context.Context, approverID, roomID int64) (bool, error) {
	query := `
		SELECT EXISTS (
			SELECT 1
			FROM approver_rooms
			WHERE approver_id = $1
			  AND room_id = $2
		)
	`

	var assigned bool
	err := r.db.QueryRowContext(ctx, query, approverID, roomID).Scan(&assigned)
	if err != nil {
		return false, err
	}

	return assigned, nil
}
