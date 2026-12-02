package main

import (
	"fmt"
	"log"

	"github.com/gofiber/fiber/v2"

	"github.com/Arvvvii/CampusSpace-Backend/app/repository"
	"github.com/Arvvvii/CampusSpace-Backend/app/service"
	"github.com/Arvvvii/CampusSpace-Backend/config"
	"github.com/Arvvvii/CampusSpace-Backend/database"
	"github.com/Arvvvii/CampusSpace-Backend/route"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("failed to load configuration: %w", err)
	}

	db, err := database.NewPostgresDB(cfg.Database)
	if err != nil {
		return fmt.Errorf("failed to connect to postgresql: %w", err)
	}
	defer db.Close()

	roomRepo := repository.NewRoomRepository(db)
	userRepo := repository.NewUserRepository(db)
	bookingRepo := repository.NewBookingRepository(db)

	roomService := service.NewRoomService(roomRepo)
	bookingService := service.NewBookingService(bookingRepo, userRepo, roomRepo)

	app := fiber.New(fiber.Config{
		AppName: cfg.App.Name,
	})

	app.Get("/", func(c *fiber.Ctx) error {
		return c.Status(fiber.StatusOK).JSON(fiber.Map{
			"success": true,
			"message": "CampusSpace Backend API is running",
			"data": fiber.Map{
				"service": "CampusSpace-Backend",
				"version": "1.0.0",
			},
			"errors": nil,
		})
	})

	route.RegisterRoomRoutes(app, roomService)
	route.RegisterBookingRoutes(app, bookingService)

	addr := fmt.Sprintf(":%d", cfg.App.Port)
	if err := app.Listen(addr); err != nil {
		return fmt.Errorf("failed to start server on %s: %w", addr, err)
	}

	return nil
}
