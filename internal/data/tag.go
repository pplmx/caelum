package data

import (
	"context"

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
	return createNamed(
		ctx,
		r.db,
		&model.Tag{Name: tag.Name, Slug: tag.Slug},
		tagFromModel,
	)
}

func (r *tagRepository) UpdateTag(ctx context.Context, tag *biz.Tag) (*biz.Tag, error) {
	return updateNamed(
		ctx,
		r.db,
		&model.Tag{},
		tag.ID,
		tag.Name,
		tag.Slug,
		r.GetTagByID,
	)
}

func (r *tagRepository) GetTagByID(ctx context.Context, id uint32) (*biz.Tag, error) {
	return getNamedByID(ctx, r.db, id, tagFromModel)
}

func (r *tagRepository) GetTagByName(ctx context.Context, name string) (*biz.Tag, error) {
	return getNamedByName(ctx, r.db, name, tagFromModel)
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
	return listNamed(ctx, r.db, page, pageSize, tagFromModel)
}

func (r *tagRepository) DeleteTag(ctx context.Context, id uint32) error {
	return deleteNamed[model.Tag](ctx, r.db, id)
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
