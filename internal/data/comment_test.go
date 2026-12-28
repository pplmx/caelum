package data

import (
	"errors"
	"fmt"
	"testing"

	"github.com/pplmx/caelum/internal/biz"
	"github.com/pplmx/caelum/internal/data/model"
	"gorm.io/gorm"
)

func insertDeepCommentChain(t *testing.T, db *gorm.DB, depth int) (postID, rootID, leafID uint32) {
	t.Helper()
	post := &model.Post{
		Title:   fmt.Sprintf("Deep %d", depth),
		Content: "body",
		Slug:    fmt.Sprintf("deep-%d", depth),
		Status:  "draft",
	}
	if err := db.Create(post).Error; err != nil {
		t.Fatalf("create post: %v", err)
	}
	var parentID *uint32
	err := db.Transaction(func(tx *gorm.DB) error {
		for i := range depth {
			comment := &model.Comment{
				Content:  fmt.Sprintf("comment %d", i),
				PostID:   post.ID,
				ParentID: parentID,
			}
			if err := tx.Create(comment).Error; err != nil {
				return err
			}
			id := comment.ID
			parentID = &id
			if i == 0 {
				rootID = id
			}
			leafID = id
		}
		return nil
	})
	if err != nil {
		t.Fatalf("create comment chain: %v", err)
	}
	return post.ID, rootID, leafID
}

func countComments(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	var count int64
	if err := db.Model(&model.Comment{}).Count(&count).Error; err != nil {
		t.Fatalf("count comments: %v", err)
	}
	return count
}

func TestCommentThreadPaginationAndDeepDelete(t *testing.T) {
	db := openTestDB(t)
	repo := NewCommentRepository(db)
	postID, rootID, leafID := insertDeepCommentChain(t, db, 1100)

	firstPage, total, err := repo.GetCommentsByID(t.Context(), rootID, 1, 100)
	if err != nil {
		t.Fatalf("GetCommentsByID(first page) error = %v", err)
	}
	if total != 1100 || len(firstPage) != 100 {
		t.Fatalf("first page total=%d len=%d, want total=1100 len=100", total, len(firstPage))
	}
	if firstPage[0].ID != rootID {
		t.Fatalf("first page root ID = %d, want %d", firstPage[0].ID, rootID)
	}
	lastPage, total, err := repo.GetCommentsByID(t.Context(), rootID, 11, 100)
	if err != nil {
		t.Fatalf("GetCommentsByID(last page) error = %v", err)
	}
	if total != 1100 || len(lastPage) != 100 {
		t.Fatalf("last page total=%d len=%d, want total=1100 len=100", total, len(lastPage))
	}
	if lastPage[len(lastPage)-1].ID != leafID {
		t.Fatalf("last comment ID = %d, want leaf %d", lastPage[len(lastPage)-1].ID, leafID)
	}

	leaf, err := repo.GetCommentByID(t.Context(), leafID)
	if err != nil {
		t.Fatalf("GetCommentByID(leaf) error = %v", err)
	}
	if leaf.Depth != 1099 {
		t.Fatalf("leaf depth = %d, want 1099", leaf.Depth)
	}

	if _, _, err := repo.GetCommentsByID(t.Context(), 999999, 1, 10); !errors.Is(err, biz.ErrNotFound) {
		t.Fatalf("GetCommentsByID(missing) error = %v, want ErrNotFound", err)
	}

	if err := repo.DeleteComment(t.Context(), rootID); err != nil {
		t.Fatalf("DeleteComment(deep root) error = %v", err)
	}
	if remaining := countComments(t, db); remaining != 0 {
		t.Fatalf("comments remaining after deep delete = %d, want 0", remaining)
	}

	var post model.Post
	if err := db.First(&post, postID).Error; err != nil {
		t.Fatalf("post should remain after comment delete: %v", err)
	}
}

func TestDeletePostWithDeepComments(t *testing.T) {
	db := openTestDB(t)
	postRepo := NewPostRepository(db)
	postID, _, _ := insertDeepCommentChain(t, db, 1100)

	if err := postRepo.DeletePost(t.Context(), postID); err != nil {
		t.Fatalf("DeletePost() error = %v", err)
	}
	if remaining := countComments(t, db); remaining != 0 {
		t.Fatalf("comments remaining after post delete = %d, want 0", remaining)
	}
	var count int64
	if err := db.Model(&model.Post{}).Where("id = ?", postID).Count(&count).Error; err != nil {
		t.Fatalf("count posts: %v", err)
	}
	if count != 0 {
		t.Fatalf("posts remaining = %d, want 0", count)
	}
}
