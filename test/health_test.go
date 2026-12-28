package test

import (
	"context"
	"io"
	"net/http"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"
)

func TestGRPCHealthReadiness(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	conn := env.startGRPC()
	client := grpc_health_v1.NewHealthClient(conn)

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	resp, err := client.Check(ctx, &grpc_health_v1.HealthCheckRequest{}, grpc.WaitForReady(true))
	if err != nil {
		t.Fatalf("Check() error = %v", err)
	}
	if resp.GetStatus() != grpc_health_v1.HealthCheckResponse_SERVING {
		t.Fatalf("Check() status = %v, want SERVING", resp.GetStatus())
	}
	if _, err := client.Check(
		ctx,
		&grpc_health_v1.HealthCheckRequest{Service: "unknown.Service"},
	); status.Code(err) != codes.NotFound {
		t.Fatalf("Check(unknown) code = %v, want NotFound", status.Code(err))
	}

	stream, err := client.Watch(ctx, &grpc_health_v1.HealthCheckRequest{}, grpc.WaitForReady(true))
	if err != nil {
		t.Fatalf("Watch() error = %v", err)
	}
	first, err := stream.Recv()
	if err != nil {
		t.Fatalf("Watch().Recv() first error = %v", err)
	}
	if first.GetStatus() != grpc_health_v1.HealthCheckResponse_SERVING {
		t.Fatalf("Watch() first status = %v, want SERVING", first.GetStatus())
	}

	sqlDB, err := env.db.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatal(err)
	}

	resp, err = client.Check(ctx, &grpc_health_v1.HealthCheckRequest{})
	if err != nil {
		t.Fatalf("Check(after close) error = %v", err)
	}
	if resp.GetStatus() != grpc_health_v1.HealthCheckResponse_NOT_SERVING {
		t.Fatalf("Check(after close) status = %v, want NOT_SERVING", resp.GetStatus())
	}
	next, err := stream.Recv()
	if err != nil {
		t.Fatalf("Watch().Recv() after close error = %v", err)
	}
	if next.GetStatus() != grpc_health_v1.HealthCheckResponse_NOT_SERVING {
		t.Fatalf("Watch() status after close = %v, want NOT_SERVING", next.GetStatus())
	}
}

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
