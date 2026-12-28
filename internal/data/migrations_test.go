package data

import (
	"log/slog"
	"path/filepath"
	"testing"

	"github.com/pplmx/caelum/internal/config"
)

func TestWithSQLitePragmas(t *testing.T) {
	tests := []struct {
		name string
		dsn  string
		want string
	}{
		{
			name: "memory skips file-only pragmas",
			dsn:  "file:test?mode=memory&cache=shared",
			want: "file:test?mode=memory&cache=shared&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)",
		},
		{
			name: "file enables WAL and normal sync",
			dsn:  "caelum.db",
			want: "caelum.db?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)" +
				"&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)",
		},
		{
			name: "existing pragmas preserved",
			dsn:  "file:test.db?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)",
			want: "file:test.db?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&" +
				"_pragma=synchronous(NORMAL)&_pragma=busy_timeout(5000)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := withSQLitePragmas(tt.dsn); got != tt.want {
				t.Fatalf("withSQLitePragmas(%q) = %q, want %q", tt.dsn, got, tt.want)
			}
		})
	}
}

func TestMigrateSQLiteIdempotent(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	dsn := filepath.Join(t.TempDir(), "caelum.db")
	cfg := &config.Config{DB: config.DBConfig{
		Driver:      "sqlite",
		DSN:         dsn,
		AutoMigrate: false,
	}}
	db, cleanup, err := NewDBConn(cfg, logger)
	if err != nil {
		t.Fatalf("NewDBConn() error = %v", err)
	}
	t.Cleanup(cleanup)

	var journalMode string
	if err := db.Raw("PRAGMA journal_mode").Scan(&journalMode).Error; err != nil {
		t.Fatalf("read journal_mode: %v", err)
	}
	if journalMode != "wal" {
		t.Fatalf("journal_mode = %q, want wal", journalMode)
	}
	var foreignKeys int
	if err := db.Raw("PRAGMA foreign_keys").Scan(&foreignKeys).Error; err != nil {
		t.Fatalf("read foreign_keys: %v", err)
	}
	if foreignKeys != 1 {
		t.Fatalf("foreign_keys = %d, want 1", foreignKeys)
	}

	applied, err := migrate(t.Context(), db, "sqlite")
	if err != nil {
		t.Fatalf("migrate() error = %v", err)
	}
	if applied != 1 {
		t.Fatalf("migrate() applied = %d, want 1", applied)
	}
	applied, err = migrate(t.Context(), db, "sqlite")
	if err != nil {
		t.Fatalf("second migrate() error = %v", err)
	}
	if applied != 0 {
		t.Fatalf("second migrate() applied = %d, want 0", applied)
	}

	for _, table := range []string{
		"categories", "tags", "posts", "post_tags", "comments", "goose_db_version",
	} {
		var count int64
		if err := db.Raw(
			"SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = ?", table,
		).Scan(&count).Error; err != nil {
			t.Fatalf("check table %s: %v", table, err)
		}
		if count != 1 {
			t.Fatalf("table %s exists = %d, want 1", table, count)
		}
	}
}
