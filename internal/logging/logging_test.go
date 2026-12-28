package logging

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"github.com/pplmx/caelum/internal/config"
)

func TestNew(t *testing.T) {
	tests := []struct {
		name       string
		cfg        config.LogConfig
		wantFormat string
		wantErr    bool
	}{
		{name: "text", cfg: config.LogConfig{Level: "info", Format: "text"}, wantFormat: "level=INFO"},
		{name: "json", cfg: config.LogConfig{Level: "debug", Format: "json"}, wantFormat: `"level":"INFO"`},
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
			logger.InfoContext(t.Context(), "hello", slog.String("key", "value"))
			if !strings.Contains(buf.String(), tt.wantFormat) {
				t.Fatalf("output %q does not contain %q", buf.String(), tt.wantFormat)
			}
		})
	}
}
