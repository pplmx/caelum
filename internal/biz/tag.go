package biz

import (
	"context"
	"errors"
	"strings"
	"time"
)

// Tag is the domain representation of a post tag.
type Tag struct {
	ID        uint32
	Name      string
	Slug      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// TagRepo defines storage operations for tags.
type TagRepo interface {
	CreateTag(ctx context.Context, tag *Tag) (*Tag, error)
	UpdateTag(ctx context.Context, tag *Tag) (*Tag, error)
	GetTagByID(ctx context.Context, id uint32) (*Tag, error)
	GetTagByName(ctx context.Context, name string) (*Tag, error)
	GetTagsByIDs(ctx context.Context, ids []uint32) ([]*Tag, error)
	ListTags(ctx context.Context, page, pageSize uint32) ([]*Tag, uint32, error)
	DeleteTag(ctx context.Context, id uint32) error
}

// TagUseCase defines the use case for tags.
type TagUseCase struct {
	repo TagRepo
}

// NewTagUseCase creates a new TagUseCase.
func NewTagUseCase(repo TagRepo) *TagUseCase {
	return &TagUseCase{repo: repo}
}

// CreateTag validates and creates a tag.
func (uc *TagUseCase) CreateTag(ctx context.Context, t *Tag) (*Tag, error) {
	if t == nil {
		return nil, invalidf("tag is required")
	}
	name := strings.TrimSpace(t.Name)
	if err := requireText("name", name, 255); err != nil {
		return nil, err
	}
	t.Name = name
	if t.Slug == "" {
		t.Slug = Slugify(name)
	} else {
		t.Slug = strings.TrimSpace(t.Slug)
	}
	if err := validateSlug(t.Slug); err != nil {
		return nil, err
	}

	base := t.Slug
	return withUniqueSlug(base, func(slug string) (*Tag, error) {
		t.Slug = slug
		return uc.repo.CreateTag(ctx, t)
	}, func() (bool, error) {
		return uc.nameTaken(ctx, name, 0)
	})
}

// UpdateTag validates and updates a tag.
func (uc *TagUseCase) UpdateTag(ctx context.Context, t *Tag) (*Tag, error) {
	if t == nil {
		return nil, invalidf("tag is required")
	}
	if t.ID == 0 {
		return nil, invalidf("tag id is required")
	}
	name := strings.TrimSpace(t.Name)
	if err := requireText("name", name, 255); err != nil {
		return nil, err
	}
	t.Name = name
	if t.Slug == "" {
		t.Slug = Slugify(name)
	} else {
		t.Slug = strings.TrimSpace(t.Slug)
	}
	if err := validateSlug(t.Slug); err != nil {
		return nil, err
	}

	base := t.Slug
	return withUniqueSlug(base, func(slug string) (*Tag, error) {
		t.Slug = slug
		return uc.repo.UpdateTag(ctx, t)
	}, func() (bool, error) {
		return uc.nameTaken(ctx, name, t.ID)
	})
}

func (uc *TagUseCase) nameTaken(ctx context.Context, name string, ignoreID uint32) (bool, error) {
	existing, err := uc.repo.GetTagByName(ctx, name)
	if err == nil {
		return existing.ID != ignoreID, nil
	}
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return false, err
}

// GetTagByID returns a tag by ID.
func (uc *TagUseCase) GetTagByID(ctx context.Context, id uint32) (*Tag, error) {
	if id == 0 {
		return nil, invalidf("tag id is required")
	}
	return uc.repo.GetTagByID(ctx, id)
}

// ListTags returns a paginated list of tags.
func (uc *TagUseCase) ListTags(ctx context.Context, page, pageSize uint32) ([]*Tag, uint32, error) {
	return uc.repo.ListTags(ctx, NormalizePage(page), NormalizePageSize(pageSize))
}

// DeleteTag removes a tag by ID.
func (uc *TagUseCase) DeleteTag(ctx context.Context, id uint32) error {
	if id == 0 {
		return invalidf("tag id is required")
	}
	return uc.repo.DeleteTag(ctx, id)
}
