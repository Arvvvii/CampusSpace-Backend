package middleware_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"

	"github.com/Arvvvii/CampusSpace-Backend/app/model"
	"github.com/Arvvvii/CampusSpace-Backend/app/repository"
	"github.com/Arvvvii/CampusSpace-Backend/middleware"
)

type stubUserRepo struct {
	users map[int64]*model.User
}

func (s *stubUserRepo) Create(ctx context.Context, user *model.User) error { return nil }
func (s *stubUserRepo) GetByEmail(ctx context.Context, email string) (*model.User, error) {
	return nil, repository.ErrUserNotFound
}
func (s *stubUserRepo) GetByID(ctx context.Context, id int64) (*model.User, error) {
	if u, ok := s.users[id]; ok {
		return u, nil
	}
	return nil, repository.ErrUserNotFound
}

func TestAuthenticateAndAuthorizeRoles(t *testing.T) {
	userRepo := &stubUserRepo{
		users: map[int64]*model.User{
			1: {ID: 1, Role: "student", IsActive: true},
			2: {ID: 2, Role: "approver", IsActive: true},
			3: {ID: 3, Role: "admin", IsActive: true},
			4: {ID: 4, Role: "student", IsActive: false},
		},
	}

	app := fiber.New()
	app.Post("/admin-only", middleware.Authenticate(userRepo), middleware.AuthorizeRoles("admin"), func(c *fiber.Ctx) error {
		return c.SendStatus(fiber.StatusOK)
	})

	tests := []struct {
		name           string
		userIDHeader   string
		expectedStatus int
	}{
		{"missing header returns 401", "", http.StatusUnauthorized},
		{"invalid header returns 401", "abc", http.StatusUnauthorized},
		{"unknown user returns 401", "999", http.StatusUnauthorized},
		{"inactive user returns 403", "4", http.StatusForbidden},
		{"wrong role returns 403", "1", http.StatusForbidden},
		{"allowed admin role returns 200", "3", http.StatusOK},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/admin-only", nil)
			if tc.userIDHeader != "" {
				req.Header.Set("X-User-ID", tc.userIDHeader)
			}
			resp, err := app.Test(req)
			if err != nil {
				t.Fatalf("app.Test error: %v", err)
			}
			if resp.StatusCode != tc.expectedStatus {
				t.Fatalf("expected status %d, got %d", tc.expectedStatus, resp.StatusCode)
			}
		})
	}
}

