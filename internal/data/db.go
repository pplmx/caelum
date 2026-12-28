package data

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/pplmx/caelum/internal/config"
	"github.com/pplmx/caelum/internal/data/model"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// NewDBConn opens the configured database, optionally migrates the schema, and
// returns a cleanup function that closes the connection pool.
func NewDBConn(cfg *config.Config, logger *slog.Logger) (*gorm.DB, func(), error) {
	if cfg == nil {
		return nil, nil, errors.New("database config is required")
	}

	dbCfg := cfg.DB.WithDefaults()
	db, err := connect(dbCfg, logger)
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() {
		closeDB(db)
	}

	if dbCfg.AutoMigrate {
		tables := []any{
			&model.Category{},
			&model.Tag{},
			&model.Post{},
			&model.PostTag{},
			&model.Comment{},
		}
		if err := db.AutoMigrate(tables...); err != nil {
			cleanup()
			return nil, nil, fmt.Errorf("auto migrate: %w", err)
		}
	}
	return db, cleanup, nil
}

func connect(dbCfg config.DBConfig, logger *slog.Logger) (*gorm.DB, error) {
	gormConfig := &gorm.Config{
		TranslateError: true,
		Logger:         newGormLogger(logger),
		NowFunc: func() time.Time {
			return time.Now().UTC()
		},
	}
	switch strings.ToLower(strings.TrimSpace(dbCfg.Driver)) {
	case "sqlite":
		return connectSQLite(dbCfg.DSN, gormConfig)
	case "postgres":
		return connectPostgres(dbCfg, gormConfig)
	default:
		return nil, fmt.Errorf("unsupported database driver %q", dbCfg.Driver)
	}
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
	if len(pragmas) == 0 {
		return dsn
	}
	separator := "?"
	if strings.Contains(dsn, "?") {
		separator = "&"
	}
	return dsn + separator + strings.Join(pragmas, "&")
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
