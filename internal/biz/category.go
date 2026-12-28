package biz

import (
	"context"
	"errors"
	"strings"
	"time"
)

// Category is the domain representation of a post category.
type Category struct {
	ID        uint32
	Name      string
	Slug      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// CategoryRepo defines storage operations for categories.
type CategoryRepo interface {
	CreateCategory(ctx context.Context, category *Category) (*Category, error)
	UpdateCategory(ctx context.Context, category *Category) (*Category, error)
	GetCategoryByID(ctx context.Context, id uint32) (*Category, error)
	GetCategoryByName(ctx context.Context, name string) (*Category, error)
	ListCategories(ctx context.Context, page, pageSize uint32) ([]*Category, uint32, error)
	DeleteCategory(ctx context.Context, id uint32) error
}

// CategoryUseCase defines the use case for categories.
type CategoryUseCase struct {
	repo CategoryRepo
}

// NewCategoryUseCase creates a new CategoryUseCase.
func NewCategoryUseCase(repo CategoryRepo) *CategoryUseCase {
	return &CategoryUseCase{repo: repo}
}

// CreateCategory validates and creates a category.
func (uc *CategoryUseCase) CreateCategory(ctx context.Context, c *Category) (*Category, error) {
	if c == nil {
		return nil, invalidf("category is required")
	}
	name := strings.TrimSpace(c.Name)
	if err := requireText("name", name, 255); err != nil {
		return nil, err
	}
	c.Name = name
	if c.Slug == "" {
		c.Slug = Slugify(name)
	} else {
		c.Slug = strings.TrimSpace(c.Slug)
	}
	if err := validateSlug(c.Slug); err != nil {
		return nil, err
	}

	base := c.Slug
	return withUniqueSlug(base, func(slug string) (*Category, error) {
		c.Slug = slug
		return uc.repo.CreateCategory(ctx, c)
	}, func() (bool, error) {
		return uc.nameTaken(ctx, name, 0)
	})
}

// UpdateCategory validates and updates a category.
func (uc *CategoryUseCase) UpdateCategory(ctx context.Context, c *Category) (*Category, error) {
	if c == nil {
		return nil, invalidf("category is required")
	}
	if c.ID == 0 {
		return nil, invalidf("category id is required")
	}
	name := strings.TrimSpace(c.Name)
	if err := requireText("name", name, 255); err != nil {
		return nil, err
	}
	c.Name = name
	if c.Slug == "" {
		c.Slug = Slugify(name)
	} else {
		c.Slug = strings.TrimSpace(c.Slug)
	}
	if err := validateSlug(c.Slug); err != nil {
		return nil, err
	}

	base := c.Slug
	return withUniqueSlug(base, func(slug string) (*Category, error) {
		c.Slug = slug
		return uc.repo.UpdateCategory(ctx, c)
	}, func() (bool, error) {
		return uc.nameTaken(ctx, name, c.ID)
	})
}

func (uc *CategoryUseCase) nameTaken(ctx context.Context, name string, ignoreID uint32) (bool, error) {
	existing, err := uc.repo.GetCategoryByName(ctx, name)
	if err == nil {
		return existing.ID != ignoreID, nil
	}
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return false, err
}

// GetCategoryByID returns a category by ID.
func (uc *CategoryUseCase) GetCategoryByID(ctx context.Context, id uint32) (*Category, error) {
	if id == 0 {
		return nil, invalidf("category id is required")
	}
	return uc.repo.GetCategoryByID(ctx, id)
}

// ListCategories returns a paginated list of categories.
func (uc *CategoryUseCase) ListCategories(ctx context.Context, page, pageSize uint32) ([]*Category, uint32, error) {
	return uc.repo.ListCategories(ctx, NormalizePage(page), NormalizePageSize(pageSize))
}

// DeleteCategory removes a category by ID.
func (uc *CategoryUseCase) DeleteCategory(ctx context.Context, id uint32) error {
	if id == 0 {
		return invalidf("category id is required")
	}
	return uc.repo.DeleteCategory(ctx, id)
}
