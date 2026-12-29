package main

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTestConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}

func TestLoadConfigFlagPrecedence(t *testing.T) {
	path := writeTestConfig(t, `
log:
  level: warn
  format: json
http:
  addr: ":7777"
grpc:
  addr: ":7778"
metrics:
  enabled: true
`)
	t.Setenv("CAELUM_LOG_LEVEL", "error")
	t.Setenv("CAELUM_GRPC_ADDR", ":9999")

	cmd := newRootCmd()
	if err := cmd.ParseFlags([]string{
		"--log-level", "debug",
		"--http-addr", ":9090",
		"--metrics-enabled=false",
	}); err != nil {
		t.Fatalf("ParseFlags() error = %v", err)
	}
	cfg, err := loadConfig(cmd, path)
	if err != nil {
		t.Fatalf("loadConfig() error = %v", err)
	}
	if cfg.Log.Level != "debug" {
		t.Fatalf("log.level = %q, want debug (flag > env > file)", cfg.Log.Level)
	}
	if cfg.HTTP.Addr != ":9090" {
		t.Fatalf("http.addr = %q, want :9090 (flag > file)", cfg.HTTP.Addr)
	}
	if cfg.GRPC.Addr != ":9999" {
		t.Fatalf("grpc.addr = %q, want :9999 (env > file)", cfg.GRPC.Addr)
	}
	if cfg.Metrics.Enabled {
		t.Fatal("metrics.enabled = true, want false (flag > file)")
	}
	if cfg.Log.Format != "json" {
		t.Fatalf("log.format = %q, want json (file > default)", cfg.Log.Format)
	}
}

func TestMigrateInheritsPersistentFlags(t *testing.T) {
	path := writeTestConfig(t, "log:\n  level: warn\nhttp:\n  addr: \":7777\"\n")
	root := newRootCmd()
	migrateCmd, _, err := root.Find([]string{"migrate"})
	if err != nil {
		t.Fatalf("Find(migrate) error = %v", err)
	}
	if err := migrateCmd.ParseFlags([]string{"--log-level", "debug"}); err != nil {
		t.Fatalf("migrate ParseFlags() error = %v", err)
	}
	cfg, cfgErr := loadConfig(migrateCmd, path)
	if cfgErr != nil {
		t.Fatalf("loadConfig(migrate) error = %v", cfgErr)
	}
	if cfg.Log.Level != "debug" {
		t.Fatalf("migrate log.level = %q, want debug (inherited flag)", cfg.Log.Level)
	}
	if cfg.HTTP.Addr != ":7777" {
		t.Fatalf("migrate http.addr = %q, want :7777 (file)", cfg.HTTP.Addr)
	}
}
