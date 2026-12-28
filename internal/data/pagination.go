package data

import (
	"fmt"

	"github.com/pplmx/caelum/internal/biz"
	"gorm.io/gorm"
)

func countToUint32(total int64) (uint32, error) {
	if total < 0 || total > int64(1<<32-1) {
		return 0, fmt.Errorf("count %d out of range for uint32", total)
	}
	//nolint:gosec // total is range-checked against uint32 above.
	return uint32(total), nil
}

func pageOffset(page, pageSize uint32) (int, bool) {
	offset := int64(page-1) * int64(pageSize)
	if offset > biz.MaxPageOffset {
		return 0, false
	}
	//nolint:gosec // offset is bounded by biz.MaxPageOffset.
	return int(offset), true
}

// listPage counts and fetches a normalized page from a GORM query.
func listPage[T any](
	query *gorm.DB,
	page, pageSize uint32,
	order string,
) ([]T, uint32, error) {
	page = biz.NormalizePage(page)
	pageSize = biz.NormalizePageSize(pageSize)

	var total int64
	if err := query.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	totalCount, err := countToUint32(total)
	if err != nil {
		return nil, 0, err
	}
	offset, ok := pageOffset(page, pageSize)
	if !ok {
		return []T{}, totalCount, nil
	}

	var rows []T
	if err := query.
		Order(order).
		Offset(offset).
		Limit(int(pageSize)).
		Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, totalCount, nil
}
