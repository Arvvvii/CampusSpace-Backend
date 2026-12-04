package helper

import (
	"github.com/gofiber/fiber/v2"

	"github.com/Arvvvii/CampusSpace-Backend/app/model"
)

// Success mengirim HTTP JSON response sukses menggunakan response envelope standar.
func Success(c *fiber.Ctx, status int, message string, data any) error {
	return c.Status(status).JSON(model.APIResponseEnvelope{
		Success: true,
		Message: message,
		Data:    data,
		Errors:  nil,
	})
}

// Error mengirim HTTP JSON response gagal menggunakan response envelope standar.
func Error(c *fiber.Ctx, status int, message string, errDetail any) error {
	return c.Status(status).JSON(model.APIResponseEnvelope{
		Success: false,
		Message: message,
		Data:    nil,
		Errors:  errDetail,
	})
}

