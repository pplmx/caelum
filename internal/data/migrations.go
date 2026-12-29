package data

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/pplmx/caelum/internal/config"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
	"gorm.io/gorm"
)

//go:embed migrations
var migrationFiles embed.FS

func migrationTarget(driver string) (goose.Dialect, string, error) {
	switch driver {
	case "sqlite":
		return goose.DialectSQLite3, "migrations/sqlite", nil
	case "postgres":
		return goose.DialectPostgres, "migrations/postgres", nil
	default:
		return "", "", fmt.Errorf("unsupported database driver %q", driver)
	}
}

// MigrationStatus describes one embedded migration and its database state.
type MigrationStatus struct {
	Version   int64
	Name      string
	State     string
	AppliedAt time.Time
}

func migrationProvider(
	driver string,
	sqlDB *sql.DB,
	locker lock.SessionLocker,
) (*goose.Provider, error) {
	dialect, dir, err := migrationTarget(driver)
	if err != nil {
		return nil, err
	}
	migrations, err := fs.Sub(migrationFiles, dir)
	if err != nil {
		return nil, fmt.Errorf("load %s migrations: %w", driver, err)
	}
	opts := []goose.ProviderOption{
		goose.WithDisableGlobalRegistry(true),
		goose.WithLogger(goose.NopLogger()),
	}
	if locker != nil {
		opts = append(opts, goose.WithSessionLocker(locker))
	}
	provider, err := goose.NewProvider(dialect, sqlDB, migrations, opts...)
	if err != nil {
		return nil, fmt.Errorf("create migration provider: %w", err)
	}
	return provider, nil
}

func migrationSources(driver string) ([]*goose.Source, error) {
	// NewProvider rejects a nil *sql.DB even though ListSources never touches
	// the connection. Use an unopened in-memory placeholder handle.
	placeholder, err := sql.Open(sqlite.DriverName, ":memory:")
	if err != nil {
		return nil, fmt.Errorf("create migration source placeholder: %w", err)
	}
	defer func() { _ = placeholder.Close() }()
	provider, err := migrationProvider(driver, placeholder, nil)
	if err != nil {
		return nil, err
	}
	return provider.ListSources(), nil
}

type checkingSessionLocker struct {
	inner    lock.SessionLocker
	validate func(context.Context, *sql.Conn) error
}

func (l *checkingSessionLocker) SessionLock(ctx context.Context, conn *sql.Conn) error {
	if err := l.inner.SessionLock(ctx, conn); err != nil {
		return err
	}
	if err := l.validate(ctx, conn); err != nil {
		_ = l.inner.SessionUnlock(context.WithoutCancel(ctx), conn)
		return err
	}
	return nil
}

func (l *checkingSessionLocker) SessionUnlock(ctx context.Context, conn *sql.Conn) error {
	return l.inner.SessionUnlock(ctx, conn)
}

type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// migrate applies all pending versioned schema migrations and returns how many
// migrations were applied. It is safe to call repeatedly.
func migrate(ctx context.Context, db *gorm.DB, driver string) (int, error) {
	sqlDB, err := db.DB()
	if err != nil {
		return 0, fmt.Errorf("get sql database: %w", err)
	}
	normalized := normalizeDriver(driver)
	sources, err := migrationSources(normalized)
	if err != nil {
		return 0, err
	}
	var locker lock.SessionLocker
	if normalized == "postgres" {
		inner, err := lock.NewPostgresSessionLocker(
			lock.WithLockTimeout(1, 300),
			lock.WithUnlockTimeout(1, 60),
		)
		if err != nil {
			return 0, fmt.Errorf("create postgres migration locker: %w", err)
		}
		locker = &checkingSessionLocker{
			inner: inner,
			validate: func(ctx context.Context, conn *sql.Conn) error {
				return checkAppliedMigrations(ctx, conn, normalized, sources)
			},
		}
	}
	provider, err := migrationProvider(normalized, sqlDB, locker)
	if err != nil {
		return 0, err
	}
	if normalized != "postgres" {
		if err := checkAppliedMigrations(ctx, sqlDB, normalized, sources); err != nil {
			return 0, err
		}
	}
	results, err := provider.Up(ctx)
	if err != nil {
		return 0, fmt.Errorf("apply migrations: %w", err)
	}
	return len(results), nil
}

// MigrationStatuses returns the state of every embedded migration for driver.
// It reads the version table directly and never creates or modifies schema.
func MigrationStatuses(
	ctx context.Context,
	db *gorm.DB,
	driver string,
) ([]MigrationStatus, error) {
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("get sql database: %w", err)
	}
	return migrationStatusesFromSQLDB(ctx, sqlDB, driver)
}

// ReadOnlyMigrationStatuses returns migration status without creating missing
// SQLite files or modifying the database. Missing SQLite files and in-memory
// SQLite databases report all embedded migrations as pending; existing SQLite
// files are opened in read-only mode. SQLite may create its standard WAL
// sidecar files when inspecting a WAL-mode database.
func ReadOnlyMigrationStatuses(
	ctx context.Context,
	cfg *config.Config,
	logger *slog.Logger,
) ([]MigrationStatus, error) {
	if cfg == nil {
		return nil, errors.New("database config is required")
	}
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("validate config: %w", err)
	}
	dbCfg := cfg.DB.WithDefaults()
	driver := normalizeDriver(dbCfg.Driver)
	if driver == "sqlite" {
		if isSQLiteMemory(dbCfg.DSN) {
			return PendingMigrationStatuses(driver)
		}
		path, readOnlyDSN, err := sqliteReadOnlyTarget(dbCfg.DSN)
		if err != nil {
			return nil, err
		}
		if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
			return PendingMigrationStatuses(driver)
		} else if err != nil {
			return nil, fmt.Errorf("stat sqlite database: %w", err)
		}
		sqlDB, err := sql.Open(sqlite.DriverName, readOnlyDSN)
		if err != nil {
			return nil, fmt.Errorf("open sqlite read-only: %w", err)
		}
		sqlDB.SetMaxOpenConns(1)
		defer func() { _ = sqlDB.Close() }()
		if err := sqlDB.PingContext(ctx); err != nil {
			return nil, fmt.Errorf("ping sqlite read-only: %w", err)
		}
		return migrationStatusesFromSQLDB(ctx, sqlDB, driver)
	}

	cfgCopy := *cfg
	cfgCopy.DB.AutoMigrate = false
	db, cleanup, err := NewDBConnContext(ctx, &cfgCopy, logger)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	return MigrationStatuses(ctx, db, driver)
}

// PendingMigrationStatuses reports all embedded migrations as pending without
// opening a database connection.
func PendingMigrationStatuses(driver string) ([]MigrationStatus, error) {
	normalized := normalizeDriver(driver)
	sources, err := migrationSources(normalized)
	if err != nil {
		return nil, err
	}
	result := make([]MigrationStatus, 0, len(sources))
	for _, source := range sources {
		result = append(result, MigrationStatus{
			Version: source.Version,
			Name:    filepath.Base(source.Path),
			State:   string(goose.StatePending),
		})
	}
	return result, nil
}

func migrationStatusesFromSQLDB(
	ctx context.Context,
	sqlDB queryer,
	driver string,
) ([]MigrationStatus, error) {
	normalized := normalizeDriver(driver)
	sources, err := migrationSources(normalized)
	if err != nil {
		return nil, err
	}
	exists, err := versionTableExists(ctx, sqlDB, normalized)
	if err != nil {
		return nil, fmt.Errorf("check migration version table: %w", err)
	}
	if !exists {
		result := make([]MigrationStatus, 0, len(sources))
		for _, source := range sources {
			result = append(result, MigrationStatus{
				Version: source.Version,
				Name:    filepath.Base(source.Path),
				State:   string(goose.StatePending),
			})
		}
		return result, nil
	}
	applied, err := appliedMigrationStates(ctx, sqlDB)
	if err != nil {
		return nil, err
	}
	if err := rejectUnknownMigrations(sources, applied); err != nil {
		return nil, err
	}
	result := make([]MigrationStatus, 0, len(sources))
	for _, source := range sources {
		status := MigrationStatus{
			Version: source.Version,
			Name:    filepath.Base(source.Path),
			State:   string(goose.StatePending),
		}
		if appliedAt, ok := applied[source.Version]; ok {
			status.State = string(goose.StateApplied)
			status.AppliedAt = appliedAt
		}
		result = append(result, status)
	}
	return result, nil
}

func appliedMigrationStates(ctx context.Context, q queryer) (map[int64]time.Time, error) {
	rows, err := q.QueryContext(
		ctx,
		"SELECT version_id, is_applied, tstamp FROM goose_db_version ORDER BY id DESC",
	)
	if err != nil {
		return nil, fmt.Errorf("read migration state: %w", err)
	}
	defer func() { _ = rows.Close() }()

	seen := make(map[int64]struct{})
	applied := make(map[int64]time.Time)
	for rows.Next() {
		var (
			version   int64
			isApplied bool
			tstamp    time.Time
		)
		if err := rows.Scan(&version, &isApplied, &tstamp); err != nil {
			return nil, fmt.Errorf("scan migration state: %w", err)
		}
		if _, ok := seen[version]; ok {
			continue
		}
		seen[version] = struct{}{}
		if version > 0 && isApplied {
			applied[version] = tstamp
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read migration state: %w", err)
	}
	return applied, nil
}

func rejectUnknownMigrations(sources []*goose.Source, applied map[int64]time.Time) error {
	known := make(map[int64]struct{}, len(sources))
	for _, source := range sources {
		known[source.Version] = struct{}{}
	}
	var unknown []int64
	for version := range applied {
		if _, ok := known[version]; !ok {
			unknown = append(unknown, version)
		}
	}
	if len(unknown) == 0 {
		return nil
	}
	slices.Sort(unknown)
	return fmt.Errorf(
		"database has applied migration version(s) %v not present in this build; "+
			"recreate the database or add the migration explicitly",
		unknown,
	)
}

func checkAppliedMigrations(
	ctx context.Context,
	q queryer,
	driver string,
	sources []*goose.Source,
) error {
	exists, err := versionTableExists(ctx, q, driver)
	if err != nil {
		return fmt.Errorf("check migration version table: %w", err)
	}
	if !exists {
		return nil
	}
	applied, err := appliedMigrationStates(ctx, q)
	if err != nil {
		return err
	}
	return rejectUnknownMigrations(sources, applied)
}

func versionTableExists(ctx context.Context, q queryer, driver string) (bool, error) {
	switch driver {
	case "sqlite":
		var count int64
		if err := q.QueryRowContext(
			ctx,
			"SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'goose_db_version'",
		).Scan(&count); err != nil {
			return false, err
		}
		return count > 0, nil
	case "postgres":
		var exists bool
		if err := q.QueryRowContext(
			ctx,
			"SELECT to_regclass('goose_db_version') IS NOT NULL",
		).Scan(&exists); err != nil {
			return false, err
		}
		return exists, nil
	default:
		return false, fmt.Errorf("unsupported database driver %q", driver)
	}
}

// sqliteReadOnlyTarget derives the absolute filesystem path and a read-only DSN
// that preserves non-write connection pragmas while preventing journal changes.
func sqliteReadOnlyTarget(dsn string) (string, string, error) {
	base, rawQuery, _ := strings.Cut(dsn, "?")
	path := base
	if strings.HasPrefix(base, "file:") {
		u, err := url.Parse(base)
		if err != nil {
			return "", "", fmt.Errorf("parse sqlite dsn path: %w", err)
		}
		if u.Host != "" && !strings.EqualFold(u.Host, "localhost") {
			return "", "", fmt.Errorf("unsupported sqlite uri host %q", u.Host)
		}
		if u.Path != "" {
			path = u.Path
		} else {
			unescaped, err := url.PathUnescape(u.Opaque)
			if err != nil {
				return "", "", fmt.Errorf("parse sqlite dsn path: %w", err)
			}
			path = unescaped
		}
	}
	if path == "" {
		return "", "", errors.New("sqlite dsn path is empty")
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return "", "", fmt.Errorf("resolve sqlite dsn path: %w", err)
	}
	query, err := url.ParseQuery(rawQuery)
	if err != nil {
		return "", "", fmt.Errorf("parse sqlite dsn query: %w", err)
	}
	query.Set("mode", "ro")
	if pragmas, ok := query["_pragma"]; ok {
		filtered := make([]string, 0, len(pragmas)+1)
		for _, pragma := range pragmas {
			lower := strings.ToLower(pragma)
			if strings.Contains(lower, "journal_mode") ||
				strings.Contains(lower, "synchronous") {
				continue
			}
			filtered = append(filtered, pragma)
		}
		query["_pragma"] = append(filtered, "query_only(1)")
	} else {
		query["_pragma"] = []string{"query_only(1)"}
	}
	u := &url.URL{Scheme: "file", Path: filepath.ToSlash(absPath), RawQuery: query.Encode()}
	return absPath, u.String(), nil
}
