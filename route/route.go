package route

import (
	"github.com/gofiber/fiber/v2"

	"github.com/Arvvvii/CampusSpace-Backend/app/service"
	"github.com/Arvvvii/CampusSpace-Backend/middleware"
)

// RegisterRoutes menjadi pintu tunggal pendaftaran middleware dasar dan seluruh endpoint aplikasi.
// Implementasi endpoint per modul tetap terpisah pada route/room.go dan route/booking.go.
func RegisterRoutes(app *fiber.App, roomService service.RoomService, bookingService service.BookingService) {
	middleware.Register(app)

	app.Get("/", func(c *fiber.Ctx) error {
		return jsonSuccess(c, fiber.StatusOK, "CampusSpace Backend API is running", fiber.Map{
			"service": "CampusSpace-Backend",
			"version": "1.0.0",
		})
	})

	RegisterRoomRoutes(app, roomService)
	RegisterBookingRoutes(app, bookingService)
}
