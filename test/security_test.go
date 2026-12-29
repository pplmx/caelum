package test

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestRequestIDAndSecurityHeaders(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, env.httpServer.URL+"/api/v1/posts", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Request-ID", "req-123_abc.def")
	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("GET /api/v1/posts: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if got := resp.Header.Get("X-Request-ID"); got != "req-123_abc.def" {
		t.Fatalf("X-Request-ID = %q, want req-123_abc.def", got)
	}
	headers := map[string]string{
		"X-Content-Type-Options":  "nosniff",
		"X-Frame-Options":         "DENY",
		"Referrer-Policy":         "no-referrer",
		"Content-Security-Policy": "default-src 'none'; frame-ancestors 'none'",
		"Cache-Control":           "no-store",
	}
	for key, want := range headers {
		if got := resp.Header.Get(key); got != want {
			t.Fatalf("%s = %q, want %q", key, got, want)
		}
	}

	invalidReq, err := http.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		env.httpServer.URL+"/api/v1/posts",
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	invalidReq.Header.Set("X-Request-ID", "invalid request id")
	invalidResp, err := env.client.Do(invalidReq)
	if err != nil {
		t.Fatalf("GET /api/v1/posts: %v", err)
	}
	defer invalidResp.Body.Close()
	if invalidResp.StatusCode != http.StatusOK {
		t.Fatalf("invalid request ID response status = %d, want 200", invalidResp.StatusCode)
	}
	generated := invalidResp.Header.Get("X-Request-ID")
	if len(generated) != 32 || strings.Trim(generated, "0123456789abcdef") != "" {
		t.Fatalf("generated X-Request-ID = %q, want 32 lowercase hex characters", generated)
	}
}

func TestBodyLimit(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)

	status, body := env.request(http.MethodPost, "/api/v1/posts", map[string]any{
		"title":   "Too large",
		"content": strings.Repeat("a", 1<<20+1024),
	})
	if status != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized body status = %d, want 413, body = %v", status, body)
	}
	if body["reason"] != "PAYLOAD_TOO_LARGE" {
		t.Fatalf("oversized body reason = %v, want PAYLOAD_TOO_LARGE", body["reason"])
	}
}

func TestChunkedBodyLimit(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)

	payload := `{"title":"Too large","content":"` + strings.Repeat("a", 1<<20+1024) + `"}`
	req, err := http.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		env.httpServer.URL+"/api/v1/posts",
		strings.NewReader(payload),
	)
	if err != nil {
		t.Fatal(err)
	}
	req.ContentLength = -1
	req.Header.Set("Content-Type", "application/json")

	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("POST /api/v1/posts: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("chunked oversized body status = %d, want 413, body = %q", resp.StatusCode, body)
	}
}

func TestRequestIDCoverage(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)

	cases := []struct {
		name        string
		method      string
		path        string
		body        string
		contentType string
	}{
		{name: "bind path", method: http.MethodGet, path: "/api/v1/posts/not-an-id"},
		{name: "bind body", method: http.MethodPost, path: "/api/v1/posts", body: "{", contentType: "application/json"},
		{name: "not found", method: http.MethodGet, path: "/api/v1/missing"},
		{name: "method not allowed", method: http.MethodDelete, path: "/api/v1/posts"},
		{name: "healthz", method: http.MethodGet, path: "/healthz"},
		{name: "readyz", method: http.MethodGet, path: "/readyz"},
		{name: "metrics", method: http.MethodGet, path: "/metrics"},
		{
			name:        "body too large",
			method:      http.MethodPost,
			path:        "/api/v1/posts",
			body:        `{"title":"x","content":"` + strings.Repeat("a", 1<<20+1) + `"}`,
			contentType: "application/json",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var body io.Reader
			if tc.body != "" {
				body = strings.NewReader(tc.body)
			}
			req, err := http.NewRequestWithContext(t.Context(), tc.method, env.httpServer.URL+tc.path, body)
			if err != nil {
				t.Fatal(err)
			}
			if tc.contentType != "" {
				req.Header.Set("Content-Type", tc.contentType)
			}
			resp, err := env.client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			if got := resp.Header.Get("X-Request-ID"); got == "" {
				t.Fatalf("X-Request-ID missing for status %d", resp.StatusCode)
			}
		})
	}
}

func TestStrictSlashDisabledForMutations(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	client := &http.Client{
		Timeout: 5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	req, err := http.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		env.httpServer.URL+"/api/v1/posts/",
		strings.NewReader(`{"title":"Trailing","content":"body"}`),
	)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("POST trailing slash status = %d, want 404", resp.StatusCode)
	}
	if resp.Header.Get("Location") != "" {
		t.Fatalf("POST trailing slash Location = %q, want empty", resp.Header.Get("Location"))
	}
	status, body := env.request(http.MethodGet, "/api/v1/posts", nil)
	if status != http.StatusOK || body["totalCount"] != float64(0) {
		t.Fatalf("trailing-slash POST created a post: status=%d body=%v", status, body)
	}
}

func TestUnsupportedAcceptFallsBackToJSON(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)

	for _, tc := range []struct {
		name       string
		path       string
		wantStatus int
	}{
		{name: "success", path: "/api/v1/posts", wantStatus: http.StatusOK},
		{name: "error", path: "/api/v1/missing", wantStatus: http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, env.httpServer.URL+tc.path, nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Accept", "application/xml")
			resp, err := env.client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			raw, err := io.ReadAll(resp.Body)
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != tc.wantStatus {
				t.Fatalf("status = %d, want %d, body = %q", resp.StatusCode, tc.wantStatus, raw)
			}
			if got := resp.Header.Get("Content-Type"); got != "application/json" {
				t.Fatalf("Content-Type = %q, want application/json", got)
			}
			var decoded map[string]any
			if err := json.Unmarshal(raw, &decoded); err != nil {
				t.Fatalf("response is not JSON: %v, body = %q", err, raw)
			}
			if tc.wantStatus == http.StatusNotFound {
				if decoded["reason"] != "NOT_FOUND" {
					t.Fatalf("error response reason = %v, want NOT_FOUND", decoded["reason"])
				}
			} else if decoded["totalCount"] != float64(0) {
				t.Fatalf("list response totalCount = %v, want 0", decoded["totalCount"])
			}
		})
	}
}

func TestRoutingErrors(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)

	status, body := env.request(http.MethodGet, "/api/v1/does-not-exist", nil)
	if status != http.StatusNotFound || body["reason"] != "NOT_FOUND" {
		t.Fatalf("unknown route status = %d, body = %v", status, body)
	}

	status, body = env.request(http.MethodDelete, "/api/v1/posts", nil)
	if status != http.StatusMethodNotAllowed || body["reason"] != "METHOD_NOT_ALLOWED" {
		t.Fatalf("method not allowed status = %d, body = %v", status, body)
	}
}

func TestReadiness(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, env.httpServer.URL+"/readyz", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("GET /readyz: %v", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || string(raw) != "ready" {
		t.Fatalf("GET /readyz status = %d body = %q, want 200 ready", resp.StatusCode, raw)
	}
}

func TestReadinessNotReady(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)

	sqlDB, err := env.db.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatal(err)
	}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, env.httpServer.URL+"/readyz", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("GET /readyz: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("GET /readyz status = %d, want 503", resp.StatusCode)
	}
}
