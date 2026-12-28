package data

import (
	"context"
	"embed"
	"fmt"
	"io/fs"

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

// migrate applies all pending versioned schema migrations and returns how many
// migrations were applied. It is safe to call repeatedly.
func migrate(ctx context.Context, db *gorm.DB, driver string) (int, error) {
	sqlDB, err := db.DB()
	if err != nil {
		return 0, fmt.Errorf("get sql database: %w", err)
	}
	dialect, dir, err := migrationTarget(driver)
	if err != nil {
		return 0, err
	}
	migrations, err := fs.Sub(migrationFiles, dir)
	if err != nil {
		return 0, fmt.Errorf("load %s migrations: %w", driver, err)
	}
	opts := []goose.ProviderOption{
		goose.WithDisableGlobalRegistry(true),
		goose.WithLogger(goose.NopLogger()),
	}
	if driver == "postgres" {
		locker, lockerErr := lock.NewPostgresSessionLocker(
			lock.WithLockTimeout(1, 300),
			lock.WithUnlockTimeout(1, 60),
		)
		if lockerErr != nil {
			return 0, fmt.Errorf("create postgres migration locker: %w", lockerErr)
		}
		opts = append(opts, goose.WithSessionLocker(locker))
	}
	provider, err := goose.NewProvider(dialect, sqlDB, migrations, opts...)
	if err != nil {
		return 0, fmt.Errorf("create migration provider: %w", err)
	}
	results, err := provider.Up(ctx)
	if err != nil {
		return 0, fmt.Errorf("apply migrations: %w", err)
	}
	return len(results), nil
}
