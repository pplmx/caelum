package data

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/pplmx/caelum/internal/biz"
	"github.com/pplmx/caelum/internal/data/model"
	"gorm.io/gorm"
)

const commentDeleteChunkSize = 500

const (
	commentSubtreeCTE = `WITH RECURSIVE subtree(id) AS (
		SELECT id FROM comments WHERE id = ?
		UNION
		SELECT c.id FROM comments c JOIN subtree s ON c.parent_id = s.id
	)`
	commentDeleteCTE = `WITH RECURSIVE subtree(id, depth) AS (
		SELECT id, 0 FROM comments WHERE id = ?
		UNION
		SELECT c.id, s.depth + 1 FROM comments c JOIN subtree s ON c.parent_id = s.id
	)`
	commentAncestorsCTE = `WITH RECURSIVE ancestors(id, parent_id, depth) AS (
		SELECT id, parent_id, 0 FROM comments WHERE id = ?
		UNION
		SELECT c.id, c.parent_id, a.depth + 1
		FROM comments c JOIN ancestors a ON c.id = a.parent_id
	)`
	postCommentsDeleteCTE = `WITH RECURSIVE tree(id, depth) AS (
		SELECT id, 0 FROM comments WHERE post_id = ? AND parent_id IS NULL
		UNION
		SELECT c.id, t.depth + 1
		FROM comments c JOIN tree t ON c.parent_id = t.id
		WHERE c.post_id = ?
	)`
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
	if err := r.db.WithContext(ctx).Create(m).Error; err != nil {
		return nil, translateError(err)
	}
	return commentFromModel(m), nil
}

func (r *commentRepository) GetCommentByID(ctx context.Context, id uint32) (*biz.Comment, error) {
	var m model.Comment
	if err := r.db.WithContext(ctx).First(&m, id).Error; err != nil {
		return nil, translateError(err)
	}
	depth, err := loadCommentDepth(ctx, r.db, id)
	if err != nil {
		return nil, err
	}
	comment := commentFromModel(&m)
	comment.Depth = depth
	return comment, nil
}

func loadCommentDepth(ctx context.Context, db *gorm.DB, id uint32) (uint32, error) {
	var depth sql.NullInt64
	if err := db.WithContext(ctx).
		Raw(commentAncestorsCTE+" SELECT MAX(depth) FROM ancestors", id).
		Scan(&depth).Error; err != nil {
		return 0, err
	}
	if !depth.Valid || depth.Int64 < 0 {
		return 0, biz.ErrNotFound
	}
	if depth.Int64 > int64(^uint32(0)) {
		return 0, fmt.Errorf("comment %d depth %d overflows uint32", id, depth.Int64)
	}
	//nolint:gosec // depth range is checked above.
	return uint32(depth.Int64), nil
}

func (r *commentRepository) GetCommentsByID(
	ctx context.Context,
	id, page, pageSize uint32,
) ([]*biz.Comment, uint32, error) {
	page = biz.NormalizePage(page)
	pageSize = biz.NormalizePageSize(pageSize)

	var total int64
	if err := r.db.WithContext(ctx).
		Raw(commentSubtreeCTE+" SELECT COUNT(*) FROM comments c JOIN subtree s ON c.id = s.id", id).
		Scan(&total).Error; err != nil {
		return nil, 0, err
	}
	totalCount, err := countToUint32(total)
	if err != nil {
		return nil, 0, err
	}
	if totalCount == 0 {
		return nil, 0, biz.ErrNotFound
	}

	offset, ok := pageOffset(page, pageSize)
	if !ok {
		return []*biz.Comment{}, totalCount, nil
	}

	var models []model.Comment
	if err := r.db.WithContext(ctx).
		Raw(
			commentSubtreeCTE+
				" SELECT c.* FROM comments c JOIN subtree s ON c.id = s.id"+
				" ORDER BY c.created_at ASC, c.id ASC LIMIT ? OFFSET ?",
			id,
			int(pageSize),
			offset,
		).
		Scan(&models).Error; err != nil {
		return nil, 0, err
	}
	comments := make([]*biz.Comment, len(models))
	for i := range models {
		comments[i] = commentFromModel(&models[i])
	}
	return comments, totalCount, nil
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
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var ids []uint32
		if err := tx.Raw(commentDeleteCTE+" SELECT id FROM subtree ORDER BY depth DESC", id).
			Scan(&ids).Error; err != nil {
			return err
		}
		if len(ids) == 0 {
			return biz.ErrNotFound
		}
		affected, err := deleteCommentIDs(tx, ids)
		if err != nil {
			return err
		}
		if affected == 0 {
			return biz.ErrNotFound
		}
		return nil
	})
	return translateError(err)
}

func deleteCommentsForPost(tx *gorm.DB, postID uint32) error {
	var ids []uint32
	if err := tx.Raw(
		postCommentsDeleteCTE+" SELECT id FROM tree ORDER BY depth DESC",
		postID,
		postID,
	).Scan(&ids).Error; err != nil {
		return err
	}
	_, err := deleteCommentIDs(tx, ids)
	return err
}

func deleteCommentIDs(tx *gorm.DB, ids []uint32) (int64, error) {
	var affected int64
	for start := 0; start < len(ids); start += commentDeleteChunkSize {
		end := min(start+commentDeleteChunkSize, len(ids))
		result := tx.Where("id IN ?", ids[start:end]).Delete(&model.Comment{})
		if result.Error != nil {
			return 0, result.Error
		}
		affected += result.RowsAffected
	}
	return affected, nil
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
