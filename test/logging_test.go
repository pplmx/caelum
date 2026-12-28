package test

import (
	"bytes"
	"log/slog"
	"net/http"
	"strings"
	"testing"
)

func TestRequestAndSQLLogsDoNotLeakContent(t *testing.T) {
	t.Parallel()
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	env := newTestEnvWithLogger(t, logger, nil)

	privateTitle := "Private Title QZX"
	privateContent := "private body content 9f3c"
	for range 2 {
		status, body := env.request(http.MethodPost, "/api/v1/posts", map[string]any{
			"title":   privateTitle,
			"content": privateContent,
		})
		if status != http.StatusOK {
			t.Fatalf("create post status = %d, body = %v", status, body)
		}
	}
	status, body := env.request(http.MethodPost, "/api/v1/categories", map[string]any{
		"name": privateTitle,
	})
	if status != http.StatusOK {
		t.Fatalf("create category status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodPost, "/api/v1/categories", map[string]any{
		"name": privateTitle,
	})
	if status != http.StatusConflict {
		t.Fatalf("duplicate category status = %d, body = %v, want 409", status, body)
	}

	output := logs.String()
	if strings.Contains(output, privateTitle) || strings.Contains(output, privateContent) {
		t.Fatalf("logs leaked request content: %q", output)
	}
	if got := strings.Count(output, "msg=\"server request\""); got != 4 {
		t.Fatalf("server request log count = %d, want 4 (one per request); logs = %q", got, output)
	}
}
