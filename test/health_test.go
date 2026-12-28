package test

import (
	"io"
	"net/http"
	"testing"
)

func TestHealthz(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, env.httpServer.URL+"/healthz", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("GET /healthz: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /healthz status = %d, want 200", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if string(body) != "ok" {
		t.Fatalf("GET /healthz body = %q, want ok", body)
	}
}
