//go:build integration

package repository_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/Arvvvii/CampusSpace-Backend/app/model"
	"github.com/Arvvvii/CampusSpace-Backend/app/repository"
)

func setupUserTestDB(t *testing.T) (*sql.DB, repository.UserRepository) {
	t.Helper()

	db := openSafeTestDB(t)
	repo := repository.NewUserRepository(db)
	return db, repo
}

func uniqueUserEmail(prefix string) string {
	return fmt.Sprintf("%s_%d@test.campus.ac.id", prefix, time.Now().UnixNano())
}

// 1. Uji Create User — data tersimpan, ID digenerate, IsActive dan CreatedAt terisi
func TestUserRepository_Create(t *testing.T) {
	db, repo := setupUserTestDB(t)
	ctx := context.Background()

	email := uniqueUserEmail("budi")
	user := &model.User{
		Name:         "Budi Prasetyo",
		Email:        email,
		PasswordHash: "$2a$10$abcdef1234567890",
		Role:         "student",
		IsActive:     true,
	}

	err := repo.Create(ctx, user)
	if err != nil {
		t.Fatalf("repo.Create gagal: %v", err)
	}

	t.Cleanup(func() {
		if user.ID > 0 {
			_, _ = db.Exec("DELETE FROM users WHERE id = $1", user.ID)
		}
	})

	if user.ID <= 0 {
		t.Errorf("ID user harus lebih besar dari 0, didapat: %d", user.ID)
	}
	if !user.IsActive {
		t.Error("IsActive user harus true")
	}
	if user.CreatedAt.IsZero() {
		t.Error("CreatedAt user tidak boleh bernilai zero time")
	}
}

// 2. Uji GetByID User — data yang diambil sesuai dengan yang disimpan termasuk is_active
func TestUserRepository_GetByID(t *testing.T) {
	db, repo := setupUserTestDB(t)
	ctx := context.Background()

	email := uniqueUserEmail("siti")
	user := &model.User{
		Name:         "Siti Aminah",
		Email:        email,
		PasswordHash: "$2a$10$passwordhashapprover",
		Role:         "approver",
		IsActive:     true,
	}

	err := repo.Create(ctx, user)
	if err != nil {
		t.Fatalf("repo.Create gagal: %v", err)
	}

	t.Cleanup(func() {
		if user.ID > 0 {
			_, _ = db.Exec("DELETE FROM users WHERE id = $1", user.ID)
		}
	})

	found, err := repo.GetByID(ctx, user.ID)
	if err != nil {
		t.Fatalf("repo.GetByID gagal: %v", err)
	}

	if found.ID != user.ID {
		t.Errorf("ID tidak cocok: ekspektasi %d, didapat %d", user.ID, found.ID)
	}
	if found.Name != user.Name {
		t.Errorf("Name tidak cocok: ekspektasi %q, didapat %q", user.Name, found.Name)
	}
	if found.Email != user.Email {
		t.Errorf("Email tidak cocok: ekspektasi %q, didapat %q", user.Email, found.Email)
	}
	if found.PasswordHash != user.PasswordHash {
		t.Errorf("PasswordHash tidak cocok: ekspektasi %q, didapat %q", user.PasswordHash, found.PasswordHash)
	}
	if found.Role != user.Role {
		t.Errorf("Role tidak cocok: ekspektasi %q, didapat %q", user.Role, found.Role)
	}
	if !found.IsActive {
		t.Errorf("IsActive tidak cocok: ekspektasi true, didapat %v", found.IsActive)
	}
}

// 3. Uji GetByID User NotFound — ID tidak terdaftar mengembalikan ErrUserNotFound
func TestUserRepository_GetByID_NotFound(t *testing.T) {
	_, repo := setupUserTestDB(t)
	ctx := context.Background()

	found, err := repo.GetByID(ctx, 99999999)
	if !errors.Is(err, repository.ErrUserNotFound) {
		t.Fatalf("Ekspektasi ErrUserNotFound, didapat error: %v", err)
	}
	if found != nil {
		t.Fatalf("Ekspektasi user nil saat not found, didapat: %+v", found)
	}
}

// 4. Uji GetByEmail User — data yang diambil berdasarkan email sesuai termasuk is_active
func TestUserRepository_GetByEmail(t *testing.T) {
	db, repo := setupUserTestDB(t)
	ctx := context.Background()

	email := uniqueUserEmail("admin")
	user := &model.User{
		Name:         "Admin Kampus",
		Email:        email,
		PasswordHash: "$2a$10$adminhashpassword",
		Role:         "admin",
		IsActive:     true,
	}

	err := repo.Create(ctx, user)
	if err != nil {
		t.Fatalf("repo.Create gagal: %v", err)
	}

	t.Cleanup(func() {
		if user.ID > 0 {
			_, _ = db.Exec("DELETE FROM users WHERE id = $1", user.ID)
		}
	})

	found, err := repo.GetByEmail(ctx, email)
	if err != nil {
		t.Fatalf("repo.GetByEmail gagal: %v", err)
	}

	if found.ID != user.ID {
		t.Errorf("ID tidak cocok: ekspektasi %d, didapat %d", user.ID, found.ID)
	}
	if found.Email != user.Email {
		t.Errorf("Email tidak cocok: ekspektasi %q, didapat %q", user.Email, found.Email)
	}
	if !found.IsActive {
		t.Errorf("IsActive tidak cocok: ekspektasi true, didapat %v", found.IsActive)
	}
}

// 5. Uji GetByEmail User NotFound — email tidak terdaftar mengembalikan ErrUserNotFound
func TestUserRepository_GetByEmail_NotFound(t *testing.T) {
	_, repo := setupUserTestDB(t)
	ctx := context.Background()

	found, err := repo.GetByEmail(ctx, "nonexistent_email_1234567@campus.ac.id")
	if !errors.Is(err, repository.ErrUserNotFound) {
		t.Fatalf("Ekspektasi ErrUserNotFound, didapat error: %v", err)
	}
	if found != nil {
		t.Fatalf("Ekspektasi user nil saat not found, didapat: %+v", found)
	}
}

// 6. Uji Duplicate Email — constraint unique email mengembalikan ErrDuplicateEmail
func TestUserRepository_DuplicateEmail(t *testing.T) {
	db, repo := setupUserTestDB(t)
	ctx := context.Background()

	email := uniqueUserEmail("dup")
	user1 := &model.User{
		Name:         "User Pertama",
		Email:        email,
		PasswordHash: "hash1",
		Role:         "student",
		IsActive:     true,
	}

	err := repo.Create(ctx, user1)
	if err != nil {
		t.Fatalf("repo.Create user1 gagal: %v", err)
	}

	t.Cleanup(func() {
		if user1.ID > 0 {
			_, _ = db.Exec("DELETE FROM users WHERE id = $1", user1.ID)
		}
	})

	user2 := &model.User{
		Name:         "User Kedua",
		Email:        email,
		PasswordHash: "hash2",
		Role:         "student",
		IsActive:     true,
	}

	err = repo.Create(ctx, user2)
	if !errors.Is(err, repository.ErrDuplicateEmail) {
		t.Fatalf("Ekspektasi ErrDuplicateEmail, didapat error: %v", err)
	}
}

// 7. Uji User Nonaktif — is_active = false tersimpan dan terbaca konsisten di GetByID dan GetByEmail
func TestUserRepository_InactiveUser(t *testing.T) {
	db, repo := setupUserTestDB(t)
	ctx := context.Background()

	email := uniqueUserEmail("inactive")
	user := &model.User{
		Name:         "User Nonaktif",
		Email:        email,
		PasswordHash: "hash_inactive",
		Role:         "student",
		IsActive:     false,
	}

	if err := repo.Create(ctx, user); err != nil {
		t.Fatalf("repo.Create user nonaktif gagal: %v", err)
	}

	t.Cleanup(func() {
		if user.ID > 0 {
			_, _ = db.Exec("DELETE FROM users WHERE id = $1", user.ID)
		}
	})

	if user.IsActive {
		t.Error("IsActive seharusnya false setelah Create")
	}

	byID, err := repo.GetByID(ctx, user.ID)
	if err != nil {
		t.Fatalf("GetByID gagal: %v", err)
	}
	if byID.IsActive {
		t.Error("GetByID seharusnya mengembalikan IsActive = false")
	}

	byEmail, err := repo.GetByEmail(ctx, email)
	if err != nil {
		t.Fatalf("GetByEmail gagal: %v", err)
	}
	if byEmail.IsActive {
		t.Error("GetByEmail seharusnya mengembalikan IsActive = false")
	}
}

// 8. Uji Role CHECK constraint — role di luar daftar resmi dipetakan ke ErrInvalidUserRole
func TestUserRepository_InvalidRole(t *testing.T) {
	db, repo := setupUserTestDB(t)
	ctx := context.Background()

	user := &model.User{
		Name:         "User Role Invalid",
		Email:        uniqueUserEmail("badrole"),
		PasswordHash: "hash_badrole",
		Role:         "guest",
		IsActive:     true,
	}

	err := repo.Create(ctx, user)
	if err == nil {
		t.Cleanup(func() {
			if user.ID > 0 {
				_, _ = db.Exec("DELETE FROM users WHERE id = $1", user.ID)
			}
		})
		t.Fatal("Ekspektasi error CHECK constraint role, tetapi sukses")
	}
	if !errors.Is(err, repository.ErrInvalidUserRole) {
		t.Fatalf("Ekspektasi ErrInvalidUserRole, didapat: %v", err)
	}
}
