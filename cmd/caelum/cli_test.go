package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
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

func runRootCommand(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := newRootCmd()
	var output bytes.Buffer
	cmd.SetOut(&output)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs(args)
	err := cmd.Execute()
	return output.String(), err
}

func TestConfigValidateCommand(t *testing.T) {
	path := writeTestConfig(t, `
db:
  driver: postgres
  dsn: postgres://alice:topsecret@localhost:5432/caelum?sslmode=disable
log:
  level: warn
`)
	output, err := runRootCommand(
		t,
		"config", "validate",
		"--config", path,
		"--http-addr", ":9090",
		"--json",
	)
	if err != nil {
		t.Fatalf("config validate error = %v", err)
	}
	if strings.Contains(output, "topsecret") || strings.Contains(output, "postgres://") {
		t.Fatalf("config validate leaked DSN: %s", output)
	}
	var summary map[string]any
	if err := json.Unmarshal([]byte(output), &summary); err != nil {
		t.Fatalf("config validate JSON error = %v, output = %q", err, output)
	}
	if summary["valid"] != true || summary["db_driver"] != "postgres" || summary["http_addr"] != ":9090" {
		t.Fatalf("unexpected config summary: %v", summary)
	}
}

func TestMigrateStatusAndDryRun(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "status.db")
	path := writeTestConfig(t, "db:\n  driver: sqlite\n  dsn: "+dbPath+"\n  auto_migrate: false\n")

	output, err := runRootCommand(t, "migrate", "status", "--config", path, "--json")
	if err != nil {
		t.Fatalf("migrate status error = %v, output = %q", err, output)
	}
	var status struct {
		Applied int `json:"applied"`
		Pending int `json:"pending"`
	}
	if err := json.Unmarshal([]byte(output), &status); err != nil {
		t.Fatalf("migrate status JSON error = %v, output = %q", err, output)
	}
	if status.Applied != 0 || status.Pending != 1 {
		t.Fatalf("initial migration status = %+v, want applied=0 pending=1", status)
	}

	if _, err := runRootCommand(t, "migrate", "status", "--config", path, "--check"); err == nil {
		t.Fatal("migrate status --check should fail while migrations are pending")
	}

	output, err = runRootCommand(t, "migrate", "--dry-run", "--config", path)
	if err != nil {
		t.Fatalf("migrate --dry-run error = %v, output = %q", err, output)
	}
	if !strings.Contains(output, "dry_run:") || !strings.Contains(output, "pending") {
		t.Fatalf("dry-run output missing summary: %s", output)
	}
	output, err = runRootCommand(t, "migrate", "status", "--config", path, "--json")
	if err != nil {
		t.Fatalf("migrate status after dry-run error = %v, output = %q", err, output)
	}
	if err := json.Unmarshal([]byte(output), &status); err != nil {
		t.Fatalf("decode status after dry-run: %v", err)
	}
	if status.Pending != 1 {
		t.Fatalf("dry-run modified migrations: %+v", status)
	}
	if _, err := os.Stat(dbPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("migrate status/dry-run created SQLite file: %v", err)
	}

	if output, err := runRootCommand(t, "migrate", "--config", path); err != nil {
		t.Fatalf("migrate apply error = %v, output = %q", err, output)
	}
	output, err = runRootCommand(t, "migrate", "status", "--config", path, "--json", "--check")
	if err != nil {
		t.Fatalf("migrate status --check after apply error = %v, output = %q", err, output)
	}
	if err := json.Unmarshal([]byte(output), &status); err != nil {
		t.Fatalf("decode applied status: %v", err)
	}
	if status.Applied != 1 || status.Pending != 0 {
		t.Fatalf("applied migration status = %+v, want applied=1 pending=0", status)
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

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, errors.New("write failed")
}

func TestConfigValidateReportsOutputErrors(t *testing.T) {
	path := writeTestConfig(t, "log:\n  level: info\n")
	cmd := newRootCmd()
	cmd.SetOut(failingWriter{})
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"config", "validate", "--config", path})
	if err := cmd.Execute(); err == nil {
		t.Fatal("config validate expected output write error")
	}
}
