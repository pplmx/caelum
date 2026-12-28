package data

import (
	"context"
	"errors"
	"time"

	"github.com/pplmx/caelum/internal/biz"
	"github.com/pplmx/caelum/internal/data/model"
	"gorm.io/gorm"
)

type postRepository struct {
	db *gorm.DB
}

// NewPostRepository creates a GORM-backed post repository.
func NewPostRepository(db *gorm.DB) biz.PostRepo {
	return &postRepository{db: db}
}

func (r *postRepository) CreatePost(ctx context.Context, post *biz.Post) (*biz.Post, error) {
	m := postToModel(post)
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Omit("Category").Create(m).Error; err != nil {
			return err
		}
		return replacePostTags(tx, m.ID, post.Tags)
	})
	if err != nil {
		return nil, translateError(err)
	}
	return r.getPost(ctx, r.db, m.ID)
}

func (r *postRepository) UpdatePost(ctx context.Context, id uint32, post *biz.Post) (*biz.Post, error) {
	updates := map[string]any{
		"title":       post.Title,
		"content":     post.Content,
		"status":      string(post.Status),
		"author":      post.Author,
		"category_id": optionalID(post.CategoryID),
		"updated_at":  time.Now().UTC(),
	}
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&model.Post{}).Where("id = ?", id).Updates(updates)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return replacePostTags(tx, id, post.Tags)
	})
	if err != nil {
		return nil, translateError(err)
	}
	return r.getPost(ctx, r.db, id)
}

func (r *postRepository) GetPostByID(ctx context.Context, id uint32) (*biz.Post, error) {
	return r.getPost(ctx, r.db, id)
}

func (r *postRepository) PostExists(ctx context.Context, id uint32) (bool, error) {
	var m model.Post
	err := r.db.WithContext(ctx).Select("id").First(&m, id).Error
	if err == nil {
		return true, nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	return false, translateError(err)
}

func (r *postRepository) GetPostBySlug(ctx context.Context, slug string) (*biz.Post, error) {
	var m model.Post
	if err := r.db.WithContext(ctx).Preload("Category").
		Where("slug = ?", slug).First(&m).Error; err != nil {
		return nil, translateError(err)
	}
	return r.postWithTags(ctx, r.db, &m)
}

func (r *postRepository) ListPosts(ctx context.Context, opts *biz.ListOptions) ([]*biz.Post, uint32, error) {
	if opts == nil {
		opts = &biz.ListOptions{}
	}

	query := r.db.WithContext(ctx).Model(&model.Post{})
	if opts.Author != "" {
		query = query.Where("author = ?", opts.Author)
	}
	if opts.CategoryID != 0 {
		query = query.Where("category_id = ?", opts.CategoryID)
	}
	if opts.TagID != 0 {
		tagged := r.db.WithContext(ctx).Model(&model.PostTag{}).
			Select("post_id").
			Where("tag_id = ?", opts.TagID)
		query = query.Where("id IN (?)", tagged)
	}
	if opts.Status != "" {
		query = query.Where("status = ?", string(opts.Status))
	}

	models, totalCount, err := listPage[model.Post](
		query.Preload("Category"),
		opts.Page,
		opts.PageSize,
		"created_at DESC, id DESC",
	)
	if err != nil {
		return nil, 0, err
	}

	postIDs := make([]uint32, len(models))
	for i := range models {
		postIDs[i] = models[i].ID
	}
	tagsByPost, err := loadPostTags(ctx, r.db, postIDs)
	if err != nil {
		return nil, 0, translateError(err)
	}

	posts := make([]*biz.Post, len(models))
	for i := range models {
		posts[i] = postFromModel(&models[i], tagsByPost[models[i].ID])
	}
	return posts, totalCount, nil
}

func (r *postRepository) DeletePost(ctx context.Context, id uint32) error {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := deleteCommentsForPost(tx, id); err != nil {
			return err
		}
		result := tx.Delete(&model.Post{}, id)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
	return translateError(err)
}

func (r *postRepository) DeletePostBySlug(ctx context.Context, slug string) error {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var m model.Post
		if err := tx.Select("id").Where("slug = ?", slug).First(&m).Error; err != nil {
			return err
		}
		if err := deleteCommentsForPost(tx, m.ID); err != nil {
			return err
		}
		result := tx.Delete(&model.Post{}, m.ID)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
	return translateError(err)
}

func (r *postRepository) getPost(ctx context.Context, db *gorm.DB, id uint32) (*biz.Post, error) {
	var m model.Post
	if err := db.WithContext(ctx).Preload("Category").First(&m, id).Error; err != nil {
		return nil, translateError(err)
	}
	return r.postWithTags(ctx, db, &m)
}

func (r *postRepository) postWithTags(ctx context.Context, db *gorm.DB, m *model.Post) (*biz.Post, error) {
	tagsByPost, err := loadPostTags(ctx, db, []uint32{m.ID})
	if err != nil {
		return nil, translateError(err)
	}
	return postFromModel(m, tagsByPost[m.ID]), nil
}

type postTagRow struct {
	PostID    uint32
	ID        uint32
	Name      string
	Slug      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

func loadPostTags(ctx context.Context, db *gorm.DB, postIDs []uint32) (map[uint32][]*biz.Tag, error) {
	result := make(map[uint32][]*biz.Tag)
	if len(postIDs) == 0 {
		return result, nil
	}

	var rows []postTagRow
	if err := db.WithContext(ctx).
		Table("post_tags AS pt").
		Select("pt.post_id, tags.id, tags.name, tags.slug, tags.created_at, tags.updated_at").
		Joins("JOIN tags ON tags.id = pt.tag_id").
		Where("pt.post_id IN ?", postIDs).
		Order("tags.name ASC, tags.id ASC").
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.PostID] = append(result[row.PostID], &biz.Tag{
			ID:        row.ID,
			Name:      row.Name,
			Slug:      row.Slug,
			CreatedAt: row.CreatedAt,
			UpdatedAt: row.UpdatedAt,
		})
	}
	return result, nil
}

func replacePostTags(tx *gorm.DB, postID uint32, tags []*biz.Tag) error {
	if err := tx.Exec("DELETE FROM post_tags WHERE post_id = ?", postID).Error; err != nil {
		return err
	}
	if len(tags) == 0 {
		return nil
	}
	links := make([]model.PostTag, len(tags))
	for i, tag := range tags {
		links[i] = model.PostTag{PostID: postID, TagID: tag.ID}
	}
	return tx.Create(&links).Error
}

func postToModel(post *biz.Post) *model.Post {
	return &model.Post{
		Title:      post.Title,
		Content:    post.Content,
		Slug:       post.Slug,
		Status:     string(post.Status),
		Author:     post.Author,
		CategoryID: optionalID(post.CategoryID),
	}
}

func postFromModel(m *model.Post, tags []*biz.Tag) *biz.Post {
	post := &biz.Post{
		ID:        m.ID,
		Title:     m.Title,
		Content:   m.Content,
		Slug:      m.Slug,
		Status:    biz.PostStatus(m.Status),
		Author:    m.Author,
		Tags:      tags,
		CreatedAt: m.CreatedAt,
		UpdatedAt: m.UpdatedAt,
	}
	if m.CategoryID != nil {
		post.CategoryID = *m.CategoryID
	}
	if m.Category != nil {
		post.Category = categoryFromModel(m.Category)
	}
	return post
}

func optionalID(id uint32) *uint32 {
	if id == 0 {
		return nil
	}
	return &id
}
