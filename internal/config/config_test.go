package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	saved := make(map[string]string)
	for _, entry := range os.Environ() {
		key, value, ok := strings.Cut(entry, "=")
		if !ok || !strings.HasPrefix(strings.ToUpper(key), "CAELUM_") {
			continue
		}
		saved[key] = value
		_ = os.Unsetenv(key)
	}
	code := m.Run()
	for key, value := range saved {
		_ = os.Setenv(key, value)
	}
	os.Exit(code)
}

func TestLoadDefaults(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("HOME", t.TempDir())

	cfg, err := LoadWithViper(NewViper(), "")
	if err != nil {
		t.Fatalf("LoadWithViper() error = %v", err)
	}
	if cfg.DB.Driver != "sqlite" || cfg.DB.DSN != "caelum.db" || !cfg.DB.AutoMigrate {
		t.Fatalf("unexpected DB config: %+v", cfg.DB)
	}
	if cfg.DB.MaxOpenConns != 25 || cfg.DB.MaxIdleConns != 5 {
		t.Fatalf("unexpected DB pool config: %+v", cfg.DB)
	}
	if cfg.DB.ConnMaxLifetime != 5*time.Minute || cfg.DB.ConnMaxIdleTime != time.Minute {
		t.Fatalf("unexpected DB lifetimes: %+v", cfg.DB)
	}
	if cfg.HTTP.Addr != ":8080" || cfg.GRPC.Addr != ":9000" {
		t.Fatalf("unexpected server addresses: http=%q grpc=%q", cfg.HTTP.Addr, cfg.GRPC.Addr)
	}
	if cfg.HTTP.Timeout != 5*time.Second || cfg.GRPC.Timeout != 5*time.Second {
		t.Fatalf("unexpected timeouts: http=%s grpc=%s", cfg.HTTP.Timeout, cfg.GRPC.Timeout)
	}
	if cfg.HTTP.ReadHeaderTimeout != 5*time.Second || cfg.HTTP.ReadTimeout != 15*time.Second ||
		cfg.HTTP.WriteTimeout != 15*time.Second || cfg.HTTP.IdleTimeout != 60*time.Second {
		t.Fatalf("unexpected HTTP timeouts: %+v", cfg.HTTP)
	}
	if cfg.HTTP.MaxBodyBytes != 1<<20 {
		t.Fatalf("HTTP.MaxBodyBytes = %d, want %d", cfg.HTTP.MaxBodyBytes, 1<<20)
	}
	if cfg.GRPC.Reflection {
		t.Fatal("GRPC.Reflection = true, want false")
	}
	if cfg.Log.Level != "info" || cfg.Log.Format != "text" || cfg.Log.AddSource {
		t.Fatalf("unexpected log config: %+v", cfg.Log)
	}
	if cfg.Tracing.Enabled || cfg.Tracing.ServiceName != "caelum" ||
		cfg.Tracing.Endpoint != "localhost:4317" || !cfg.Tracing.Insecure ||
		cfg.Tracing.SampleRatio != 1.0 {
		t.Fatalf("unexpected tracing config: %+v", cfg.Tracing)
	}
	if !cfg.Metrics.Enabled {
		t.Fatal("Metrics.Enabled = false, want true")
	}
	if !reflect.DeepEqual(*cfg, Default()) {
		t.Fatalf("LoadWithViper() defaults = %+v, want Default() = %+v", *cfg, Default())
	}
}

func TestLoadMetricsEnv(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CAELUM_METRICS_ENABLED", "false")

	cfg, err := LoadWithViper(NewViper(), "")
	if err != nil {
		t.Fatalf("LoadWithViper() error = %v", err)
	}
	if cfg.Metrics.Enabled {
		t.Fatal("Metrics.Enabled = true, want false from environment")
	}
}

func TestLoadRejectsUnknownKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("http:\n  address: \":8080\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadWithViper(NewViper(), path); err == nil {
		t.Fatal("LoadWithViper() expected error for unknown config key")
	}
}

func TestLoadFileAndEnv(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	content := `db:
  driver: postgres
  dsn: postgres://localhost:5432/caelum
  auto_migrate: false
  max_open_conns: 10
  max_idle_conns: 2
  conn_max_lifetime: 2m
  conn_max_idle_time: 30s
http:
  addr: ":18080"
  timeout: 8s
  read_header_timeout: 6s
  read_timeout: 16s
  write_timeout: 17s
  idle_timeout: 61s
  max_body_bytes: 2048
grpc:
  addr: ":19000"
  timeout: 9s
  reflection: true
log:
  level: warn
  format: json
  add_source: true
metrics:
  enabled: false
tracing:
  enabled: true
  service_name: caelum-test
  endpoint: collector:4317
  insecure: false
  sample_ratio: 0.25
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CAELUM_DB_DSN", "postgres://override@localhost:5432/caelum")
	t.Setenv("CAELUM_HTTP_TIMEOUT", "7s")
	t.Setenv("CAELUM_LOG_LEVEL", "DEBUG")

	cfg, err := LoadWithViper(NewViper(), path)
	if err != nil {
		t.Fatalf("LoadWithViper() error = %v", err)
	}
	if cfg.DB.Driver != "postgres" || cfg.DB.AutoMigrate {
		t.Fatalf("unexpected DB config: %+v", cfg.DB)
	}
	if cfg.DB.DSN != "postgres://override@localhost:5432/caelum" {
		t.Fatalf("DB.DSN = %q, want env override", cfg.DB.DSN)
	}
	if cfg.DB.MaxOpenConns != 10 || cfg.DB.MaxIdleConns != 2 ||
		cfg.DB.ConnMaxLifetime != 2*time.Minute || cfg.DB.ConnMaxIdleTime != 30*time.Second {
		t.Fatalf("unexpected DB pool config: %+v", cfg.DB)
	}
	if cfg.HTTP.Addr != ":18080" || cfg.HTTP.Timeout != 7*time.Second ||
		cfg.HTTP.ReadHeaderTimeout != 6*time.Second || cfg.HTTP.ReadTimeout != 16*time.Second ||
		cfg.HTTP.WriteTimeout != 17*time.Second || cfg.HTTP.IdleTimeout != 61*time.Second ||
		cfg.HTTP.MaxBodyBytes != 2048 {
		t.Fatalf("unexpected HTTP config: %+v", cfg.HTTP)
	}
	if cfg.GRPC.Addr != ":19000" || cfg.GRPC.Timeout != 9*time.Second || !cfg.GRPC.Reflection {
		t.Fatalf("unexpected gRPC config: %+v", cfg.GRPC)
	}
	if cfg.Log.Level != "debug" || cfg.Log.Format != "json" || !cfg.Log.AddSource {
		t.Fatalf("unexpected log config: %+v", cfg.Log)
	}
	if cfg.Metrics.Enabled {
		t.Fatal("Metrics.Enabled = true, want false from file")
	}
	if !cfg.Tracing.Enabled || cfg.Tracing.ServiceName != "caelum-test" ||
		cfg.Tracing.Endpoint != "collector:4317" || cfg.Tracing.Insecure ||
		cfg.Tracing.SampleRatio != 0.25 {
		t.Fatalf("unexpected tracing config: %+v", cfg.Tracing)
	}
}

func TestLoadLogAddSourceEnv(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CAELUM_LOG_ADD_SOURCE", "true")

	cfg, err := LoadWithViper(NewViper(), "")
	if err != nil {
		t.Fatalf("LoadWithViper() error = %v", err)
	}
	if !cfg.Log.AddSource {
		t.Fatal("Log.AddSource = false, want true from environment")
	}
}

func TestLoadDefaultSearchPath(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "configs"), 0o750); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "configs", "config.yaml")
	if err := os.WriteFile(path, []byte("http:\n  addr: \":28080\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	t.Setenv("HOME", t.TempDir())

	cfg, err := LoadWithViper(NewViper(), "")
	if err != nil {
		t.Fatalf("LoadWithViper() error = %v", err)
	}
	if cfg.HTTP.Addr != ":28080" {
		t.Fatalf("HTTP.Addr = %q, want :28080", cfg.HTTP.Addr)
	}
}

func TestLoadMissingExplicitFile(t *testing.T) {
	if _, err := LoadWithViper(NewViper(), filepath.Join(t.TempDir(), "missing.yaml")); err == nil {
		t.Fatal("LoadWithViper() expected error for missing explicit config file")
	}
}

func TestLoadInvalidFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("db: [unterminated"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadWithViper(NewViper(), path); err == nil {
		t.Fatal("LoadWithViper() expected error for invalid config file")
	}
}

func TestLoadInvalidLogConfig(t *testing.T) {
	tests := []struct {
		name    string
		content string
	}{
		{name: "level", content: "log:\n  level: verbose\n"},
		{name: "format", content: "log:\n  format: yaml\n"},
		{name: "warning alias", content: "log:\n  level: warning\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(path, []byte(tt.content), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := LoadWithViper(NewViper(), path); err == nil {
				t.Fatalf("LoadWithViper() expected error for invalid log config: %s", tt.content)
			}
		})
	}
}

func TestLoadInvalidProductionConfig(t *testing.T) {
	tests := []struct {
		name    string
		content string
	}{
		{name: "driver", content: "db:\n  driver: mysql\n"},
		{name: "legacy sqlite alias", content: "db:\n  driver: sqlite3\n"},
		{name: "legacy postgres alias", content: "db:\n  driver: postgresql\n"},
		{name: "negative pool", content: "db:\n  max_open_conns: -1\n"},
		{name: "negative idle", content: "db:\n  max_idle_conns: -1\n"},
		{name: "sample ratio", content: "tracing:\n  sample_ratio: 1.5\n"},
		{name: "postgres missing dsn", content: "db:\n  driver: postgres\n"},
		{name: "duration without unit", content: "http:\n  timeout: 5\n"},
		{name: "zero duration without unit", content: "http:\n  timeout: \"0\"\n"},
		{name: "zero duration with unit", content: "http:\n  timeout: \"0s\"\n"},
		{name: "zero grpc duration with unit", content: "grpc:\n  timeout: \"0s\"\n"},
		{name: "negative duration", content: "http:\n  timeout: -5s\n"},
		{name: "negative body limit", content: "http:\n  max_body_bytes: -1\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(path, []byte(tt.content), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := LoadWithViper(NewViper(), path); err == nil {
				t.Fatalf("LoadWithViper() expected error for invalid config: %s", tt.content)
			}
		})
	}
}

func TestLoadClampsIdlePoolToOpen(t *testing.T) {
	tests := []struct {
		name    string
		content string
	}{
		{name: "default idle", content: "db:\n  max_open_conns: 2\n"},
		{name: "explicit idle", content: "db:\n  max_open_conns: 2\n  max_idle_conns: 3\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(path, []byte(tt.content), 0o600); err != nil {
				t.Fatal(err)
			}
			cfg, err := LoadWithViper(NewViper(), path)
			if err != nil {
				t.Fatalf("LoadWithViper() error = %v", err)
			}
			if cfg.DB.MaxOpenConns != 2 || cfg.DB.MaxIdleConns != 2 {
				t.Fatalf("pool config = %+v, want open=2 idle=2", cfg.DB)
			}
		})
	}
}

func TestDurationEnvRequiresUnit(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("HOME", t.TempDir())

	for _, value := range []string{"5", "0", "+0", "-0"} {
		t.Run(value, func(t *testing.T) {
			t.Setenv("CAELUM_HTTP_TIMEOUT", value)
			if _, err := LoadWithViper(NewViper(), ""); err == nil {
				t.Fatalf("LoadWithViper() expected error for unitless duration %q", value)
			}
		})
	}
}

func TestDurationEnvRejectsZeroWithUnit(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("HOME", t.TempDir())

	for _, value := range []string{"0s", "+0s", "-0s"} {
		t.Run(value, func(t *testing.T) {
			t.Setenv("CAELUM_HTTP_TIMEOUT", value)
			if _, err := LoadWithViper(NewViper(), ""); err == nil {
				t.Fatalf("LoadWithViper() expected error for zero duration %q", value)
			}
		})
	}
}

func TestLoadDSNFromEnvironmentOnly(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CAELUM_DB_DSN", "env.sqlite")

	cfg, err := LoadWithViper(NewViper(), "")
	if err != nil {
		t.Fatalf("LoadWithViper() error = %v", err)
	}
	if cfg.DB.DSN != "env.sqlite" {
		t.Fatalf("db.dsn = %q, want env.sqlite", cfg.DB.DSN)
	}
}

func TestLoadPostgresFromEnvironment(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CAELUM_DB_DRIVER", "postgres")
	t.Setenv("CAELUM_DB_DSN", "postgres://localhost/caelum")

	cfg, err := LoadWithViper(NewViper(), "")
	if err != nil {
		t.Fatalf("LoadWithViper() error = %v", err)
	}
	if cfg.DB.Driver != "postgres" || cfg.DB.DSN != "postgres://localhost/caelum" {
		t.Fatalf("db = %+v, want postgres with environment DSN", cfg.DB)
	}
}

func TestRepositoryConfigMatchesDefaults(t *testing.T) {
	cfg, err := LoadWithViper(NewViper(), "../../configs/config.yaml")
	if err != nil {
		t.Fatalf("LoadWithViper(configs/config.yaml) error = %v", err)
	}
	if !reflect.DeepEqual(*cfg, Default()) {
		t.Fatalf("configs/config.yaml = %+v, want Default() = %+v", *cfg, Default())
	}
}

func TestDefaultAndWithDefaults(t *testing.T) {
	defaults := Default()
	if !defaults.Metrics.Enabled || !defaults.DB.AutoMigrate ||
		!defaults.Tracing.Insecure || defaults.Tracing.SampleRatio != 1 ||
		defaults.DB.MaxIdleConns != 5 {
		t.Fatalf("unexpected Default() = %+v", defaults)
	}
	partial := Config{}.WithDefaults()
	if partial.Metrics.Enabled || partial.DB.AutoMigrate || partial.Tracing.SampleRatio != 0 {
		t.Fatal("WithDefaults must preserve explicit false/zero booleans and ratios")
	}
}
