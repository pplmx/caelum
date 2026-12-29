package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/go-kratos/kratos/v3"
	"github.com/pplmx/caelum/internal/config"
)

func TestInitAppWiresDependencies(t *testing.T) {
	t.Parallel()
	cfg := config.Default()
	cfg.DB.Driver = "sqlite"
	cfg.DB.DSN = fmt.Sprintf(
		"file:%s?mode=memory&cache=shared",
		strings.NewReplacer("/", "_", " ", "_").Replace(t.Name()),
	)
	cfg.DB.AutoMigrate = true
	cfg.HTTP.Addr = ":0"
	cfg.GRPC.Addr = ":0"
	cfg.Metrics.Enabled = false

	application, cleanup, err := initApp(t.Context(), slog.New(slog.DiscardHandler), &cfg)
	if err != nil {
		t.Fatalf("initApp() error = %v", err)
	}
	if application == nil {
		t.Fatal("initApp() returned nil application")
	}
	if cleanup == nil {
		t.Fatal("initApp() returned nil cleanup")
	}
	cleanup()
}

func TestInitAppHonorsCanceledContext(t *testing.T) {
	t.Parallel()
	cfg := config.Default()
	cfg.DB.Driver = "sqlite"
	cfg.DB.DSN = ":memory:"
	cfg.DB.AutoMigrate = false
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	application, cleanup, err := initApp(ctx, slog.New(slog.DiscardHandler), &cfg)
	if cleanup != nil {
		cleanup()
	}
	if application != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("initApp(canceled) = (%v, %v), want (nil, context.Canceled)", application, err)
	}
}

func TestRunApplicationStopsOnContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	application := kratos.New(kratos.Signal())
	done := make(chan error, 1)
	go func() {
		done <- runApplication(ctx, application)
	}()
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("runApplication() error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("runApplication() did not stop after context cancellation")
	}
}
