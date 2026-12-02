package middleware

import (
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/gofiber/fiber/v2/middleware/requestid"
)

// Register memasang middleware aplikasi dasar (non-JWT) pada instance Fiber.
// Catatan: Middleware autentikasi/otorisasi berbasis JWT atau session masih berstatus future scope
// dan belum diimplementasikan pada tahap ini.
func Register(app *fiber.App) {
	app.Use(Recover())
	app.Use(RequestID())
	app.Use(Logger())
}

// Recover mencegah panic tak terduga menghentikan proses server secara tiba-tiba.
func Recover() fiber.Handler {
	return recover.New()
}

// RequestID menambahkan header X-Request-ID pada setiap request untuk memudahkan pelacakan log.
func RequestID() fiber.Handler {
	return requestid.New()
}

// Logger mencatat ringkasan request HTTP (status, durasi, method, path, dan request ID)
// tanpa mencatat body atau header sensitif.
func Logger() fiber.Handler {
	return logger.New(logger.Config{
		Format: "[${time}] ${status} - ${latency} ${method} ${path} (req_id=${locals:requestid})\n",
	})
}
