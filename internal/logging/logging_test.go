package logging

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	kratoslog "github.com/go-kratos/kratos/v3/log"
	"github.com/pplmx/caelum/internal/config"
)

func TestNew(t *testing.T) {
	tests := []struct {
		name       string
		cfg        config.LogConfig
		wantFormat string
		debug      bool
		wantErr    bool
	}{
		{name: "text", cfg: config.LogConfig{Level: "info", Format: "text"}, wantFormat: "level=INFO"},
		{name: "json debug", cfg: config.LogConfig{Level: "debug", Format: "json"}, wantFormat: `"level":"DEBUG"`, debug: true},
		{name: "invalid level", cfg: config.LogConfig{Level: "verbose", Format: "text"}, wantErr: true},
		{name: "invalid format", cfg: config.LogConfig{Level: "info", Format: "yaml"}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			logger, err := New(tt.cfg, &buf)
			if tt.wantErr {
				if err == nil {
					t.Fatal("New() expected error")
				}
				return
			}
			if err != nil {
				t.Fatalf("New() error = %v", err)
			}
			if tt.debug {
				logger.DebugContext(t.Context(), "hello", slog.String("key", "value"))
			} else {
				logger.InfoContext(t.Context(), "hello", slog.String("key", "value"))
			}
			if !strings.Contains(buf.String(), tt.wantFormat) {
				t.Fatalf("output %q does not contain %q", buf.String(), tt.wantFormat)
			}
		})
	}
}

func TestNewDoesNotDuplicateContextAttrs(t *testing.T) {
	var buf bytes.Buffer
	logger, err := New(config.LogConfig{Level: "info", Format: "text"}, &buf)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	ctx := kratoslog.ContextWithAttrs(t.Context(), slog.String("trace_id", "abc"))
	logger.InfoContext(ctx, "hello")
	if count := strings.Count(buf.String(), "trace_id=abc"); count != 1 {
		t.Fatalf("trace_id appears %d times in %q, want 1", count, buf.String())
	}
}
