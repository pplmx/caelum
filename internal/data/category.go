package data

import (
	"context"
	"time"

	"github.com/pplmx/caelum/internal/biz"
	"github.com/pplmx/caelum/internal/data/model"
	"gorm.io/gorm"
)

type categoryRepository struct {
	db *gorm.DB
}

// NewCategoryRepository creates a GORM-backed category repository.
func NewCategoryRepository(db *gorm.DB) biz.CategoryRepo {
	return &categoryRepository{db: db}
}

func (r *categoryRepository) CreateCategory(ctx context.Context, category *biz.Category) (*biz.Category, error) {
	m := &model.Category{Name: category.Name, Slug: category.Slug}
	if err := r.db.WithContext(ctx).Create(m).Error; err != nil {
		return nil, translateError(err)
	}
	return categoryFromModel(m), nil
}

func (r *categoryRepository) UpdateCategory(ctx context.Context, category *biz.Category) (*biz.Category, error) {
	result := r.db.WithContext(ctx).Model(&model.Category{}).
		Where("id = ?", category.ID).
		Updates(map[string]any{
			"name":       category.Name,
			"slug":       category.Slug,
			"updated_at": time.Now().UTC(),
		})
	if result.Error != nil {
		return nil, translateError(result.Error)
	}
	if result.RowsAffected == 0 {
		return nil, biz.ErrNotFound
	}
	return r.GetCategoryByID(ctx, category.ID)
}

func (r *categoryRepository) GetCategoryByID(ctx context.Context, id uint32) (*biz.Category, error) {
	var m model.Category
	if err := r.db.WithContext(ctx).First(&m, id).Error; err != nil {
		return nil, translateError(err)
	}
	return categoryFromModel(&m), nil
}

func (r *categoryRepository) GetCategoryByName(ctx context.Context, name string) (*biz.Category, error) {
	var m model.Category
	if err := r.db.WithContext(ctx).Where("name = ?", name).First(&m).Error; err != nil {
		return nil, translateError(err)
	}
	return categoryFromModel(&m), nil
}

func (r *categoryRepository) ListCategories(ctx context.Context, page, pageSize uint32) ([]*biz.Category, uint32, error) {
	query := r.db.WithContext(ctx).Model(&model.Category{})
	models, totalCount, err := listPage[model.Category](query, page, pageSize, "id ASC")
	if err != nil {
		return nil, 0, err
	}

	categories := make([]*biz.Category, len(models))
	for i := range models {
		categories[i] = categoryFromModel(&models[i])
	}
	return categories, totalCount, nil
}

func (r *categoryRepository) DeleteCategory(ctx context.Context, id uint32) error {
	result := r.db.WithContext(ctx).Delete(&model.Category{}, id)
	if result.Error != nil {
		return translateError(result.Error)
	}
	if result.RowsAffected == 0 {
		return biz.ErrNotFound
	}
	return nil
}

func categoryFromModel(m *model.Category) *biz.Category {
	return &biz.Category{
		ID:        m.ID,
		Name:      m.Name,
		Slug:      m.Slug,
		CreatedAt: m.CreatedAt,
		UpdatedAt: m.UpdatedAt,
	}
}
