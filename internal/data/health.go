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
		return pingDB(ctx, db)
	})
}
