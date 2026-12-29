package main

import (
	"fmt"
	"log/slog"
	"strings"
	"testing"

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
