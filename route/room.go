package route

import (
	"errors"
	"strconv"

	"github.com/gofiber/fiber/v2"

	"github.com/Arvvvii/CampusSpace-Backend/app/model"
	"github.com/Arvvvii/CampusSpace-Backend/app/repository"
	"github.com/Arvvvii/CampusSpace-Backend/app/service"
	"github.com/Arvvvii/CampusSpace-Backend/helper"
)

func jsonSuccess(c *fiber.Ctx, status int, message string, data any) error {
	return helper.Success(c, status, message, data)
}

func jsonError(c *fiber.Ctx, status int, message string, errDetail any) error {
	return helper.Error(c, status, message, errDetail)
}

// RoomRoute menangani permintaan HTTP terkait entitas ruangan.
type RoomRoute struct {
	service service.RoomService
}

// NewRoomRoute membuat instance RoomRoute baru.
func NewRoomRoute(svc service.RoomService) *RoomRoute {
	return &RoomRoute{service: svc}
}

// GetAllRooms mengambil daftar seluruh ruangan (GET /rooms).
func (h *RoomRoute) GetAllRooms(c *fiber.Ctx) error {
	rooms, err := h.service.GetAllRooms(c.Context())
	if err != nil {
		return jsonError(c, fiber.StatusInternalServerError, "Gagal mengambil daftar ruangan", nil)
	}

	return jsonSuccess(c, fiber.StatusOK, "Daftar ruangan berhasil diambil", rooms)
}

// GetRoomByID mengambil satu ruangan berdasarkan ID (GET /rooms/:id).
func (h *RoomRoute) GetRoomByID(c *fiber.Ctx) error {
	idParam := c.Params("id")
	id, err := strconv.ParseInt(idParam, 10, 64)
	if err != nil || id <= 0 {
		return jsonError(c, fiber.StatusBadRequest, "ID ruangan tidak valid", nil)
	}

	room, err := h.service.GetRoomByID(c.Context(), id)
	if err != nil {
		if errors.Is(err, repository.ErrRoomNotFound) {
			return jsonError(c, fiber.StatusNotFound, "Ruangan tidak ditemukan", nil)
		}
		return jsonError(c, fiber.StatusInternalServerError, "Gagal mengambil data ruangan", nil)
	}

	return jsonSuccess(c, fiber.StatusOK, "Detail ruangan berhasil diambil", room)
}

// CreateRoom menambahkan ruangan baru (POST /rooms).
func (h *RoomRoute) CreateRoom(c *fiber.Ctx) error {
	var req model.CreateRoomRequest
	if err := c.BodyParser(&req); err != nil {
		return jsonError(c, fiber.StatusBadRequest, "Format JSON tidak valid", nil)
	}

	room, err := h.service.CreateRoom(c.Context(), &req)
	if err != nil {
		if errors.Is(err, service.ErrCodeRequired) ||
			errors.Is(err, service.ErrNameRequired) ||
			errors.Is(err, service.ErrBuildingRequired) ||
			errors.Is(err, service.ErrInvalidCapacity) ||
			errors.Is(err, service.ErrNilRequest) {
			return jsonError(c, fiber.StatusUnprocessableEntity, "Validasi data gagal", err.Error())
		}
		if errors.Is(err, repository.ErrDuplicateRoomCode) {
			return jsonError(c, fiber.StatusConflict, "Kode ruangan sudah digunakan", nil)
		}
		return jsonError(c, fiber.StatusInternalServerError, "Gagal menambahkan ruangan", nil)
	}

	return jsonSuccess(c, fiber.StatusCreated, "Ruangan berhasil ditambahkan", room)
}

// UpdateRoom memperbarui data ruangan (PUT /rooms/:id).
func (h *RoomRoute) UpdateRoom(c *fiber.Ctx) error {
	idParam := c.Params("id")
	id, err := strconv.ParseInt(idParam, 10, 64)
	if err != nil || id <= 0 {
		return jsonError(c, fiber.StatusBadRequest, "ID ruangan tidak valid", nil)
	}

	var req model.UpdateRoomRequest
	if err := c.BodyParser(&req); err != nil {
		return jsonError(c, fiber.StatusBadRequest, "Format JSON tidak valid", nil)
	}

	room, err := h.service.UpdateRoom(c.Context(), id, &req)
	if err != nil {
		if errors.Is(err, repository.ErrRoomNotFound) {
			return jsonError(c, fiber.StatusNotFound, "Ruangan tidak ditemukan", nil)
		}
		if errors.Is(err, repository.ErrDuplicateRoomCode) {
			return jsonError(c, fiber.StatusConflict, "Kode ruangan sudah digunakan oleh ruangan lain", nil)
		}
		if errors.Is(err, service.ErrCodeRequired) ||
			errors.Is(err, service.ErrNameRequired) ||
			errors.Is(err, service.ErrBuildingRequired) ||
			errors.Is(err, service.ErrInvalidCapacity) ||
			errors.Is(err, service.ErrNilRequest) {
			return jsonError(c, fiber.StatusUnprocessableEntity, "Validasi data gagal", err.Error())
		}
		return jsonError(c, fiber.StatusInternalServerError, "Gagal memperbarui ruangan", nil)
	}

	return jsonSuccess(c, fiber.StatusOK, "Ruangan berhasil diperbarui", room)
}

// DeactivateRoom menonaktifkan ruangan / soft delete (DELETE /rooms/:id).
func (h *RoomRoute) DeactivateRoom(c *fiber.Ctx) error {
	idParam := c.Params("id")
	id, err := strconv.ParseInt(idParam, 10, 64)
	if err != nil || id <= 0 {
		return jsonError(c, fiber.StatusBadRequest, "ID ruangan tidak valid", nil)
	}

	if err := h.service.DeactivateRoom(c.Context(), id); err != nil {
		if errors.Is(err, repository.ErrRoomNotFound) {
			return jsonError(c, fiber.StatusNotFound, "Ruangan tidak ditemukan", nil)
		}
		return jsonError(c, fiber.StatusInternalServerError, "Gagal menonaktifkan ruangan", nil)
	}

	return jsonSuccess(c, fiber.StatusOK, "Ruangan berhasil dinonaktifkan", nil)
}
