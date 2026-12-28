package biz

import (
	"context"
	"errors"
	"time"
)

// MaxCommentDepth is the maximum number of comment nesting levels, counting
// the root comment as level 1.
const MaxCommentDepth uint32 = 32

// Comment is the domain representation of a blog comment.
type Comment struct {
	ID       uint32
	PostID   uint32
	ParentID *uint32
	Content  string
	Rating   int32
	Nickname string
	Email    string
	Website  string
	// Depth is the zero-based nesting depth populated when loading a parent.
	Depth     uint32
	CreatedAt time.Time
	UpdatedAt time.Time
}

// CommentRepo defines storage operations for comments.
type CommentRepo interface {
	CreateComment(ctx context.Context, comment *Comment) (*Comment, error)
	GetCommentByID(ctx context.Context, id uint32) (*Comment, error)
	// GetCommentsByID returns a page of the comment and its descendants.
	GetCommentsByID(ctx context.Context, id, page, pageSize uint32) ([]*Comment, uint32, error)
	// GetPostCommentsByPostID returns a page of comments belonging to a post.
	GetPostCommentsByPostID(ctx context.Context, postID, page, pageSize uint32) ([]*Comment, uint32, error)
	// DeleteComment removes the comment and all of its descendants.
	DeleteComment(ctx context.Context, id uint32) error
}

// CommentUseCase defines the use case for comments.
type CommentUseCase struct {
	commentRepo CommentRepo
	postRepo    PostRepo
}

// NewCommentUseCase creates a new CommentUseCase.
func NewCommentUseCase(commentRepo CommentRepo, postRepo PostRepo) *CommentUseCase {
	return &CommentUseCase{commentRepo: commentRepo, postRepo: postRepo}
}

// CreateComment validates and creates a comment.
func (uc *CommentUseCase) CreateComment(ctx context.Context, c *Comment) (*Comment, error) {
	if c == nil {
		return nil, invalidf("comment is required")
	}
	if c.PostID == 0 {
		return nil, invalidf("post_id is required")
	}
	if err := requireText("content", c.Content, 2000); err != nil {
		return nil, err
	}
	if c.Rating < 0 || c.Rating > 5 {
		return nil, invalidf("rating must be between 0 and 5")
	}
	if err := checkMaxRunes("nickname", c.Nickname, 255); err != nil {
		return nil, err
	}
	if err := checkEmail(c.Email); err != nil {
		return nil, err
	}
	if err := checkWebsite(c.Website); err != nil {
		return nil, err
	}
	if c.ParentID != nil && *c.ParentID == 0 {
		c.ParentID = nil
	}

	exists, err := uc.postRepo.PostExists(ctx, c.PostID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, invalidf("post %d does not exist", c.PostID)
	}
	if c.ParentID != nil {
		parent, err := uc.commentRepo.GetCommentByID(ctx, *c.ParentID)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				return nil, invalidf("parent comment %d does not exist", *c.ParentID)
			}
			return nil, err
		}
		if parent.PostID != c.PostID {
			return nil, invalidf("parent comment belongs to another post")
		}
		if parent.Depth+1 >= MaxCommentDepth {
			return nil, invalidf("comment nesting exceeds %d levels", MaxCommentDepth)
		}
	}
	return uc.commentRepo.CreateComment(ctx, c)
}

// GetCommentsByID returns a page of a comment and its descendants.
func (uc *CommentUseCase) GetCommentsByID(
	ctx context.Context,
	id, page, pageSize uint32,
) ([]*Comment, uint32, error) {
	if id == 0 {
		return nil, 0, invalidf("comment id is required")
	}
	return uc.commentRepo.GetCommentsByID(
		ctx,
		id,
		NormalizePage(page),
		NormalizePageSize(pageSize),
	)
}

// GetPostCommentsByPostID returns a page of comments for a post.
func (uc *CommentUseCase) GetPostCommentsByPostID(
	ctx context.Context,
	postID, page, pageSize uint32,
) ([]*Comment, uint32, error) {
	if postID == 0 {
		return nil, 0, invalidf("post id is required")
	}
	exists, err := uc.postRepo.PostExists(ctx, postID)
	if err != nil {
		return nil, 0, err
	}
	if !exists {
		return nil, 0, ErrNotFound
	}
	return uc.commentRepo.GetPostCommentsByPostID(
		ctx,
		postID,
		NormalizePage(page),
		NormalizePageSize(pageSize),
	)
}

// DeleteComment removes a comment and all of its descendants.
func (uc *CommentUseCase) DeleteComment(ctx context.Context, id uint32) error {
	if id == 0 {
		return invalidf("comment id is required")
	}
	return uc.commentRepo.DeleteComment(ctx, id)
}
