package route

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/Arvvvii/CampusSpace-Backend/app/model"
	"github.com/Arvvvii/CampusSpace-Backend/app/repository"
	"github.com/Arvvvii/CampusSpace-Backend/app/service"
)

// BookingHandler menangani permintaan HTTP terkait reservasi ruangan.
type BookingHandler struct {
	service service.BookingService
}

// NewBookingHandler membuat instance BookingHandler baru.
func NewBookingHandler(svc service.BookingService) *BookingHandler {
	return &BookingHandler{service: svc}
}

// RegisterBookingRoutes mendaftarkan endpoint booking pada router Fiber.
func RegisterBookingRoutes(router fiber.Router, svc service.BookingService) {
	h := NewBookingHandler(svc)
	bookings := router.Group("/bookings")

	bookings.Get("/availability", h.CheckAvailability)
	bookings.Get("/", h.GetAllBookings)
	bookings.Get("/:id", h.GetBookingByID)
	bookings.Get("/:id/logs", h.GetBookingLogs)
	bookings.Post("/", h.CreateBooking)
	bookings.Patch("/:id/status", h.UpdateBookingStatus)
}

// resolveActorID membaca identitas aktor dari request context (Locals) bila tersedia.
// Fallback ke nilai body bersifat sementara untuk pengujian sebelum auth middleware diterapkan (bukan untuk produksi).
func resolveActorID(c *fiber.Ctx, bodyID int64) int64 {
	if val := c.Locals("user_id"); val != nil {
		switch v := val.(type) {
		case int64:
			if v > 0 {
				return v
			}
		case int:
			if v > 0 {
				return int64(v)
			}
		}
	}
	return bodyID
}

// CreateBooking menangani pengajuan reservasi baru (POST /bookings) dengan header wajib Idempotency-Key.
func (h *BookingHandler) CreateBooking(c *fiber.Ctx) error {
	idempotencyKey := strings.TrimSpace(c.Get("Idempotency-Key"))
	if idempotencyKey == "" {
		return jsonError(c, fiber.StatusBadRequest, "Header Idempotency-Key wajib diisi", nil)
	}
	if len(idempotencyKey) > 128 {
		return jsonError(c, fiber.StatusBadRequest, "Header Idempotency-Key maksimal 128 karakter", nil)
	}

	var req model.CreateBookingRequest
	if err := c.BodyParser(&req); err != nil {
		return jsonError(c, fiber.StatusBadRequest, "Format JSON tidak valid", nil)
	}

	req.UserID = resolveActorID(c, req.UserID)

	result, err := h.service.CreateBookingWithIdempotency(c.Context(), &req, idempotencyKey)
	if err != nil {
		if errors.Is(err, service.ErrIdempotencyKeyRequired) ||
			errors.Is(err, service.ErrIdempotencyKeyTooLong) {
			return jsonError(c, fiber.StatusBadRequest, "Header Idempotency-Key tidak valid", err.Error())
		}
		if errors.Is(err, service.ErrInvalidUserID) ||
			errors.Is(err, service.ErrInvalidRoomID) ||
			errors.Is(err, service.ErrPurposeRequired) ||
			errors.Is(err, service.ErrTimestampRequired) ||
			errors.Is(err, service.ErrInvalidTimeRange) ||
			errors.Is(err, service.ErrNilBookingRequest) {
			return jsonError(c, fiber.StatusUnprocessableEntity, "Validasi pengajuan reservasi gagal", err.Error())
		}
		if errors.Is(err, service.ErrUserInactive) ||
			errors.Is(err, service.ErrForbiddenRole) {
			return jsonError(c, fiber.StatusForbidden, "Akses ditolak untuk mengajukan reservasi", err.Error())
		}
		if errors.Is(err, repository.ErrUserNotFound) {
			return jsonError(c, fiber.StatusNotFound, "Pengguna tidak ditemukan", nil)
		}
		if errors.Is(err, repository.ErrRoomNotFound) {
			return jsonError(c, fiber.StatusNotFound, "Ruangan tidak ditemukan", nil)
		}
		if errors.Is(err, repository.ErrRoomNotActive) {
			return jsonError(c, fiber.StatusConflict, "Ruangan berstatus nonaktif dan tidak dapat dipesan", nil)
		}
		if errors.Is(err, repository.ErrIdempotencyKeyConflict) {
			return jsonError(c, fiber.StatusConflict, "Idempotency-Key sudah digunakan dengan payload yang berbeda", nil)
		}
		if errors.Is(err, repository.ErrBookingConflict) {
			return jsonError(c, fiber.StatusConflict, "Jadwal reservasi bertabrakan dengan reservasi lain", nil)
		}
		return jsonError(c, fiber.StatusInternalServerError, "Gagal membuat reservasi", nil)
	}

	if result.Replayed {
		c.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSONCharsetUTF8)
		return c.Status(result.ResponseStatus).Send(result.ResponseBody)
	}

	return jsonSuccess(c, fiber.StatusCreated, "Reservasi berhasil diajukan", result.Booking)
}

// CheckAvailability memeriksa apakah ruangan tersedia pada rentang waktu tertentu (GET /bookings/availability).
func (h *BookingHandler) CheckAvailability(c *fiber.Ctx) error {
	roomIDStr := c.Query("room_id")
	startStr := c.Query("start_time")
	endStr := c.Query("end_time")

	roomID, err := strconv.ParseInt(roomIDStr, 10, 64)
	if err != nil || roomID <= 0 {
		return jsonError(c, fiber.StatusBadRequest, "Parameter room_id tidak valid", nil)
	}

	startTime, err := time.Parse(time.RFC3339, startStr)
	if err != nil {
		return jsonError(c, fiber.StatusBadRequest, "Format start_time harus RFC3339 (contoh: 2026-11-20T09:00:00Z)", nil)
	}

	endTime, err := time.Parse(time.RFC3339, endStr)
	if err != nil {
		return jsonError(c, fiber.StatusBadRequest, "Format end_time harus RFC3339 (contoh: 2026-11-20T11:00:00Z)", nil)
	}

	available, err := h.service.CheckRoomAvailability(c.Context(), roomID, startTime, endTime)
	if err != nil {
		if errors.Is(err, service.ErrInvalidRoomID) ||
			errors.Is(err, service.ErrTimestampRequired) ||
			errors.Is(err, service.ErrInvalidTimeRange) {
			return jsonError(c, fiber.StatusUnprocessableEntity, "Validasi rentang waktu gagal", err.Error())
		}
		if errors.Is(err, repository.ErrRoomNotFound) {
			return jsonError(c, fiber.StatusNotFound, "Ruangan tidak ditemukan", nil)
		}
		if errors.Is(err, repository.ErrRoomNotActive) {
			return jsonError(c, fiber.StatusConflict, "Ruangan berstatus nonaktif", nil)
		}
		return jsonError(c, fiber.StatusInternalServerError, "Gagal memeriksa ketersediaan ruangan", nil)
	}

	message := "Ruangan tersedia untuk rentang waktu yang diminta"
	if !available {
		message = "Ruangan tidak tersedia (sudah dipesan pada rentang waktu tersebut)"
	}

	return jsonSuccess(c, fiber.StatusOK, message, fiber.Map{
		"room_id":   roomID,
		"available": available,
	})
}

// GetAllBookings mengambil daftar booking dengan filter opsional tunggal (?user_id=1 atau ?room_id=2).
func (h *BookingHandler) GetAllBookings(c *fiber.Ctx) error {
	queryArgs := c.Request().URI().QueryArgs()
	hasUserID := queryArgs.Has("user_id")
	hasRoomID := queryArgs.Has("room_id")

	if hasUserID && hasRoomID {
		return jsonError(c, fiber.StatusBadRequest, "Parameter user_id dan room_id tidak boleh dikirim bersamaan", nil)
	}

	if hasUserID {
		userID, err := strconv.ParseInt(c.Query("user_id"), 10, 64)
		if err != nil || userID <= 0 {
			return jsonError(c, fiber.StatusBadRequest, "Parameter user_id tidak valid", nil)
		}

		bookings, err := h.service.GetBookingsByUserID(c.Context(), userID)
		if err != nil {
			return jsonError(c, fiber.StatusInternalServerError, "Gagal mengambil daftar reservasi pengguna", nil)
		}
		return jsonSuccess(c, fiber.StatusOK, "Daftar reservasi pengguna berhasil diambil", bookings)
	}

	if hasRoomID {
		roomID, err := strconv.ParseInt(c.Query("room_id"), 10, 64)
		if err != nil || roomID <= 0 {
			return jsonError(c, fiber.StatusBadRequest, "Parameter room_id tidak valid", nil)
		}

		bookings, err := h.service.GetBookingsByRoomID(c.Context(), roomID)
		if err != nil {
			return jsonError(c, fiber.StatusInternalServerError, "Gagal mengambil daftar reservasi ruangan", nil)
		}
		return jsonSuccess(c, fiber.StatusOK, "Daftar reservasi ruangan berhasil diambil", bookings)
	}

	bookings, err := h.service.GetAllBookings(c.Context())
	if err != nil {
		return jsonError(c, fiber.StatusInternalServerError, "Gagal mengambil seluruh data reservasi", nil)
	}

	return jsonSuccess(c, fiber.StatusOK, "Daftar seluruh reservasi berhasil diambil", bookings)
}

// GetBookingByID mengambil detail satu booking berdasarkan ID (GET /bookings/:id).
func (h *BookingHandler) GetBookingByID(c *fiber.Ctx) error {
	idParam := c.Params("id")
	id, err := strconv.ParseInt(idParam, 10, 64)
	if err != nil || id <= 0 {
		return jsonError(c, fiber.StatusBadRequest, "ID booking tidak valid", nil)
	}

	booking, err := h.service.GetBookingByID(c.Context(), id)
	if err != nil {
		if errors.Is(err, repository.ErrBookingNotFound) {
			return jsonError(c, fiber.StatusNotFound, "Data reservasi tidak ditemukan", nil)
		}
		return jsonError(c, fiber.StatusInternalServerError, "Gagal mengambil data reservasi", nil)
	}

	return jsonSuccess(c, fiber.StatusOK, "Detail reservasi berhasil diambil", booking)
}

// UpdateBookingStatus memperbarui status reservasi (PATCH /bookings/:id/status).
func (h *BookingHandler) UpdateBookingStatus(c *fiber.Ctx) error {
	idParam := c.Params("id")
	id, err := strconv.ParseInt(idParam, 10, 64)
	if err != nil || id <= 0 {
		return jsonError(c, fiber.StatusBadRequest, "ID booking tidak valid", nil)
	}

	var req model.UpdateBookingStatusRequest
	if err := c.BodyParser(&req); err != nil {
		return jsonError(c, fiber.StatusBadRequest, "Format JSON tidak valid", nil)
	}

	req.ActorID = resolveActorID(c, req.ActorID)

	if err := h.service.UpdateBookingStatus(c.Context(), id, &req); err != nil {
		if errors.Is(err, service.ErrInvalidBookingID) ||
			errors.Is(err, service.ErrInvalidStatus) ||
			errors.Is(err, service.ErrActorRequired) ||
			errors.Is(err, service.ErrNilBookingRequest) {
			return jsonError(c, fiber.StatusUnprocessableEntity, "Validasi pembaruan status gagal", err.Error())
		}
		if errors.Is(err, service.ErrUserInactive) ||
			errors.Is(err, service.ErrForbiddenRole) ||
			errors.Is(err, service.ErrForbiddenAction) ||
			errors.Is(err, service.ErrNotBookingOwner) ||
			errors.Is(err, service.ErrApproverNotAssigned) {
			return jsonError(c, fiber.StatusForbidden, "Akses ditolak untuk mengubah status reservasi", err.Error())
		}
		if errors.Is(err, repository.ErrUserNotFound) {
			return jsonError(c, fiber.StatusNotFound, "Pengguna aktor tidak ditemukan", nil)
		}
		if errors.Is(err, repository.ErrBookingNotFound) {
			return jsonError(c, fiber.StatusNotFound, "Data reservasi tidak ditemukan", nil)
		}
		if errors.Is(err, repository.ErrInvalidStatusTransition) {
			return jsonError(c, fiber.StatusConflict, "Transisi status reservasi tidak diizinkan", nil)
		}
		return jsonError(c, fiber.StatusInternalServerError, "Gagal memperbarui status reservasi", nil)
	}

	return jsonSuccess(c, fiber.StatusOK, "Status reservasi berhasil diperbarui", nil)
}

// GetBookingLogs mengambil riwayat kronologis audit log status reservasi (GET /bookings/:id/logs).
func (h *BookingHandler) GetBookingLogs(c *fiber.Ctx) error {
	idParam := c.Params("id")
	id, err := strconv.ParseInt(idParam, 10, 64)
	if err != nil || id <= 0 {
		return jsonError(c, fiber.StatusBadRequest, "ID booking tidak valid", nil)
	}

	logs, err := h.service.GetBookingLogs(c.Context(), id)
	if err != nil {
		if errors.Is(err, repository.ErrBookingNotFound) {
			return jsonError(c, fiber.StatusNotFound, "Data reservasi tidak ditemukan", nil)
		}
		return jsonError(c, fiber.StatusInternalServerError, "Gagal mengambil riwayat audit reservasi", nil)
	}

	return jsonSuccess(c, fiber.StatusOK, "Riwayat audit reservasi berhasil diambil", logs)
}
