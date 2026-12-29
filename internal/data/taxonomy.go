package data

import (
	"context"
	"time"

	"github.com/pplmx/caelum/internal/biz"
	"gorm.io/gorm"
)

func createNamed[M any, T any](
	ctx context.Context,
	db *gorm.DB,
	m *M,
	toDomain func(*M) *T,
) (*T, error) {
	if err := db.WithContext(ctx).Create(m).Error; err != nil {
		return nil, translateError(err)
	}
	return toDomain(m), nil
}

func updateNamed[T any](
	ctx context.Context,
	db *gorm.DB,
	table any,
	id uint32,
	name, slug string,
	getByID func(context.Context, uint32) (*T, error),
) (*T, error) {
	result := db.WithContext(ctx).Model(table).Where("id = ?", id).Updates(map[string]any{
		"name":       name,
		"slug":       slug,
		"updated_at": time.Now().UTC(),
	})
	if result.Error != nil {
		return nil, translateError(result.Error)
	}
	if result.RowsAffected == 0 {
		return nil, biz.ErrNotFound
	}
	return getByID(ctx, id)
}

func getNamedByID[M any, T any](
	ctx context.Context,
	db *gorm.DB,
	id uint32,
	toDomain func(*M) *T,
) (*T, error) {
	var m M
	if err := db.WithContext(ctx).First(&m, id).Error; err != nil {
		return nil, translateError(err)
	}
	return toDomain(&m), nil
}

func getNamedByName[M any, T any](
	ctx context.Context,
	db *gorm.DB,
	name string,
	toDomain func(*M) *T,
) (*T, error) {
	var m M
	if err := db.WithContext(ctx).Where("name = ?", name).First(&m).Error; err != nil {
		return nil, translateError(err)
	}
	return toDomain(&m), nil
}

func listNamed[M any, T any](
	ctx context.Context,
	db *gorm.DB,
	page, pageSize uint32,
	toDomain func(*M) *T,
) ([]*T, uint32, error) {
	query := db.WithContext(ctx).Model(new(M))
	models, totalCount, err := listPage[M](query, page, pageSize, "id ASC")
	if err != nil {
		return nil, 0, err
	}
	result := make([]*T, len(models))
	for i := range models {
		result[i] = toDomain(&models[i])
	}
	return result, totalCount, nil
}

func deleteNamed[M any](ctx context.Context, db *gorm.DB, id uint32) error {
	result := db.WithContext(ctx).Delete(new(M), id)
	if result.Error != nil {
		return translateError(result.Error)
	}
	if result.RowsAffected == 0 {
		return biz.ErrNotFound
	}
	return nil
}
