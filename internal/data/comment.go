package data

import (
	"context"

	"github.com/pplmx/caelum/internal/biz"
	"github.com/pplmx/caelum/internal/data/model"
	"gorm.io/gorm"
)

type commentRepository struct {
	db *gorm.DB
}

// NewCommentRepository creates a GORM-backed comment repository.
func NewCommentRepository(db *gorm.DB) biz.CommentRepo {
	return &commentRepository{db: db}
}

func (r *commentRepository) CreateComment(ctx context.Context, comment *biz.Comment) (*biz.Comment, error) {
	m := &model.Comment{
		Content:  comment.Content,
		PostID:   comment.PostID,
		ParentID: comment.ParentID,
		Rating:   comment.Rating,
		Nickname: comment.Nickname,
		Email:    comment.Email,
		Website:  comment.Website,
	}
	if err := r.db.WithContext(ctx).Omit("Post", "Parent").Create(m).Error; err != nil {
		return nil, translateError(err)
	}
	return commentFromModel(m), nil
}

func (r *commentRepository) GetCommentByID(ctx context.Context, id uint32) (*biz.Comment, error) {
	var m model.Comment
	if err := r.db.WithContext(ctx).First(&m, id).Error; err != nil {
		return nil, translateError(err)
	}
	return commentFromModel(&m), nil
}

func (r *commentRepository) GetCommentsByID(ctx context.Context, id uint32) ([]*biz.Comment, error) {
	var root model.Comment
	if err := r.db.WithContext(ctx).First(&root, id).Error; err != nil {
		return nil, translateError(err)
	}

	result := []*biz.Comment{commentFromModel(&root)}
	frontier := []uint32{root.ID}
	seen := map[uint32]struct{}{root.ID: {}}

	for len(frontier) > 0 {
		var children []model.Comment
		if err := r.db.WithContext(ctx).
			Where("parent_id IN ? AND post_id = ?", frontier, root.PostID).
			Order("id ASC").
			Find(&children).Error; err != nil {
			return nil, err
		}

		next := make([]uint32, 0, len(children))
		for i := range children {
			if _, ok := seen[children[i].ID]; ok {
				continue
			}
			seen[children[i].ID] = struct{}{}
			result = append(result, commentFromModel(&children[i]))
			next = append(next, children[i].ID)
		}
		frontier = next
	}
	return result, nil
}

func (r *commentRepository) GetPostCommentsByPostID(
	ctx context.Context,
	postID, page, pageSize uint32,
) ([]*biz.Comment, uint32, error) {
	query := r.db.WithContext(ctx).Model(&model.Comment{}).Where("post_id = ?", postID)
	models, totalCount, err := listPage[model.Comment](
		query,
		page,
		pageSize,
		"created_at ASC, id ASC",
	)
	if err != nil {
		return nil, 0, err
	}

	comments := make([]*biz.Comment, len(models))
	for i := range models {
		comments[i] = commentFromModel(&models[i])
	}
	return comments, totalCount, nil
}

func (r *commentRepository) DeleteComment(ctx context.Context, id uint32) error {
	result := r.db.WithContext(ctx).Delete(&model.Comment{}, id)
	if result.Error != nil {
		return translateError(result.Error)
	}
	if result.RowsAffected == 0 {
		return biz.ErrNotFound
	}
	return nil
}

func commentFromModel(m *model.Comment) *biz.Comment {
	var parentID *uint32
	if m.ParentID != nil {
		id := *m.ParentID
		parentID = &id
	}
	return &biz.Comment{
		ID:        m.ID,
		PostID:    m.PostID,
		ParentID:  parentID,
		Content:   m.Content,
		Rating:    m.Rating,
		Nickname:  m.Nickname,
		Email:     m.Email,
		Website:   m.Website,
		CreatedAt: m.CreatedAt,
		UpdatedAt: m.UpdatedAt,
	}
}
