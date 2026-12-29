package data

import (
	"context"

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
	return createNamed(
		ctx,
		r.db,
		&model.Category{Name: category.Name, Slug: category.Slug},
		categoryFromModel,
	)
}

func (r *categoryRepository) UpdateCategory(ctx context.Context, category *biz.Category) (*biz.Category, error) {
	return updateNamed(
		ctx,
		r.db,
		&model.Category{},
		category.ID,
		category.Name,
		category.Slug,
		r.GetCategoryByID,
	)
}

func (r *categoryRepository) GetCategoryByID(ctx context.Context, id uint32) (*biz.Category, error) {
	return getNamedByID(ctx, r.db, id, categoryFromModel)
}

func (r *categoryRepository) GetCategoryByName(ctx context.Context, name string) (*biz.Category, error) {
	return getNamedByName(ctx, r.db, name, categoryFromModel)
}

func (r *categoryRepository) ListCategories(ctx context.Context, page, pageSize uint32) ([]*biz.Category, uint32, error) {
	return listNamed(ctx, r.db, page, pageSize, categoryFromModel)
}

func (r *categoryRepository) DeleteCategory(ctx context.Context, id uint32) error {
	return deleteNamed[model.Category](ctx, r.db, id)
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
