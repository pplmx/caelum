// Package logging configures structured application logging with log/slog.
package logging

import (
	"fmt"
	"io"
	"log/slog"
	"strings"

	kratoslog "github.com/go-kratos/kratos/v3/log"
	"github.com/pplmx/caelum/internal/config"
)

// New builds a structured logger using the configured level, format, and output.
func New(cfg config.LogConfig, w io.Writer) (*slog.Logger, error) {
	cfg = cfg.WithDefaults()
	level, err := parseLevel(cfg.Level)
	if err != nil {
		return nil, err
	}

	var format kratoslog.Format
	switch strings.ToLower(strings.TrimSpace(cfg.Format)) {
	case "", "text":
		format = kratoslog.FormatText
	case "json":
		format = kratoslog.FormatJSON
	default:
		return nil, fmt.Errorf("unsupported log format %q", cfg.Format)
	}

	handler := kratoslog.NewHandler(
		kratoslog.WithWriter(w),
		kratoslog.WithFormat(format),
		kratoslog.WithLevel(level),
		kratoslog.WithAddSource(cfg.AddSource),
		kratoslog.WithFilter(kratoslog.FilterKey(
			"password", "token", "secret", "authorization", "cookie", "api_key", "apikey",
		)),
	)
	return kratoslog.NewLogger(handler), nil
}

func parseLevel(raw string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "info":
		return slog.LevelInfo, nil
	case "debug":
		return slog.LevelDebug, nil
	case "warn", "warning":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("unsupported log level %q", raw)
	}
}
