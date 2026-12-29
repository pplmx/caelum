package data

import (
	"bytes"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pplmx/caelum/internal/config"
	"github.com/pplmx/caelum/internal/data/model"
)

func TestRedactSQL(t *testing.T) {
	tests := []struct {
		name  string
		query string
		want  string
	}{
		{
			name:  "string literal",
			query: "INSERT INTO posts (title, content) VALUES ('hello', 'secret body')",
			want:  "INSERT INTO posts (title, content) VALUES ('?', '?')",
		},
		{
			name:  "escaped quote",
			query: "SELECT * FROM posts WHERE title = 'it''s fine' AND id = 1",
			want:  "SELECT * FROM posts WHERE title = '?' AND id = 1",
		},
		{
			name:  "no literals",
			query: "SELECT count(*) FROM posts WHERE status = ?",
			want:  "SELECT count(*) FROM posts WHERE status = ?",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := redactSQL(tt.query); got != tt.want {
				t.Fatalf("redactSQL(%q) = %q, want %q", tt.query, got, tt.want)
			}
		})
	}
}

func TestGormLoggerKeepsParametersOutOfSQL(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	cfg := config.Default()
	cfg.DB.Driver = "sqlite"
	cfg.DB.DSN = filepath.Join(t.TempDir(), "logger.db")
	cfg.DB.AutoMigrate = true
	db, cleanup, err := NewDBConnContext(t.Context(), &cfg, logger)
	if err != nil {
		t.Fatalf("NewDBConnContext() error = %v", err)
	}
	t.Cleanup(cleanup)

	first := &model.Category{Name: "Secret Category", Slug: "secret-category"}
	if err := db.Create(first).Error; err != nil {
		t.Fatalf("create first category: %v", err)
	}
	duplicate := &model.Category{Name: "Secret Category", Slug: "secret-category-2"}
	if err := db.Create(duplicate).Error; err == nil {
		t.Fatal("expected duplicate category error")
	}

	output := logs.String()
	if !strings.Contains(output, "sql query failed") {
		t.Fatalf("expected SQL error log, got %q", output)
	}
	if strings.Contains(output, "Secret Category") || strings.Contains(output, "secret-category") {
		t.Fatalf("SQL log leaked parameter values: %q", output)
	}
	if !strings.Contains(output, "?") {
		t.Fatalf("SQL log should retain placeholders, got %q", output)
	}
}
