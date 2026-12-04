package middleware

import (
	"errors"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"

	"github.com/Arvvvii/CampusSpace-Backend/app/repository"
	"github.com/Arvvvii/CampusSpace-Backend/helper"
)

// Authenticate memverifikasi identitas pengguna aktif melalui header X-User-ID
// lalu menyimpan user_id dan user_role ke dalam Fiber Locals untuk dipakai layer berikutnya.
func Authenticate(userRepo repository.UserRepository) fiber.Handler {
	return func(c *fiber.Ctx) error {
		rawID := strings.TrimSpace(c.Get("X-User-ID"))
		if rawID == "" {
			return helper.Error(c, fiber.StatusUnauthorized, "Autentikasi diperlukan: header X-User-ID wajib diisi", nil)
		}

		userID, err := strconv.ParseInt(rawID, 10, 64)
		if err != nil || userID <= 0 {
			return helper.Error(c, fiber.StatusUnauthorized, "Autentikasi gagal: header X-User-ID harus berupa angka positif", nil)
		}

		user, err := userRepo.GetByID(c.Context(), userID)
		if err != nil {
			if errors.Is(err, repository.ErrUserNotFound) {
				return helper.Error(c, fiber.StatusUnauthorized, "Autentikasi gagal: pengguna tidak ditemukan", nil)
			}
			return helper.Error(c, fiber.StatusInternalServerError, "Gagal memverifikasi autentikasi pengguna", nil)
		}

		if !user.IsActive {
			return helper.Error(c, fiber.StatusForbidden, "Akses ditolak: akun pengguna berstatus nonaktif", nil)
		}

		c.Locals("user_id", user.ID)
		c.Locals("user_role", user.Role)

		return c.Next()
	}
}

// AuthorizeRoles membatasi akses endpoint hanya untuk role yang diizinkan (RBAC).
func AuthorizeRoles(allowedRoles ...string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		role, ok := c.Locals("user_role").(string)
		if !ok || strings.TrimSpace(role) == "" {
			return helper.Error(c, fiber.StatusUnauthorized, "Autentikasi diperlukan sebelum otorisasi role", nil)
		}

		for _, allowed := range allowedRoles {
			if role == allowed {
				return c.Next()
			}
		}

		return helper.Error(c, fiber.StatusForbidden, "Akses ditolak: role Anda tidak memiliki izin untuk aksi ini", nil)
	}
}
