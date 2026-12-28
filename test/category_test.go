package test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestCategoryLifecycle(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)

	status, body := env.request(http.MethodPost, "/api/v1/categories", map[string]any{"name": "Tech"})
	if status != http.StatusOK {
		t.Fatalf("create category status = %d, body = %v", status, body)
	}
	created := objectField(t, body, "category")
	id := fieldID(t, created)
	if created["slug"] != "tech" || created["name"] != "Tech" {
		t.Fatalf("unexpected category: %v", created)
	}
	if created["createdAt"] == nil || created["updatedAt"] == nil {
		t.Fatalf("category response missing timestamps: %v", created)
	}

	status, body = env.request(http.MethodPost, "/api/v1/categories", map[string]any{"name": "Tech"})
	if status != http.StatusConflict {
		t.Fatalf("duplicate category status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodPost, "/api/v1/categories", map[string]any{"name": "   "})
	if status != http.StatusBadRequest {
		t.Fatalf("blank category status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodPost, "/api/v1/categories", map[string]any{
		"name": strings.Repeat("n", 256),
	})
	if status != http.StatusBadRequest {
		t.Fatalf("oversized category status = %d, body = %v", status, body)
	}

	status, body = env.request(http.MethodGet, fmt.Sprintf("/api/v1/categories/%d", id), nil)
	if status != http.StatusOK || objectField(t, body, "category")["name"] != "Tech" {
		t.Fatalf("get category status = %d, body = %v", status, body)
	}

	status, body = env.request(http.MethodGet, "/api/v1/categories", nil)
	if status != http.StatusOK || body["totalCount"] != float64(1) {
		t.Fatalf("list categories status = %d, body = %v", status, body)
	}
	if categories := listField(t, body, "categories"); len(categories) != 1 {
		t.Fatalf("list categories = %d items, want 1", len(categories))
	}
	status, body = env.request(http.MethodGet, "/api/v1/categories?page=0", nil)
	if status != http.StatusBadRequest {
		t.Fatalf("list category page 0 status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodGet, "/api/v1/categories?page=4294967295&page_size=100", nil)
	if status != http.StatusOK || body["totalCount"] != float64(1) {
		t.Fatalf("list category huge page status = %d, body = %v", status, body)
	}
	if categories := listField(t, body, "categories"); len(categories) != 0 {
		t.Fatalf("list category huge page = %d items, want 0", len(categories))
	}

	status, body = env.request(http.MethodPut, fmt.Sprintf("/api/v1/categories/%d", id), map[string]any{
		"name": strings.Repeat("n", 256),
	})
	if status != http.StatusBadRequest {
		t.Fatalf("update oversized category status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodPut, fmt.Sprintf("/api/v1/categories/%d", id), map[string]any{"name": "Technology"})
	if status != http.StatusOK {
		t.Fatalf("update category status = %d, body = %v", status, body)
	}
	updated := objectField(t, body, "category")
	if updated["name"] != "Technology" || updated["slug"] != "technology" {
		t.Fatalf("unexpected updated category: %v", updated)
	}
	status, body = env.request(http.MethodPut, "/api/v1/categories/99999", map[string]any{"name": "Ghost"})
	if status != http.StatusNotFound {
		t.Fatalf("update missing category status = %d, body = %v", status, body)
	}

	status, body = env.request(http.MethodDelete, fmt.Sprintf("/api/v1/categories/%d", id), nil)
	if status != http.StatusOK || body["success"] != true {
		t.Fatalf("delete category status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodGet, fmt.Sprintf("/api/v1/categories/%d", id), nil)
	if status != http.StatusNotFound {
		t.Fatalf("get deleted category status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodDelete, fmt.Sprintf("/api/v1/categories/%d", id), nil)
	if status != http.StatusNotFound {
		t.Fatalf("delete missing category status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodPost, "/api/v1/categories", map[string]any{"name": "Tech"})
	if status != http.StatusOK {
		t.Fatalf("recreate category status = %d, body = %v", status, body)
	}
}

func TestCategorySlugCollisions(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)

	status, body := env.request(http.MethodPost, "/api/v1/categories", map[string]any{"name": "Go!"})
	if status != http.StatusOK {
		t.Fatalf("create category Go! status = %d, body = %v", status, body)
	}
	firstID := fieldID(t, objectField(t, body, "category"))

	status, body = env.request(http.MethodPost, "/api/v1/categories", map[string]any{"name": "Go?"})
	if status != http.StatusOK {
		t.Fatalf("create category Go? status = %d, body = %v", status, body)
	}
	second := objectField(t, body, "category")
	secondID := fieldID(t, second)
	if secondID == firstID || second["slug"] != "go-2" {
		t.Fatalf("unexpected colliding category: %v (first id %d)", second, firstID)
	}

	// Renaming to a free name whose slug collides keeps the suffixed slug.
	status, body = env.request(http.MethodPut, fmt.Sprintf("/api/v1/categories/%d", secondID), map[string]any{"name": "Go"})
	if status != http.StatusOK {
		t.Fatalf("update category slug collision status = %d, body = %v", status, body)
	}
	if objectField(t, body, "category")["slug"] != "go-2" {
		t.Fatalf("unexpected colliding category update: %v", body)
	}
	status, body = env.request(http.MethodPut, fmt.Sprintf("/api/v1/categories/%d", secondID), map[string]any{"name": "Go!"})
	if status != http.StatusConflict {
		t.Fatalf("update category duplicate name status = %d, body = %v", status, body)
	}
}
