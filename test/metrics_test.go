package test

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	caelumv1 "github.com/pplmx/caelum/api/caelum/v1"
	"github.com/pplmx/caelum/internal/config"
	"google.golang.org/grpc"
)

func TestMetricsEndpoint(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)

	status, body := env.request(http.MethodGet, "/api/v1/posts", nil)
	if status != http.StatusOK {
		t.Fatalf("GET /api/v1/posts status = %d, body = %v", status, body)
	}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, env.httpServer.URL+"/metrics", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("GET /metrics: %v", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /metrics status = %d, body = %q", resp.StatusCode, raw)
	}
	if contentType := resp.Header.Get("Content-Type"); !strings.Contains(contentType, "text/plain") {
		t.Fatalf("GET /metrics Content-Type = %q, want text/plain", contentType)
	}
	metricsBody := string(raw)
	for _, want := range []string{
		"go_goroutines",
		`caelum_server_requests_total{code="200",kind="http",operation="/api/v1/posts",reason="OK"} 1`,
		`caelum_server_request_duration_seconds_count{kind="http",operation="/api/v1/posts"} 1`,
		`caelum_server_requests_in_flight{kind="http"} 1`,
	} {
		if !strings.Contains(metricsBody, want) {
			t.Fatalf("GET /metrics body does not contain %q", want)
		}
	}
}

func TestMetricsGRPC(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	conn := env.startGRPC()

	rpcCtx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if _, err := caelumv1.NewPostServiceClient(conn).GetPost(
		rpcCtx,
		&caelumv1.GetPostRequest{Id: 99999},
		grpc.WaitForReady(true),
	); err == nil {
		t.Fatal("GetPost() expected NotFound error")
	}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, env.httpServer.URL+"/metrics", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("GET /metrics: %v", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	metricsBody := string(raw)
	for _, want := range []string{
		`kind="grpc"`,
		`reason="NOT_FOUND"`,
		`caelum_server_requests_total{code="404",kind="grpc",operation="/caelum.v1.PostService/GetPost",reason="NOT_FOUND"} 1`,
		`caelum_server_request_duration_seconds_count{kind="grpc",operation="/caelum.v1.PostService/GetPost"} 1`,
	} {
		if !strings.Contains(metricsBody, want) {
			t.Fatalf("GET /metrics body does not contain %q", want)
		}
	}
}

func TestMetricsBindAndRoutingErrors(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)

	status, body := env.request(http.MethodGet, "/api/v1/missing", nil)
	if status != http.StatusNotFound || body["reason"] != "NOT_FOUND" {
		t.Fatalf("GET /api/v1/missing status = %d, body = %v", status, body)
	}
	status, body = env.request(http.MethodGet, "/api/v1/posts/999999", nil)
	if status != http.StatusNotFound || body["reason"] != "NOT_FOUND" {
		t.Fatalf("GET /api/v1/posts/999999 status = %d, body = %v", status, body)
	}

	req, err := http.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		env.httpServer.URL+"/api/v1/posts",
		strings.NewReader("{"),
	)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("POST malformed JSON: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("malformed JSON status = %d, want 400", resp.StatusCode)
	}

	req, err = http.NewRequestWithContext(t.Context(), http.MethodGet, env.httpServer.URL+"/metrics", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err = env.client.Do(req)
	if err != nil {
		t.Fatalf("GET /metrics: %v", err)
	}
	raw, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	metricsBody := string(raw)
	for _, want := range []string{
		`caelum_server_requests_total{code="400",kind="http",operation="/api/v1/posts",reason="CODEC"} 1`,
		`caelum_server_request_duration_seconds_count{kind="http",operation="/api/v1/posts"} 1`,
		`caelum_server_requests_total{code="404",kind="http",operation="http:get",reason="NOT_FOUND"} 1`,
		`caelum_server_request_duration_seconds_count{kind="http",operation="http:get"} 1`,
		`caelum_server_requests_total{code="404",kind="http",operation="/api/v1/posts/{id}",reason="NOT_FOUND"} 1`,
		`caelum_server_request_duration_seconds_count{kind="http",operation="/api/v1/posts/{id}"} 1`,
	} {
		if !strings.Contains(metricsBody, want) {
			t.Fatalf("GET /metrics body does not contain %q", want)
		}
	}
}

func TestMetricsDisabled(t *testing.T) {
	t.Parallel()
	env := newTestEnvWithConfig(t, func(cfg *config.Config) {
		cfg.Metrics.Enabled = false
	})

	status, body := env.request(http.MethodGet, "/metrics", nil)
	if status != http.StatusNotFound || body["reason"] != "NOT_FOUND" {
		t.Fatalf("GET /metrics status = %d, body = %v, want 404 NOT_FOUND", status, body)
	}
}
