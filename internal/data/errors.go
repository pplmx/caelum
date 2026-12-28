package data

import (
	"errors"
	"fmt"

	"github.com/pplmx/caelum/internal/biz"
	"gorm.io/gorm"
)

func translateError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return biz.ErrNotFound
	case errors.Is(err, gorm.ErrDuplicatedKey):
		return biz.ErrConflict
	case errors.Is(err, gorm.ErrForeignKeyViolated):
		return fmt.Errorf("%w: referenced resource does not exist", biz.ErrInvalidArgument)
	default:
		return err
	}
}
