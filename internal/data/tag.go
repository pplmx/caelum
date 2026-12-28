package data

import (
	"context"
	"time"

	"github.com/pplmx/caelum/internal/biz"
	"github.com/pplmx/caelum/internal/data/model"
	"gorm.io/gorm"
)

type tagRepository struct {
	db *gorm.DB
}

// NewTagRepository creates a GORM-backed tag repository.
func NewTagRepository(db *gorm.DB) biz.TagRepo {
	return &tagRepository{db: db}
}

func (r *tagRepository) CreateTag(ctx context.Context, tag *biz.Tag) (*biz.Tag, error) {
	m := &model.Tag{Name: tag.Name, Slug: tag.Slug}
	if err := r.db.WithContext(ctx).Create(m).Error; err != nil {
		return nil, translateError(err)
	}
	return tagFromModel(m), nil
}

func (r *tagRepository) UpdateTag(ctx context.Context, tag *biz.Tag) (*biz.Tag, error) {
	result := r.db.WithContext(ctx).Model(&model.Tag{}).
		Where("id = ?", tag.ID).
		Updates(map[string]any{
			"name":       tag.Name,
			"slug":       tag.Slug,
			"updated_at": time.Now().UTC(),
		})
	if result.Error != nil {
		return nil, translateError(result.Error)
	}
	if result.RowsAffected == 0 {
		return nil, biz.ErrNotFound
	}
	return r.GetTagByID(ctx, tag.ID)
}

func (r *tagRepository) GetTagByID(ctx context.Context, id uint32) (*biz.Tag, error) {
	var m model.Tag
	if err := r.db.WithContext(ctx).First(&m, id).Error; err != nil {
		return nil, translateError(err)
	}
	return tagFromModel(&m), nil
}

func (r *tagRepository) GetTagByName(ctx context.Context, name string) (*biz.Tag, error) {
	var m model.Tag
	if err := r.db.WithContext(ctx).Where("name = ?", name).First(&m).Error; err != nil {
		return nil, translateError(err)
	}
	return tagFromModel(&m), nil
}

func (r *tagRepository) GetTagsByIDs(ctx context.Context, ids []uint32) ([]*biz.Tag, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var models []model.Tag
	if err := r.db.WithContext(ctx).Where("id IN ?", ids).Find(&models).Error; err != nil {
		return nil, translateError(err)
	}
	tags := make([]*biz.Tag, len(models))
	for i := range models {
		tags[i] = tagFromModel(&models[i])
	}
	return tags, nil
}

func (r *tagRepository) ListTags(ctx context.Context, page, pageSize uint32) ([]*biz.Tag, uint32, error) {
	query := r.db.WithContext(ctx).Model(&model.Tag{})
	models, totalCount, err := listPage[model.Tag](query, page, pageSize, "id ASC")
	if err != nil {
		return nil, 0, err
	}

	tags := make([]*biz.Tag, len(models))
	for i := range models {
		tags[i] = tagFromModel(&models[i])
	}
	return tags, totalCount, nil
}

func (r *tagRepository) DeleteTag(ctx context.Context, id uint32) error {
	result := r.db.WithContext(ctx).Delete(&model.Tag{}, id)
	if result.Error != nil {
		return translateError(result.Error)
	}
	if result.RowsAffected == 0 {
		return biz.ErrNotFound
	}
	return nil
}

func tagFromModel(m *model.Tag) *biz.Tag {
	return &biz.Tag{
		ID:        m.ID,
		Name:      m.Name,
		Slug:      m.Slug,
		CreatedAt: m.CreatedAt,
		UpdatedAt: m.UpdatedAt,
	}
}
