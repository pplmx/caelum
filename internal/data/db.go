package data

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/pplmx/caelum/internal/config"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

const (
	startupPingTimeout = 5 * time.Second
	migrationTimeout   = 5 * time.Minute
)

// NewDBConn opens the configured database, verifies connectivity, optionally
// applies pending versioned migrations, and returns a cleanup function that
// closes the connection pool.
func NewDBConn(cfg *config.Config, logger *slog.Logger) (*gorm.DB, func(), error) {
	return NewDBConnContext(context.Background(), cfg, logger)
}

// NewDBConnContext is NewDBConn with a caller-provided context. Cancellation
// interrupts database ping and startup migrations.
func NewDBConnContext(
	ctx context.Context,
	cfg *config.Config,
	logger *slog.Logger,
) (*gorm.DB, func(), error) {
	if cfg == nil {
		return nil, nil, errors.New("database config is required")
	}
	if err := cfg.Validate(); err != nil {
		return nil, nil, fmt.Errorf("validate config: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}

	dbCfg := cfg.DB.WithDefaults()
	driver := normalizeDriver(dbCfg.Driver)
	db, err := connect(dbCfg, driver, logger)
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() {
		closeDB(db)
	}

	pingCtx, cancelPing := context.WithTimeout(ctx, startupPingTimeout)
	err = pingDB(pingCtx, db)
	cancelPing()
	if err != nil {
		cleanup()
		return nil, nil, fmt.Errorf("ping database: %w", err)
	}

	if dbCfg.AutoMigrate {
		migrateCtx, cancelMigrate := context.WithTimeout(ctx, migrationTimeout)
		applied, migrateErr := migrate(migrateCtx, db, driver)
		cancelMigrate()
		if migrateErr != nil {
			cleanup()
			return nil, nil, fmt.Errorf("auto migrate: %w", migrateErr)
		}
		if logger != nil && applied > 0 {
			logger.Info("database migrations applied",
				slog.String("driver", driver),
				slog.Int("count", applied),
			)
		}
	}
	return db, cleanup, nil
}

func normalizeDriver(driver string) string {
	return strings.ToLower(strings.TrimSpace(driver))
}

func connect(dbCfg config.DBConfig, driver string, logger *slog.Logger) (*gorm.DB, error) {
	gormConfig := &gorm.Config{
		TranslateError: true,
		Logger:         newGormLogger(logger),
		NowFunc: func() time.Time {
			return time.Now().UTC()
		},
	}
	switch driver {
	case "sqlite":
		return connectSQLite(dbCfg.DSN, gormConfig)
	case "postgres":
		return connectPostgres(dbCfg, gormConfig)
	default:
		return nil, fmt.Errorf("unsupported database driver %q", dbCfg.Driver)
	}
}

func pingDB(ctx context.Context, db *gorm.DB) error {
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	return sqlDB.PingContext(ctx)
}

func connectSQLite(dsn string, gormConfig *gorm.Config) (*gorm.DB, error) {
	if dsn == "" {
		dsn = ":memory:"
	}
	db, err := gorm.Open(sqlite.Open(withSQLitePragmas(dsn)), gormConfig)
	if err != nil {
		return nil, err
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	// SQLite has a single writer; a single connection avoids SQLITE_BUSY and
	// keeps an in-memory database attached to the same connection.
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)
	return db, nil
}

func withSQLitePragmas(dsn string) string {
	var pragmas []string
	if !strings.Contains(dsn, "_pragma=busy_timeout") {
		pragmas = append(pragmas, "_pragma=busy_timeout(5000)")
	}
	if !strings.Contains(dsn, "_pragma=foreign_keys") {
		pragmas = append(pragmas, "_pragma=foreign_keys(1)")
	}
	if !isSQLiteMemory(dsn) {
		if !strings.Contains(dsn, "_pragma=journal_mode") {
			pragmas = append(pragmas, "_pragma=journal_mode(WAL)")
		}
		if !strings.Contains(dsn, "_pragma=synchronous") {
			pragmas = append(pragmas, "_pragma=synchronous(NORMAL)")
		}
	}
	if len(pragmas) == 0 {
		return dsn
	}
	separator := "?"
	if strings.Contains(dsn, "?") {
		separator = "&"
	}
	return dsn + separator + strings.Join(pragmas, "&")
}

func isSQLiteMemory(dsn string) bool {
	return dsn == ":memory:" ||
		strings.Contains(dsn, ":memory:") ||
		strings.Contains(dsn, "mode=memory")
}

func connectPostgres(dbCfg config.DBConfig, gormConfig *gorm.Config) (*gorm.DB, error) {
	if strings.TrimSpace(dbCfg.DSN) == "" {
		return nil, errors.New("postgres dsn is required")
	}
	db, err := gorm.Open(postgres.Open(dbCfg.DSN), gormConfig)
	if err != nil {
		return nil, err
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	maxOpen := dbCfg.MaxOpenConns
	maxIdle := min(max(dbCfg.MaxIdleConns, 0), maxOpen)
	sqlDB.SetMaxOpenConns(maxOpen)
	sqlDB.SetMaxIdleConns(maxIdle)
	if dbCfg.ConnMaxLifetime > 0 {
		sqlDB.SetConnMaxLifetime(dbCfg.ConnMaxLifetime)
	}
	if dbCfg.ConnMaxIdleTime > 0 {
		sqlDB.SetConnMaxIdleTime(dbCfg.ConnMaxIdleTime)
	}
	return db, nil
}

func closeDB(db *gorm.DB) {
	if sqlDB, err := db.DB(); err == nil && sqlDB != nil {
		_ = sqlDB.Close()
	}
}
