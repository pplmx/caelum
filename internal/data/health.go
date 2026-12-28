package data

import (
	"context"
	"errors"

	"github.com/pplmx/caelum/internal/health"
	"gorm.io/gorm"
)

// NewDBChecker returns a readiness checker backed by a database ping.
func NewDBChecker(db *gorm.DB) health.Checker {
	return health.CheckerFunc(func(ctx context.Context) error {
		if db == nil {
			return errors.New("database is not configured")
		}
		sqlDB, err := db.DB()
		if err != nil {
			return err
		}
		if sqlDB == nil {
			return errors.New("database connection pool is unavailable")
		}
		return sqlDB.PingContext(ctx)
	})
}
