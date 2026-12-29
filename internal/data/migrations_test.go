package data

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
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
	db, cleanup, err := NewDBConnContext(t.Context(), cfg, logger)
	if err != nil {
		t.Fatalf("NewDBConnContext() error = %v", err)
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

func TestMigrationStatusesAndCanceledContext(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	dsn := filepath.Join(t.TempDir(), "status.db")
	cfg := &config.Config{DB: config.DBConfig{
		Driver:      "sqlite",
		DSN:         dsn,
		AutoMigrate: false,
	}}
	db, cleanup, err := NewDBConnContext(t.Context(), cfg, logger)
	if err != nil {
		t.Fatalf("NewDBConnContext() error = %v", err)
	}
	t.Cleanup(cleanup)

	statuses, err := MigrationStatuses(t.Context(), db, "sqlite")
	if err != nil {
		t.Fatalf("MigrationStatuses() error = %v", err)
	}
	if len(statuses) != 1 {
		t.Fatalf("pending status count = %d, want 1", len(statuses))
	}
	if statuses[0].Version != 1 || statuses[0].Name != "00001_init.sql" || statuses[0].State != "pending" {
		t.Fatalf("pending status = %+v, want version 1 00001_init.sql pending", statuses[0])
	}
	var versionTables int64
	if err := db.Raw(
		"SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'goose_db_version'",
	).Scan(&versionTables).Error; err != nil {
		t.Fatalf("check version table: %v", err)
	}
	if versionTables != 0 {
		t.Fatalf("MigrationStatuses created version table on fresh database")
	}

	if applied, err := migrate(t.Context(), db, "sqlite"); err != nil || applied != 1 {
		t.Fatalf("migrate() = %d, %v; want 1, nil", applied, err)
	}
	statuses, err = MigrationStatuses(t.Context(), db, "sqlite")
	if err != nil {
		t.Fatalf("MigrationStatuses() after migrate error = %v", err)
	}
	if len(statuses) != 1 {
		t.Fatalf("applied status count = %d, want 1", len(statuses))
	}
	if statuses[0].Version != 1 || statuses[0].Name != "00001_init.sql" ||
		statuses[0].State != "applied" || statuses[0].AppliedAt.IsZero() {
		t.Fatalf("applied status = %+v, want version 1 00001_init.sql applied with timestamp", statuses[0])
	}

	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := NewDBConnContext(canceled, cfg, logger); !errors.Is(err, context.Canceled) {
		t.Fatalf("NewDBConnContext(canceled) error = %v, want context.Canceled", err)
	}
}

func TestReadOnlyMigrationStatusesDoesNotModifySQLiteFile(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	dir := t.TempDir()

	missing := filepath.Join(dir, "missing.db")
	missingCfg := &config.Config{DB: config.DBConfig{
		Driver:      "sqlite",
		DSN:         missing,
		AutoMigrate: false,
	}}
	statuses, err := ReadOnlyMigrationStatuses(t.Context(), missingCfg, logger)
	if err != nil {
		t.Fatalf("ReadOnlyMigrationStatuses(missing) error = %v", err)
	}
	if len(statuses) != 1 || statuses[0].Version != 1 ||
		statuses[0].Name != "00001_init.sql" || statuses[0].State != "pending" {
		t.Fatalf("missing statuses = %+v, want pending 00001_init.sql", statuses)
	}
	if _, err := os.Stat(missing); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("ReadOnlyMigrationStatuses created missing file: %v", err)
	}

	existing := filepath.Join(dir, "existing.db")
	cfg := &config.Config{DB: config.DBConfig{
		Driver:      "sqlite",
		DSN:         existing,
		AutoMigrate: false,
	}}
	db, cleanup, err := NewDBConnContext(t.Context(), cfg, logger)
	if err != nil {
		t.Fatalf("NewDBConnContext() error = %v", err)
	}
	if applied, err := migrate(t.Context(), db, "sqlite"); err != nil || applied != 1 {
		cleanup()
		t.Fatalf("migrate() = %d, %v; want 1, nil", applied, err)
	}
	cleanup()

	beforeFile, err := os.ReadFile(existing)
	if err != nil {
		t.Fatalf("read database before status: %v", err)
	}
	statuses, err = ReadOnlyMigrationStatuses(t.Context(), cfg, logger)
	if err != nil {
		t.Fatalf("ReadOnlyMigrationStatuses(existing) error = %v", err)
	}
	if len(statuses) != 1 || statuses[0].Version != 1 ||
		statuses[0].Name != "00001_init.sql" || statuses[0].State != "applied" ||
		statuses[0].AppliedAt.IsZero() {
		t.Fatalf("existing statuses = %+v, want applied 00001_init.sql", statuses)
	}
	afterFile, err := os.ReadFile(existing)
	if err != nil {
		t.Fatalf("read database after status: %v", err)
	}
	if !bytes.Equal(beforeFile, afterFile) {
		t.Fatal("ReadOnlyMigrationStatuses modified SQLite database file")
	}
}

func TestReadOnlyMigrationStatusesRelativeDSN(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	t.Chdir(t.TempDir())
	cfg := &config.Config{DB: config.DBConfig{
		Driver:      "sqlite",
		DSN:         "relative.db",
		AutoMigrate: false,
	}}
	db, cleanup, err := NewDBConnContext(t.Context(), cfg, logger)
	if err != nil {
		t.Fatalf("NewDBConnContext() error = %v", err)
	}
	if applied, err := migrate(t.Context(), db, "sqlite"); err != nil || applied != 1 {
		cleanup()
		t.Fatalf("migrate() = %d, %v; want 1, nil", applied, err)
	}
	cleanup()

	statuses, err := ReadOnlyMigrationStatuses(t.Context(), cfg, logger)
	if err != nil {
		t.Fatalf("ReadOnlyMigrationStatuses(relative) error = %v", err)
	}
	if len(statuses) != 1 || statuses[0].Version != 1 ||
		statuses[0].Name != "00001_init.sql" || statuses[0].State != "applied" ||
		statuses[0].AppliedAt.IsZero() {
		t.Fatalf("relative statuses = %+v, want applied 00001_init.sql", statuses)
	}
}

func TestReadOnlyMigrationStatusesWithActiveWAL(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	path := filepath.Join(t.TempDir(), "active.db")
	cfg := &config.Config{DB: config.DBConfig{
		Driver:      "sqlite",
		DSN:         path,
		AutoMigrate: false,
	}}
	db, cleanup, err := NewDBConnContext(t.Context(), cfg, logger)
	if err != nil {
		t.Fatalf("NewDBConnContext() error = %v", err)
	}
	defer cleanup()
	if applied, err := migrate(t.Context(), db, "sqlite"); err != nil || applied != 1 {
		t.Fatalf("migrate() = %d, %v; want 1, nil", applied, err)
	}

	statuses, err := ReadOnlyMigrationStatuses(t.Context(), cfg, logger)
	if err != nil {
		t.Fatalf("ReadOnlyMigrationStatuses(active WAL) error = %v", err)
	}
	if len(statuses) != 1 || statuses[0].Version != 1 ||
		statuses[0].Name != "00001_init.sql" || statuses[0].State != "applied" ||
		statuses[0].AppliedAt.IsZero() {
		t.Fatalf("active WAL statuses = %+v, want applied 00001_init.sql", statuses)
	}
}

func TestSQLiteReadOnlyTargetPaths(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	absPath := filepath.Join(dir, "caelum.db")
	tests := []struct {
		name string
		dsn  string
	}{
		{name: "relative path", dsn: "caelum.db"},
		{name: "relative file URI", dsn: "file:caelum.db?cache=shared"},
		{name: "absolute file URI", dsn: "file:" + filepath.ToSlash(absPath) + "?mode=readonly"},
		{name: "localhost file URI", dsn: "file://localhost" + filepath.ToSlash(absPath)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path, dsn, err := sqliteReadOnlyTarget(tt.dsn)
			if err != nil {
				t.Fatalf("sqliteReadOnlyTarget(%q) error = %v", tt.dsn, err)
			}
			if path != absPath {
				t.Fatalf("sqliteReadOnlyTarget(%q) path = %q, want %q", tt.dsn, path, absPath)
			}
			if !strings.Contains(dsn, "mode=ro") || strings.Contains(dsn, "immutable") ||
				!strings.Contains(dsn, "query_only") {
				t.Fatalf("sqliteReadOnlyTarget(%q) dsn = %q, want mode=ro and query_only", tt.dsn, dsn)
			}
		})
	}
}

func TestMigrationStatusesRejectsUnknownAppliedVersion(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	path := filepath.Join(t.TempDir(), "orphan.db")
	cfg := &config.Config{DB: config.DBConfig{
		Driver:      "sqlite",
		DSN:         path,
		AutoMigrate: false,
	}}
	db, cleanup, err := NewDBConnContext(t.Context(), cfg, logger)
	if err != nil {
		t.Fatalf("NewDBConnContext() error = %v", err)
	}
	defer cleanup()
	if applied, err := migrate(t.Context(), db, "sqlite"); err != nil || applied != 1 {
		t.Fatalf("migrate() = %d, %v; want 1, nil", applied, err)
	}
	if err := db.Exec(
		"INSERT INTO goose_db_version (version_id, is_applied) VALUES (?, ?)",
		2,
		true,
	).Error; err != nil {
		t.Fatalf("insert orphan migration version: %v", err)
	}
	if _, err := MigrationStatuses(t.Context(), db, "sqlite"); err == nil ||
		!strings.Contains(err.Error(), "[2]") {
		t.Fatalf("MigrationStatuses() error = %v, want unknown version 2", err)
	}
	if _, err := migrate(t.Context(), db, "sqlite"); err == nil ||
		!strings.Contains(err.Error(), "[2]") {
		t.Fatalf("migrate() error = %v, want unknown version 2", err)
	}
}
