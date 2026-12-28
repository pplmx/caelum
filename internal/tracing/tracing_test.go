package tracing

import (
	"context"
	"testing"

	"github.com/pplmx/caelum/internal/config"
	"go.opentelemetry.io/otel"
)

func TestNewDisabled(t *testing.T) {
	provider, shutdown, err := New(t.Context(), config.TracingConfig{}, "v0.0.1")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if provider != nil || shutdown != nil {
		t.Fatal("New() disabled returned a provider or shutdown func, want nil")
	}
}

func TestNewEnabled(t *testing.T) {
	previousProvider := otel.GetTracerProvider()
	previousPropagator := otel.GetTextMapPropagator()
	t.Cleanup(func() {
		otel.SetTracerProvider(previousProvider)
		otel.SetTextMapPropagator(previousPropagator)
	})

	provider, shutdown, err := New(t.Context(), config.TracingConfig{
		Enabled:     true,
		ServiceName: "caelum-test",
		Endpoint:    "127.0.0.1:1",
		Insecure:    true,
		SampleRatio: 1,
	}, "v0.0.1")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if provider == nil || shutdown == nil {
		t.Fatal("New() enabled returned nil provider or shutdown")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_ = shutdown(ctx)
}
