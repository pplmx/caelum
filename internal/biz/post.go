package biz

import (
	"context"
	"errors"
	"strings"
	"time"
)

// PostStatus represents the publication state of a post.
type PostStatus string

const (
	// PostStatusDraft is the default state for new posts.
	PostStatusDraft PostStatus = "draft"
	// PostStatusPublished marks a publicly visible post.
	PostStatusPublished PostStatus = "published"
	// PostStatusArchived marks a retired post.
	PostStatusArchived PostStatus = "archived"
)

// MaxPostTags is the maximum number of tags a post may reference.
const MaxPostTags = 100

// Valid reports whether the status is one of the supported post states.
func (s PostStatus) Valid() bool {
	switch s {
	case PostStatusDraft, PostStatusPublished, PostStatusArchived:
		return true
	default:
		return false
	}
}

// Post is the domain representation of a blog post.
type Post struct {
	ID         uint32
	Title      string
	Content    string
	Slug       string
	Status     PostStatus
	Author     string
	CategoryID uint32
	Category   *Category
	Tags       []*Tag
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// PostInput is the full mutable state of a post for create and replace updates.
type PostInput struct {
	Title      string
	Content    string
	Author     string
	Status     PostStatus
	CategoryID uint32
	TagIDs     []uint32
}

// PostRepo defines storage operations for posts.
type PostRepo interface {
	CreatePost(ctx context.Context, post *Post) (*Post, error)
	UpdatePost(ctx context.Context, id uint32, post *Post) (*Post, error)
	GetPostByID(ctx context.Context, id uint32) (*Post, error)
	PostExists(ctx context.Context, id uint32) (bool, error)
	GetPostBySlug(ctx context.Context, slug string) (*Post, error)
	ListPosts(ctx context.Context, opts *ListOptions) ([]*Post, uint32, error)
	DeletePost(ctx context.Context, id uint32) error
	DeletePostBySlug(ctx context.Context, slug string) error
}

// ListOptions defines post listing filters and pagination.
type ListOptions struct {
	Page       uint32
	PageSize   uint32
	Author     string
	CategoryID uint32
	TagID      uint32
	Status     PostStatus
}

// PostUseCase defines the use case for posts.
type PostUseCase struct {
	repo       PostRepo
	categories CategoryRepo
	tags       TagRepo
}

// NewPostUseCase creates a new PostUseCase.
func NewPostUseCase(repo PostRepo, categories CategoryRepo, tags TagRepo) *PostUseCase {
	return &PostUseCase{repo: repo, categories: categories, tags: tags}
}

// Create creates a post, generating a unique slug from the title.
func (uc *PostUseCase) Create(ctx context.Context, input PostInput) (*Post, error) {
	if input.Status == "" {
		input.Status = PostStatusDraft
	}
	post, err := uc.preparePost(ctx, input)
	if err != nil {
		return nil, err
	}

	base := Slugify(post.Title)
	return withUniqueSlug(base, func(slug string) (*Post, error) {
		candidate := *post
		candidate.Slug = slug
		return uc.repo.CreatePost(ctx, &candidate)
	}, nil)
}

// Update replaces the mutable state of an existing post.
func (uc *PostUseCase) Update(ctx context.Context, id uint32, input PostInput) (*Post, error) {
	if id == 0 {
		return nil, invalidf("post id is required")
	}
	post, err := uc.preparePost(ctx, input)
	if err != nil {
		return nil, err
	}
	post.ID = id
	return uc.repo.UpdatePost(ctx, id, post)
}

func (uc *PostUseCase) preparePost(ctx context.Context, input PostInput) (*Post, error) {
	if err := requireText("title", input.Title, 100); err != nil {
		return nil, err
	}
	if err := requireText("content", input.Content, 10000); err != nil {
		return nil, err
	}
	if err := checkMaxRunes("author", input.Author, 255); err != nil {
		return nil, err
	}

	status := input.Status
	if !status.Valid() {
		return nil, invalidf("invalid post status %q", status)
	}

	var category *Category
	if input.CategoryID != 0 {
		found, err := uc.categories.GetCategoryByID(ctx, input.CategoryID)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				return nil, invalidf("category %d does not exist", input.CategoryID)
			}
			return nil, err
		}
		category = found
	}

	tags, err := uc.resolveTags(ctx, input.TagIDs)
	if err != nil {
		return nil, err
	}

	return &Post{
		Title:      input.Title,
		Content:    input.Content,
		Status:     status,
		Author:     input.Author,
		CategoryID: input.CategoryID,
		Category:   category,
		Tags:       tags,
	}, nil
}

func (uc *PostUseCase) resolveTags(ctx context.Context, ids []uint32) ([]*Tag, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	if len(ids) > MaxPostTags {
		return nil, invalidf("at most %d tags are allowed", MaxPostTags)
	}

	unique := make([]uint32, 0, len(ids))
	seen := make(map[uint32]struct{}, len(ids))
	for _, id := range ids {
		if id == 0 {
			return nil, invalidf("tag id is required")
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}

	found, err := uc.tags.GetTagsByIDs(ctx, unique)
	if err != nil {
		return nil, err
	}
	byID := make(map[uint32]*Tag, len(found))
	for _, tag := range found {
		byID[tag.ID] = tag
	}

	tags := make([]*Tag, 0, len(unique))
	for _, id := range unique {
		tag, ok := byID[id]
		if !ok {
			return nil, invalidf("tag %d does not exist", id)
		}
		tags = append(tags, tag)
	}
	return tags, nil
}

// GetByID returns a post by ID.
func (uc *PostUseCase) GetByID(ctx context.Context, id uint32) (*Post, error) {
	if id == 0 {
		return nil, invalidf("post id is required")
	}
	return uc.repo.GetPostByID(ctx, id)
}

// GetBySlug returns a post by slug.
func (uc *PostUseCase) GetBySlug(ctx context.Context, slug string) (*Post, error) {
	if strings.TrimSpace(slug) == "" {
		return nil, invalidf("slug is required")
	}
	if err := checkMaxRunes("slug", slug, 255); err != nil {
		return nil, err
	}
	return uc.repo.GetPostBySlug(ctx, slug)
}

// List returns a filtered, paginated list of posts.
func (uc *PostUseCase) List(ctx context.Context, opts *ListOptions) ([]*Post, uint32, error) {
	normalized := &ListOptions{}
	if opts != nil {
		*normalized = *opts
	}
	if normalized.Author != "" {
		if err := checkMaxRunes("author", normalized.Author, 255); err != nil {
			return nil, 0, err
		}
	}
	if normalized.Status != "" && !normalized.Status.Valid() {
		return nil, 0, invalidf("invalid post status %q", normalized.Status)
	}
	normalized.Page = NormalizePage(normalized.Page)
	normalized.PageSize = NormalizePageSize(normalized.PageSize)
	return uc.repo.ListPosts(ctx, normalized)
}

// Delete removes a post by ID.
func (uc *PostUseCase) Delete(ctx context.Context, id uint32) error {
	if id == 0 {
		return invalidf("post id is required")
	}
	return uc.repo.DeletePost(ctx, id)
}

// DeleteBySlug removes a post by slug.
func (uc *PostUseCase) DeleteBySlug(ctx context.Context, slug string) error {
	if strings.TrimSpace(slug) == "" {
		return invalidf("slug is required")
	}
	if err := checkMaxRunes("slug", slug, 255); err != nil {
		return err
	}
	return uc.repo.DeletePostBySlug(ctx, slug)
}
