package data

import (
	"log/slog"
	"path/filepath"
	"testing"

	"github.com/pplmx/caelum/internal/config"
	"gorm.io/gorm"
)

func openTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	cfg := config.Default()
	cfg.DB.Driver = "sqlite"
	cfg.DB.DSN = filepath.Join(t.TempDir(), "caelum.db")
	cfg.DB.AutoMigrate = true
	db, cleanup, err := NewDBConnContext(t.Context(), &cfg, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("NewDBConnContext() error = %v", err)
	}
	t.Cleanup(cleanup)
	return db
}
