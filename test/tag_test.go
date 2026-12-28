package test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestTagLifecycle(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)

	status, body := env.request(http.MethodPost, "/api/v1/tags", map[string]any{"name": "Go"})
	if status != http.StatusOK {
		t.Fatalf("create tag status = %d, body = %v", status, body)
	}
	created := objectField(t, body, "tag")
	id := fieldID(t, created)
	if created["slug"] != "go" || created["name"] != "Go" {
		t.Fatalf("unexpected tag: %v", created)
	}

	status, body = env.request(http.MethodPost, "/api/v1/tags", map[string]any{"name": "Go"})
	if status != http.StatusConflict {
		t.Fatalf("duplicate tag status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodGet, fmt.Sprintf("/api/v1/tags/%d", id), nil)
	if status != http.StatusOK || objectField(t, body, "tag")["name"] != "Go" {
		t.Fatalf("get tag status = %d, body = %v", status, body)
	}

	status, body = env.request(http.MethodGet, "/api/v1/tags", nil)
	if status != http.StatusOK || body["totalCount"] != float64(1) {
		t.Fatalf("list tags status = %d, body = %v", status, body)
	}
	if tags := listField(t, body, "tags"); len(tags) != 1 {
		t.Fatalf("list tags = %d items, want 1", len(tags))
	}
	status, body = env.request(http.MethodGet, "/api/v1/tags?page=1&page_size=0", nil)
	if status != http.StatusBadRequest {
		t.Fatalf("list tags page_size 0 status = %d, body = %v", status, body)
	}

	status, body = env.request(http.MethodPut, fmt.Sprintf("/api/v1/tags/%d", id), map[string]any{
		"name": strings.Repeat("n", 256),
	})
	if status != http.StatusBadRequest {
		t.Fatalf("update oversized tag status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodPut, fmt.Sprintf("/api/v1/tags/%d", id), map[string]any{"name": "Golang"})
	if status != http.StatusOK {
		t.Fatalf("update tag status = %d, body = %v", status, body)
	}
	updated := objectField(t, body, "tag")
	if updated["name"] != "Golang" || updated["slug"] != "golang" {
		t.Fatalf("unexpected updated tag: %v", updated)
	}
	status, body = env.request(http.MethodPut, "/api/v1/tags/99999", map[string]any{"name": "Ghost"})
	if status != http.StatusNotFound {
		t.Fatalf("update missing tag status = %d, body = %v", status, body)
	}

	status, body = env.request(http.MethodDelete, fmt.Sprintf("/api/v1/tags/%d", id), nil)
	if status != http.StatusOK || body["success"] != true {
		t.Fatalf("delete tag status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodGet, fmt.Sprintf("/api/v1/tags/%d", id), nil)
	if status != http.StatusNotFound {
		t.Fatalf("get deleted tag status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodPost, "/api/v1/tags", map[string]any{"name": "Go"})
	if status != http.StatusOK {
		t.Fatalf("recreate tag status = %d, body = %v", status, body)
	}
}

func TestTagSlugCollisions(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)

	status, body := env.request(http.MethodPost, "/api/v1/tags", map[string]any{"name": "C++"})
	if status != http.StatusOK {
		t.Fatalf("create tag C++ status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodPost, "/api/v1/tags", map[string]any{"name": "C#"})
	if status != http.StatusOK || objectField(t, body, "tag")["slug"] != "c-2" {
		t.Fatalf("create tag C# status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodPost, "/api/v1/tags", map[string]any{"name": "C++"})
	if status != http.StatusConflict {
		t.Fatalf("create duplicate tag status = %d, body = %v", status, body)
	}
}
