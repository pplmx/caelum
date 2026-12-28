package test

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/pplmx/caelum/internal/biz"
)

func TestPostLifecycle(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	category := env.createCategory("Go")
	tagKratos := env.createTag("Kratos")
	tagGo := env.createTag("Go")

	// Proto validation rejects missing required fields and invalid statuses.
	status, body := env.request(http.MethodPost, "/api/v1/posts", map[string]any{"content": "body"})
	if status != http.StatusBadRequest {
		t.Fatalf("create invalid post status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodPost, "/api/v1/posts", map[string]any{
		"title":   "Invalid status",
		"content": "body",
		"status":  "POST_STATUS_UNSPECIFIED",
	})
	if status != http.StatusBadRequest {
		t.Fatalf("create unspecified status status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodPost, "/api/v1/posts", map[string]any{
		"title":       "Missing category",
		"content":     "body",
		"category_id": 99999,
	})
	if status != http.StatusBadRequest || body["reason"] != "INVALID_ARGUMENT" {
		t.Fatalf("create post with missing category status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodPost, "/api/v1/posts", map[string]any{
		"title":   "Missing tag",
		"content": "body",
		"tag_ids": []uint32{99999},
	})
	if status != http.StatusBadRequest || body["reason"] != "INVALID_ARGUMENT" {
		t.Fatalf("create post with missing tag status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodPost, "/api/v1/posts", map[string]any{
		"title":   "Duplicate tags",
		"content": "body",
		"tag_ids": []uint32{tagGo.ID, tagGo.ID},
	})
	if status != http.StatusBadRequest {
		t.Fatalf("create post with duplicate tags status = %d, body = %v", status, body)
	}

	status, body = env.request(http.MethodPost, "/api/v1/posts", map[string]any{
		"title":       "Hello World!",
		"content":     "first body",
		"author":      "alice",
		"category_id": category.ID,
		"tag_ids":     []uint32{tagKratos.ID, tagGo.ID},
		"status":      "POST_STATUS_PUBLISHED",
	})
	if status != http.StatusOK {
		t.Fatalf("create post status = %d, body = %v", status, body)
	}
	firstPost := objectField(t, body, "post")
	postID := fieldID(t, firstPost)
	if firstPost["slug"] != "hello-world" || firstPost["status"] != "POST_STATUS_PUBLISHED" ||
		firstPost["author"] != "alice" {
		t.Fatalf("unexpected created post: %v", firstPost)
	}
	gotCategory := objectField(t, firstPost, "category")
	if fieldID(t, gotCategory) != category.ID || gotCategory["name"] != "Go" ||
		gotCategory["slug"] != "go" {
		t.Fatalf("unexpected post category: %v", gotCategory)
	}
	if names := tagNames(t, firstPost); len(names) != 2 || names[0] != "Go" || names[1] != "Kratos" {
		t.Fatalf("post tags = %v, want [Go Kratos]", names)
	}
	if firstPost["createdAt"] == nil || firstPost["updatedAt"] == nil {
		t.Fatalf("create response missing timestamps: %v", firstPost)
	}
	createdAt, _ := firstPost["createdAt"].(string)

	// Duplicate title receives a unique slug suffix and defaults to draft.
	status, body = env.request(http.MethodPost, "/api/v1/posts", map[string]any{
		"title":   "Hello World!",
		"content": "second body",
	})
	if status != http.StatusOK {
		t.Fatalf("create duplicate-title post status = %d, body = %v", status, body)
	}
	secondPost := objectField(t, body, "post")
	secondID := fieldID(t, secondPost)
	if secondID == postID {
		t.Fatalf("second post reused id %d", postID)
	}
	if secondPost["slug"] != "hello-world-2" || secondPost["status"] != "POST_STATUS_DRAFT" {
		t.Fatalf("unexpected second post: %v", secondPost)
	}
	if _, ok := secondPost["author"]; ok {
		t.Fatalf("empty author should be omitted, got %v", secondPost)
	}
	if categoryValue, ok := secondPost["category"]; ok && categoryValue != nil {
		t.Fatalf("post without category should have null category, got %v", categoryValue)
	}
	if tags := listField(t, secondPost, "tags"); len(tags) != 0 {
		t.Fatalf("post without tags should have no tags, got %v", tags)
	}

	status, body = env.request(http.MethodGet, fmt.Sprintf("/api/v1/posts/%d", postID), nil)
	if status != http.StatusOK {
		t.Fatalf("get post status = %d, body = %v", status, body)
	}
	gotPost := objectField(t, body, "post")
	if gotPost["title"] != "Hello World!" || gotPost["content"] != "first body" ||
		gotPost["slug"] != "hello-world" || gotPost["author"] != "alice" ||
		fieldID(t, objectField(t, gotPost, "category")) != category.ID ||
		gotPost["createdAt"] != createdAt {
		t.Fatalf("unexpected post response: %v", gotPost)
	}

	status, body = env.request(http.MethodGet, "/api/v1/posts/slug/hello-world", nil)
	if status != http.StatusOK || fieldID(t, objectField(t, body, "post")) != postID {
		t.Fatalf("get post by slug status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodGet, "/api/v1/posts/99999", nil)
	if status != http.StatusNotFound {
		t.Fatalf("get missing post status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodGet, "/api/v1/posts/slug/missing", nil)
	if status != http.StatusNotFound {
		t.Fatalf("get missing post slug status = %d, body = %v", status, body)
	}

	// Replace update changes all mutable fields and replaces tag links.
	status, body = env.request(http.MethodPut, fmt.Sprintf("/api/v1/posts/%d", postID), map[string]any{
		"title":       "Updated title",
		"content":     "updated body",
		"author":      "bob",
		"status":      "POST_STATUS_ARCHIVED",
		"category_id": category.ID,
		"tag_ids":     []uint32{tagGo.ID},
	})
	if status != http.StatusOK {
		t.Fatalf("update post status = %d, body = %v", status, body)
	}
	updatedPost := objectField(t, body, "post")
	if updatedPost["title"] != "Updated title" || updatedPost["content"] != "updated body" ||
		updatedPost["author"] != "bob" || updatedPost["slug"] != "hello-world" ||
		updatedPost["status"] != "POST_STATUS_ARCHIVED" || updatedPost["createdAt"] != createdAt {
		t.Fatalf("unexpected updated post response: %v", updatedPost)
	}
	if names := tagNames(t, updatedPost); len(names) != 1 || names[0] != "Go" {
		t.Fatalf("updated post tags = %v, want [Go]", names)
	}

	// Omitting category_id and author clears them; an empty tag list clears tags.
	status, body = env.request(http.MethodPut, fmt.Sprintf("/api/v1/posts/%d", postID), map[string]any{
		"title":   "Updated title",
		"content": "updated body",
		"status":  "POST_STATUS_DRAFT",
	})
	if status != http.StatusOK {
		t.Fatalf("clear post metadata status = %d, body = %v", status, body)
	}
	updatedPost = objectField(t, body, "post")
	if categoryValue, ok := updatedPost["category"]; ok && categoryValue != nil {
		t.Fatalf("cleared category should be null, got %v", categoryValue)
	}
	if _, ok := updatedPost["author"]; ok {
		t.Fatalf("cleared author should be omitted, got %v", updatedPost)
	}
	if tags := listField(t, updatedPost, "tags"); len(tags) != 0 {
		t.Fatalf("cleared tags = %v, want empty", tags)
	}

	status, body = env.request(http.MethodPut, fmt.Sprintf("/api/v1/posts/%d", postID), map[string]any{
		"title":   "Updated title",
		"content": "updated body",
		"status":  "POST_STATUS_UNSPECIFIED",
	})
	if status != http.StatusBadRequest {
		t.Fatalf("update unspecified status status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodPut, fmt.Sprintf("/api/v1/posts/%d", postID), map[string]any{
		"content": "updated body",
		"status":  "POST_STATUS_DRAFT",
	})
	if status != http.StatusBadRequest {
		t.Fatalf("update missing title status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodPut, fmt.Sprintf("/api/v1/posts/%d", postID), map[string]any{
		"title":   "Updated title",
		"content": "updated body",
		"status":  "POST_STATUS_DRAFT",
		"tag_ids": []uint32{99999},
	})
	if status != http.StatusBadRequest || body["reason"] != "INVALID_ARGUMENT" {
		t.Fatalf("update with missing tag status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodPut, "/api/v1/posts/99999", map[string]any{
		"title":   "x",
		"content": "body",
		"status":  "POST_STATUS_DRAFT",
	})
	if status != http.StatusNotFound {
		t.Fatalf("update missing post status = %d, body = %v", status, body)
	}

	// Reassociate a tag, create a comment, then delete the post.
	status, body = env.request(http.MethodPut, fmt.Sprintf("/api/v1/posts/%d", postID), map[string]any{
		"title":   "Updated title",
		"content": "updated body",
		"status":  "POST_STATUS_DRAFT",
		"tag_ids": []uint32{tagKratos.ID},
	})
	if status != http.StatusOK {
		t.Fatalf("reassociate post tag status = %d, body = %v", status, body)
	}
	cascadeComment, err := env.commentUC.CreateComment(t.Context(), &biz.Comment{
		PostID:  postID,
		Content: "comment on post",
	})
	if err != nil {
		t.Fatalf("CreateComment(on post) error = %v", err)
	}

	status, body = env.request(http.MethodDelete, fmt.Sprintf("/api/v1/posts/%d", postID), nil)
	if status != http.StatusOK || body["success"] != true {
		t.Fatalf("delete post status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodGet, fmt.Sprintf("/api/v1/posts/%d", postID), nil)
	if status != http.StatusNotFound {
		t.Fatalf("get deleted post status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodDelete, fmt.Sprintf("/api/v1/posts/%d", postID), nil)
	if status != http.StatusNotFound {
		t.Fatalf("delete missing post status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodGet, fmt.Sprintf("/api/v1/posts/%d/comments", postID), nil)
	if status != http.StatusNotFound {
		t.Fatalf("comments of deleted post status = %d, body = %v", status, body)
	}
	if _, _, err := env.commentUC.GetCommentsByID(t.Context(), cascadeComment.ID, 1, 10); !errors.Is(err, biz.ErrNotFound) {
		t.Fatalf("GetCommentsByID(cascade) error = %v, want ErrNotFound", err)
	}

	// Cascading join-row deletion must allow deleting the previously linked tag.
	status, body = env.request(http.MethodDelete, fmt.Sprintf("/api/v1/tags/%d", tagKratos.ID), nil)
	if status != http.StatusOK || body["success"] != true {
		t.Fatalf("delete previously linked tag status = %d, body = %v", status, body)
	}

	// Hard delete frees the slug for reuse and exposes slug deletion.
	status, body = env.request(http.MethodPost, "/api/v1/posts", map[string]any{
		"title":   "Hello World!",
		"content": "recreated",
	})
	if status != http.StatusOK {
		t.Fatalf("recreate post status = %d, body = %v", status, body)
	}
	recreated := objectField(t, body, "post")
	if recreated["slug"] != "hello-world" {
		t.Fatalf("recreated slug = %v, want hello-world", recreated["slug"])
	}
	status, body = env.request(http.MethodDelete, "/api/v1/posts/slug/hello-world", nil)
	if status != http.StatusOK || body["success"] != true {
		t.Fatalf("delete post by slug status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodDelete, "/api/v1/posts/slug/hello-world", nil)
	if status != http.StatusNotFound {
		t.Fatalf("delete missing post by slug status = %d, body = %v", status, body)
	}
}

func TestPostListAndFilters(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	category := env.createCategory("Tech")
	tag := env.createTag("Go")
	otherTag := env.createTag("Rust")

	first, err := env.postUC.Create(t.Context(), biz.PostInput{
		Title:      "First",
		Content:    "body",
		Author:     "alice",
		Status:     biz.PostStatusPublished,
		CategoryID: category.ID,
		TagIDs:     []uint32{tag.ID},
	})
	if err != nil {
		t.Fatalf("Create(first) error = %v", err)
	}
	if _, err := env.postUC.Create(t.Context(), biz.PostInput{
		Title:   "Second",
		Content: "body",
		Author:  "bob",
		TagIDs:  []uint32{otherTag.ID},
	}); err != nil {
		t.Fatalf("Create(second) error = %v", err)
	}

	status, body := env.request(http.MethodGet, "/api/v1/posts", nil)
	if status != http.StatusOK || body["totalCount"] != float64(2) {
		t.Fatalf("list posts status = %d, body = %v", status, body)
	}
	if posts := listField(t, body, "posts"); len(posts) != 2 {
		t.Fatalf("list posts = %d items, want 2", len(posts))
	}

	status, body = env.request(http.MethodGet, "/api/v1/posts?page=1&page_size=1", nil)
	if status != http.StatusOK || body["totalCount"] != float64(2) ||
		len(listField(t, body, "posts")) != 1 {
		t.Fatalf("list posts page 1 status = %d, body = %v", status, body)
	}

	query := url.Values{
		"author":      {"alice"},
		"category_id": {fmt.Sprint(category.ID)},
		"tag_id":      {fmt.Sprint(tag.ID)},
		"status":      {"POST_STATUS_PUBLISHED"},
	}
	status, body = env.request(http.MethodGet, "/api/v1/posts?"+query.Encode(), nil)
	if status != http.StatusOK || body["totalCount"] != float64(1) {
		t.Fatalf("filtered list status = %d, body = %v", status, body)
	}
	posts := listField(t, body, "posts")
	if len(posts) != 1 {
		t.Fatalf("filtered posts = %v", posts)
	}
	if fieldID(t, posts[0].(map[string]any)) != first.ID {
		t.Fatalf("filtered post id = %v, want %d", posts[0], first.ID)
	}

	query.Set("status", "POST_STATUS_DRAFT")
	status, body = env.request(http.MethodGet, "/api/v1/posts?"+query.Encode(), nil)
	if status != http.StatusOK || body["totalCount"] != float64(0) {
		t.Fatalf("draft filtered list status = %d, body = %v", status, body)
	}

	status, body = env.request(http.MethodGet, "/api/v1/posts?page=0", nil)
	if status != http.StatusBadRequest {
		t.Fatalf("list posts page 0 status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodGet, "/api/v1/posts?page_size=101", nil)
	if status != http.StatusBadRequest {
		t.Fatalf("list posts oversized page status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodGet, "/api/v1/posts?page=4294967295&page_size=100", nil)
	if status != http.StatusOK || body["totalCount"] != float64(2) {
		t.Fatalf("list posts huge page status = %d, body = %v", status, body)
	}
	if posts := listField(t, body, "posts"); len(posts) != 0 {
		t.Fatalf("list posts huge page = %d items, want 0", len(posts))
	}
}

func TestPostRelationCleanup(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	category := env.createCategory("Tech")
	tag := env.createTag("Go")
	post, err := env.postUC.Create(t.Context(), biz.PostInput{
		Title:      "Linked",
		Content:    "body",
		CategoryID: category.ID,
		TagIDs:     []uint32{tag.ID},
	})
	if err != nil {
		t.Fatalf("Create(post) error = %v", err)
	}

	status, body := env.request(http.MethodDelete, fmt.Sprintf("/api/v1/categories/%d", category.ID), nil)
	if status != http.StatusOK || body["success"] != true {
		t.Fatalf("delete linked category status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodGet, fmt.Sprintf("/api/v1/posts/%d", post.ID), nil)
	if status != http.StatusOK {
		t.Fatalf("get post after category delete status = %d, body = %v", status, body)
	}
	got := objectField(t, body, "post")
	if categoryValue, ok := got["category"]; ok && categoryValue != nil {
		t.Fatalf("post category after category delete = %v, want null", categoryValue)
	}

	status, body = env.request(http.MethodDelete, fmt.Sprintf("/api/v1/tags/%d", tag.ID), nil)
	if status != http.StatusOK || body["success"] != true {
		t.Fatalf("delete linked tag status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodGet, fmt.Sprintf("/api/v1/posts/%d", post.ID), nil)
	if status != http.StatusOK {
		t.Fatalf("get post after tag delete status = %d, body = %v", status, body)
	}
	if tags := listField(t, objectField(t, body, "post"), "tags"); len(tags) != 0 {
		t.Fatalf("post tags after tag delete = %v, want empty", tags)
	}
}

func tagNames(t *testing.T, post map[string]any) []string {
	t.Helper()
	tags := listField(t, post, "tags")
	names := make([]string, len(tags))
	for i, raw := range tags {
		tag, ok := raw.(map[string]any)
		if !ok {
			t.Fatalf("post tag %d is not an object: %v", i, raw)
		}
		name, _ := tag["name"].(string)
		names[i] = name
	}
	return names
}

func TestPostInputSafetyLimits(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)

	// NUL bytes are rejected consistently before reaching the database.
	status, body := env.request(http.MethodPost, "/api/v1/posts", map[string]any{
		"title":   "bad\x00title",
		"content": "body",
	})
	if status != http.StatusBadRequest || body["reason"] != "INVALID_ARGUMENT" {
		t.Fatalf("NUL title status = %d, body = %v, want 400 INVALID_ARGUMENT", status, body)
	}

	// More than 100 tag IDs is rejected by protobuf validation and by the use case.
	status, body = env.request(http.MethodPost, "/api/v1/posts", map[string]any{
		"title":   "Too many tags",
		"content": "body",
		"tag_ids": makeIDs(101),
	})
	if status != http.StatusBadRequest || body["reason"] != "INVALID_ARGUMENT" {
		t.Fatalf("101 tag_ids status = %d, body = %v, want 400 INVALID_ARGUMENT", status, body)
	}

	status, body = env.request(http.MethodPost, "/api/v1/posts", map[string]any{
		"title":   "Huge tag list",
		"content": "body",
		"tag_ids": makeIDs(70000),
	})
	if status != http.StatusBadRequest || body["reason"] != "INVALID_ARGUMENT" {
		t.Fatalf("70000 tag_ids status = %d, body = %v, want 400 INVALID_ARGUMENT", status, body)
	}

	if _, _, err := env.postUC.List(t.Context(), &biz.ListOptions{Status: "bogus"}); !errors.Is(err, biz.ErrInvalidArgument) {
		t.Fatalf("List(invalid status) error = %v, want ErrInvalidArgument", err)
	}
}

func makeIDs(count int) []uint32 {
	ids := make([]uint32, count)
	for i := range ids {
		ids[i] = uint32(i + 1)
	}
	return ids
}

func TestPostSlugUsesTitleAndKeepsExistingOnUpdate(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	created, err := env.postUC.Create(t.Context(), biz.PostInput{
		Title:   "A Deep Post",
		Content: "body",
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	updated, err := env.postUC.Update(t.Context(), created.ID, biz.PostInput{
		Title:   "Renamed Post",
		Content: "body",
		Status:  biz.PostStatusPublished,
	})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if updated.Slug != "a-deep-post" || updated.Title != "Renamed Post" {
		t.Fatalf("updated post = %+v, want stable slug and new title", updated)
	}
	if strings.TrimSpace(updated.Slug) == "" {
		t.Fatal("slug must not be empty")
	}
}
