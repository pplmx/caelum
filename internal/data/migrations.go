package data

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"path/filepath"
	"time"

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
	withLock bool,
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
	if withLock && driver == "postgres" {
		locker, lockerErr := lock.NewPostgresSessionLocker(
			lock.WithLockTimeout(1, 300),
			lock.WithUnlockTimeout(1, 60),
		)
		if lockerErr != nil {
			return nil, fmt.Errorf("create postgres migration locker: %w", lockerErr)
		}
		opts = append(opts, goose.WithSessionLocker(locker))
	}
	provider, err := goose.NewProvider(dialect, sqlDB, migrations, opts...)
	if err != nil {
		return nil, fmt.Errorf("create migration provider: %w", err)
	}
	return provider, nil
}

// migrate applies all pending versioned schema migrations and returns how many
// migrations were applied. It is safe to call repeatedly.
func migrate(ctx context.Context, db *gorm.DB, driver string) (int, error) {
	sqlDB, err := db.DB()
	if err != nil {
		return 0, fmt.Errorf("get sql database: %w", err)
	}
	provider, err := migrationProvider(driver, sqlDB, true)
	if err != nil {
		return 0, err
	}
	results, err := provider.Up(ctx)
	if err != nil {
		return 0, fmt.Errorf("apply migrations: %w", err)
	}
	return len(results), nil
}

// MigrationStatuses returns the state of every embedded migration for driver.
// It uses a provider without a session locker so status checks never block on
// an in-progress migration.
func MigrationStatuses(
	ctx context.Context,
	db *gorm.DB,
	driver string,
) ([]MigrationStatus, error) {
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("get sql database: %w", err)
	}
	provider, err := migrationProvider(normalizeDriver(driver), sqlDB, false)
	if err != nil {
		return nil, err
	}
	statuses, err := provider.Status(ctx)
	if err != nil {
		return nil, fmt.Errorf("read migration status: %w", err)
	}
	result := make([]MigrationStatus, 0, len(statuses))
	for _, status := range statuses {
		if status == nil || status.Source == nil {
			continue
		}
		result = append(result, MigrationStatus{
			Version:   status.Source.Version,
			Name:      filepath.Base(status.Source.Path),
			State:     string(status.State),
			AppliedAt: status.AppliedAt,
		})
	}
	return result, nil
}
