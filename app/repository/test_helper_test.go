//go:build integration

package repository_test

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"

	"github.com/Arvvvii/CampusSpace-Backend/config"
	"github.com/Arvvvii/CampusSpace-Backend/database"
)

const approvedTestDBName = "campus_space_test"

func isAllowedTestDBName(name string) bool {
	return strings.TrimSpace(name) == approvedTestDBName
}

func resolveSafeTestDBName(envValue string) (string, bool) {
	trimmed := strings.TrimSpace(envValue)
	if trimmed == "" {
		return approvedTestDBName, true
	}
	return trimmed, isAllowedTestDBName(trimmed)
}

func openSafeTestDB(t *testing.T) *sql.DB {
	t.Helper()

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Gagal memuat konfigurasi: %v", err)
	}

	targetDB, allowed := resolveSafeTestDBName(os.Getenv("TEST_DB_NAME"))
	if !allowed {
		t.Fatalf("PENGAMANAN TEST DB: target database %q tidak diizinkan; integration test hanya boleh berjalan pada %q",
			targetDB, approvedTestDBName)
	}
	cfg.Database.Name = targetDB

	db, err := database.NewPostgresDB(cfg.Database)
	if err != nil {
		t.Fatalf("Gagal terhubung ke database PostgreSQL (%s:%d/%s): %v",
			cfg.Database.Host, cfg.Database.Port, cfg.Database.Name, err)
	}

	var actualDBName string
	if err := db.QueryRowContext(context.Background(), "SELECT current_database()").Scan(&actualDBName); err != nil {
		_ = db.Close()
		t.Fatalf("Gagal memverifikasi nama database aktual via PostgreSQL: %v", err)
	}

	if !isAllowedTestDBName(actualDBName) {
		_ = db.Close()
		t.Fatalf("PENGAMANAN TEST DB: koneksi PostgreSQL mengarah ke database %q, bukan %q",
			actualDBName, approvedTestDBName)
	}

	t.Cleanup(func() {
		_ = db.Close()
	})

	return db
}
