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
	"google.golang.org/grpc/credentials/insecure"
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
		"caelum_server_requests_total",
		`code="200"`,
		`reason="OK"`,
		`kind="http"`,
	} {
		if !strings.Contains(metricsBody, want) {
			t.Fatalf("GET /metrics body does not contain %q", want)
		}
	}
}

func TestMetricsGRPC(t *testing.T) {
	t.Parallel()
	env := newTestEnvWithConfig(t, func(cfg *config.Config) {
		cfg.Metrics.Enabled = true
	})

	endpoint, err := env.grpcServer.Endpoint()
	if err != nil {
		t.Fatalf("gRPC Endpoint() error = %v", err)
	}
	go func() {
		_ = env.grpcServer.Start(t.Context())
	}()
	t.Cleanup(func() {
		_ = env.grpcServer.Stop(context.Background())
	})

	conn, err := grpc.NewClient(endpoint.Host, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("grpc.NewClient() error = %v", err)
	}
	t.Cleanup(func() {
		_ = conn.Close()
	})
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
	for _, want := range []string{`kind="grpc"`, `reason="NOT_FOUND"`} {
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
		`code="400"`,
		`reason="CODEC"`,
		`operation="/api/v1/posts"`,
		`code="404"`,
		`reason="NOT_FOUND"`,
		`operation="http:get"`,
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
