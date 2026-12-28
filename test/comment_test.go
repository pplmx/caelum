package test

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/pplmx/caelum/internal/biz"
)

func TestCommentLifecycle(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	ctx := t.Context()

	threadPost, err := env.postUC.Create(ctx, biz.PostInput{Title: "Thread Post", Content: "body"})
	if err != nil {
		t.Fatalf("Create(thread post) error = %v", err)
	}
	otherPost, err := env.postUC.Create(ctx, biz.PostInput{Title: "Other Post", Content: "body"})
	if err != nil {
		t.Fatalf("Create(other post) error = %v", err)
	}

	status, body := env.request(http.MethodPost, "/api/v1/comments", map[string]any{"content": "hello"})
	if status != http.StatusBadRequest {
		t.Fatalf("create comment without post_id status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodPost, "/api/v1/comments", map[string]any{
		"post_id": threadPost.ID,
		"content": "",
	})
	if status != http.StatusBadRequest {
		t.Fatalf("create empty comment status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodPost, "/api/v1/comments", map[string]any{
		"post_id": threadPost.ID,
		"content": "   ",
	})
	if status != http.StatusBadRequest || body["message"] != "content is required" {
		t.Fatalf("create blank comment status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodPost, "/api/v1/comments", map[string]any{
		"post_id": threadPost.ID,
		"content": strings.Repeat("a", 2001),
	})
	if status != http.StatusBadRequest {
		t.Fatalf("create oversized comment status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodPost, "/api/v1/comments", map[string]any{
		"post_id": 99999,
		"content": "ghost",
	})
	if status != http.StatusBadRequest {
		t.Fatalf("create comment on missing post status = %d, body = %v", status, body)
	}

	status, body = env.request(http.MethodPost, "/api/v1/comments", map[string]any{
		"post_id":  threadPost.ID,
		"content":  "hello",
		"rating":   5,
		"nickname": "alice",
	})
	if status != http.StatusOK {
		t.Fatalf("create comment status = %d, body = %v", status, body)
	}
	helloComment := objectField(t, body, "comment")
	helloID := fieldID(t, helloComment)
	if helloComment["postId"] != float64(threadPost.ID) || helloComment["content"] != "hello" ||
		helloComment["rating"] != float64(5) || helloComment["nickname"] != "alice" {
		t.Fatalf("unexpected comment: %v", helloComment)
	}
	if _, ok := helloComment["parentId"]; ok {
		t.Fatalf("root comment should omit parentId, got %v", helloComment)
	}
	if helloComment["createdAt"] == nil || helloComment["updatedAt"] == nil {
		t.Fatalf("comment response missing timestamps: %v", helloComment)
	}

	status, body = env.request(http.MethodPost, "/api/v1/comments", map[string]any{
		"post_id": threadPost.ID,
		"content": strings.Repeat("a", 2000),
	})
	if status != http.StatusOK {
		t.Fatalf("create max-length comment status = %d, body = %v", status, body)
	}
	maxCommentID := fieldID(t, objectField(t, body, "comment"))

	// Delete the first two comments to keep thread assertions focused.
	for _, id := range []uint32{helloID, maxCommentID} {
		status, body = env.request(http.MethodDelete, fmt.Sprintf("/api/v1/comments/%d", id), nil)
		if status != http.StatusOK || body["success"] != true {
			t.Fatalf("delete comment %d status = %d, body = %v", id, status, body)
		}
	}

	status, body = env.request(http.MethodPost, "/api/v1/comments", map[string]any{
		"post_id": threadPost.ID,
		"content": "parent",
	})
	if status != http.StatusOK {
		t.Fatalf("create parent comment status = %d, body = %v", status, body)
	}
	parentID := fieldID(t, objectField(t, body, "comment"))

	status, body = env.request(http.MethodPost, "/api/v1/comments", map[string]any{
		"post_id":   threadPost.ID,
		"parent_id": parentID,
		"content":   "child",
	})
	if status != http.StatusOK {
		t.Fatalf("create child comment status = %d, body = %v", status, body)
	}
	child := objectField(t, body, "comment")
	childID := fieldID(t, child)
	if child["parentId"] != float64(parentID) {
		t.Fatalf("child parentId = %v, want %d", child["parentId"], parentID)
	}

	status, body = env.request(http.MethodPost, "/api/v1/comments", map[string]any{
		"post_id":   threadPost.ID,
		"parent_id": childID,
		"content":   "grandchild",
	})
	if status != http.StatusOK {
		t.Fatalf("create grandchild comment status = %d, body = %v", status, body)
	}

	status, body = env.request(http.MethodPost, "/api/v1/comments", map[string]any{
		"post_id":   otherPost.ID,
		"parent_id": parentID,
		"content":   "cross-post child",
	})
	if status != http.StatusBadRequest {
		t.Fatalf("create cross-post comment status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodPost, "/api/v1/comments", map[string]any{
		"post_id":   threadPost.ID,
		"parent_id": 99999,
		"content":   "orphan reply",
	})
	if status != http.StatusBadRequest || body["reason"] != "INVALID_ARGUMENT" {
		t.Fatalf("create comment with missing parent status = %d, body = %v", status, body)
	}

	status, body = env.request(http.MethodGet, fmt.Sprintf("/api/v1/posts/%d/comments", threadPost.ID), nil)
	if status != http.StatusOK || body["totalCount"] != float64(3) {
		t.Fatalf("list post comments status = %d, body = %v", status, body)
	}
	if comments := listField(t, body, "comments"); len(comments) != 3 {
		t.Fatalf("list post comments = %d items, want 3", len(comments))
	}

	status, body = env.request(http.MethodGet,
		fmt.Sprintf("/api/v1/posts/%d/comments?page=1&page_size=2", threadPost.ID), nil)
	if status != http.StatusOK || body["totalCount"] != float64(3) {
		t.Fatalf("paginated post comments status = %d, body = %v", status, body)
	}
	if comments := listField(t, body, "comments"); len(comments) != 2 {
		t.Fatalf("paginated post comments = %d items, want 2", len(comments))
	}
	status, body = env.request(http.MethodGet,
		fmt.Sprintf("/api/v1/posts/%d/comments?page=2&page_size=2", threadPost.ID), nil)
	if status != http.StatusOK || len(listField(t, body, "comments")) != 1 {
		t.Fatalf("paginated post comments page 2 status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodGet, fmt.Sprintf("/api/v1/posts/%d/comments?page=0", threadPost.ID), nil)
	if status != http.StatusBadRequest {
		t.Fatalf("post comments page 0 status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodGet, "/api/v1/posts/99999/comments", nil)
	if status != http.StatusNotFound {
		t.Fatalf("post comments for missing post status = %d, body = %v", status, body)
	}

	status, body = env.request(http.MethodGet, fmt.Sprintf("/api/v1/comments/%d/thread", parentID), nil)
	if status != http.StatusOK {
		t.Fatalf("get comment thread status = %d, body = %v", status, body)
	}
	if comments := listField(t, body, "comments"); len(comments) != 3 {
		t.Fatalf("comment thread = %d items, want 3", len(comments))
	}

	status, body = env.request(http.MethodDelete, fmt.Sprintf("/api/v1/comments/%d", childID), nil)
	if status != http.StatusOK || body["success"] != true {
		t.Fatalf("delete child comment status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodGet, fmt.Sprintf("/api/v1/posts/%d/comments", threadPost.ID), nil)
	if status != http.StatusOK || body["totalCount"] != float64(1) {
		t.Fatalf("comments after cascade delete status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodGet, fmt.Sprintf("/api/v1/comments/%d/thread", childID), nil)
	if status != http.StatusNotFound {
		t.Fatalf("get deleted comment thread status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodDelete, fmt.Sprintf("/api/v1/comments/%d", childID), nil)
	if status != http.StatusNotFound {
		t.Fatalf("delete missing comment status = %d, body = %v", status, body)
	}

	if _, err := env.commentUC.GetCommentsByID(ctx, childID); !errors.Is(err, biz.ErrNotFound) {
		t.Fatalf("GetCommentsByID(deleted) error = %v, want ErrNotFound", err)
	}
}

func TestCommentDeleteCascadesDescendants(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	post, err := env.postUC.Create(t.Context(), biz.PostInput{Title: "Thread", Content: "body"})
	if err != nil {
		t.Fatalf("Create(post) error = %v", err)
	}

	status, body := env.request(http.MethodPost, "/api/v1/comments", map[string]any{
		"post_id": post.ID,
		"content": "root",
	})
	if status != http.StatusOK {
		t.Fatalf("create root comment status = %d, body = %v", status, body)
	}
	rootID := fieldID(t, objectField(t, body, "comment"))
	status, body = env.request(http.MethodPost, "/api/v1/comments", map[string]any{
		"post_id":   post.ID,
		"parent_id": rootID,
		"content":   "child",
	})
	if status != http.StatusOK {
		t.Fatalf("create child comment status = %d, body = %v", status, body)
	}
	childID := fieldID(t, objectField(t, body, "comment"))
	status, body = env.request(http.MethodPost, "/api/v1/comments", map[string]any{
		"post_id":   post.ID,
		"parent_id": childID,
		"content":   "grandchild",
	})
	if status != http.StatusOK {
		t.Fatalf("create grandchild comment status = %d, body = %v", status, body)
	}

	status, body = env.request(http.MethodDelete, fmt.Sprintf("/api/v1/comments/%d", rootID), nil)
	if status != http.StatusOK || body["success"] != true {
		t.Fatalf("delete root comment status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodGet, fmt.Sprintf("/api/v1/posts/%d/comments", post.ID), nil)
	if status != http.StatusOK || body["totalCount"] != float64(0) {
		t.Fatalf("post comments after cascade = %d, body = %v", status, body)
	}
}
