package data

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"testing"

	"github.com/pplmx/caelum/internal/config"
)

func TestWithSQLitePragmas(t *testing.T) {
	tests := []struct {
		name string
		dsn  string
		want string
	}{
		{
			name: "memory skips file-only pragmas",
			dsn:  "file:test?mode=memory&cache=shared",
			want: "file:test?mode=memory&cache=shared&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)",
		},
		{
			name: "file enables WAL and normal sync",
			dsn:  "caelum.db",
			want: "caelum.db?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)" +
				"&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)",
		},
		{
			name: "existing pragmas preserved",
			dsn:  "file:test.db?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)",
			want: "file:test.db?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&" +
				"_pragma=synchronous(NORMAL)&_pragma=busy_timeout(5000)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := withSQLitePragmas(tt.dsn); got != tt.want {
				t.Fatalf("withSQLitePragmas(%q) = %q, want %q", tt.dsn, got, tt.want)
			}
		})
	}
}

func TestMigrateSQLiteIdempotent(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	dsn := filepath.Join(t.TempDir(), "caelum.db")
	cfg := &config.Config{DB: config.DBConfig{
		Driver:      "sqlite",
		DSN:         dsn,
		AutoMigrate: false,
	}}
	db, cleanup, err := NewDBConn(cfg, logger)
	if err != nil {
		t.Fatalf("NewDBConn() error = %v", err)
	}
	t.Cleanup(cleanup)

	var journalMode string
	if err := db.Raw("PRAGMA journal_mode").Scan(&journalMode).Error; err != nil {
		t.Fatalf("read journal_mode: %v", err)
	}
	if journalMode != "wal" {
		t.Fatalf("journal_mode = %q, want wal", journalMode)
	}
	var foreignKeys int
	if err := db.Raw("PRAGMA foreign_keys").Scan(&foreignKeys).Error; err != nil {
		t.Fatalf("read foreign_keys: %v", err)
	}
	if foreignKeys != 1 {
		t.Fatalf("foreign_keys = %d, want 1", foreignKeys)
	}

	applied, err := migrate(t.Context(), db, "sqlite")
	if err != nil {
		t.Fatalf("migrate() error = %v", err)
	}
	if applied != 2 {
		t.Fatalf("migrate() applied = %d, want 2", applied)
	}
	applied, err = migrate(t.Context(), db, "sqlite")
	if err != nil {
		t.Fatalf("second migrate() error = %v", err)
	}
	if applied != 0 {
		t.Fatalf("second migrate() applied = %d, want 0", applied)
	}

	for _, table := range []string{
		"categories", "tags", "posts", "post_tags", "comments", "goose_db_version",
	} {
		var count int64
		if err := db.Raw(
			"SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = ?", table,
		).Scan(&count).Error; err != nil {
			t.Fatalf("check table %s: %v", table, err)
		}
		if count != 1 {
			t.Fatalf("table %s exists = %d, want 1", table, count)
		}
	}
}

func TestMigrationStatusesAndCanceledContext(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	dsn := filepath.Join(t.TempDir(), "status.db")
	cfg := &config.Config{DB: config.DBConfig{
		Driver:      "sqlite",
		DSN:         dsn,
		AutoMigrate: false,
	}}
	db, cleanup, err := NewDBConn(cfg, logger)
	if err != nil {
		t.Fatalf("NewDBConn() error = %v", err)
	}
	t.Cleanup(cleanup)

	statuses, err := MigrationStatuses(t.Context(), db, "sqlite")
	if err != nil {
		t.Fatalf("MigrationStatuses() error = %v", err)
	}
	if len(statuses) != 2 {
		t.Fatalf("pending status count = %d, want 2", len(statuses))
	}
	for _, status := range statuses {
		if status.State != "pending" {
			t.Fatalf("migration %d state = %q, want pending", status.Version, status.State)
		}
	}
	if applied, err := migrate(t.Context(), db, "sqlite"); err != nil || applied != 2 {
		t.Fatalf("migrate() = %d, %v; want 2, nil", applied, err)
	}
	statuses, err = MigrationStatuses(t.Context(), db, "sqlite")
	if err != nil {
		t.Fatalf("MigrationStatuses() after migrate error = %v", err)
	}
	for _, status := range statuses {
		if status.State != "applied" || status.AppliedAt.IsZero() {
			t.Fatalf("migration %d = %+v, want applied with timestamp", status.Version, status)
		}
	}

	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := NewDBConnContext(canceled, cfg, logger); !errors.Is(err, context.Canceled) {
		t.Fatalf("NewDBConnContext(canceled) error = %v, want context.Canceled", err)
	}
}

func TestMigrateAdoptsLegacyAutoMigrateSchema(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	dsn := filepath.Join(t.TempDir(), "legacy.db")
	cfg := &config.Config{DB: config.DBConfig{
		Driver:      "sqlite",
		DSN:         dsn,
		AutoMigrate: false,
	}}
	db, cleanup, err := NewDBConn(cfg, logger)
	if err != nil {
		t.Fatalf("NewDBConn() error = %v", err)
	}
	t.Cleanup(cleanup)

	legacyStatements := []string{
		"CREATE TABLE `categories` (`id` integer PRIMARY KEY AUTOINCREMENT,`created_at` datetime NOT NULL,`updated_at` datetime NOT NULL,`name` varchar(255) NOT NULL,`slug` varchar(255) NOT NULL)",
		"CREATE UNIQUE INDEX `idx_categories_name` ON `categories`(`name`)",
		"CREATE UNIQUE INDEX `idx_categories_slug` ON `categories`(`slug`)",
		"CREATE TABLE `tags` (`id` integer PRIMARY KEY AUTOINCREMENT,`created_at` datetime NOT NULL,`updated_at` datetime NOT NULL,`name` varchar(255) NOT NULL,`slug` varchar(255) NOT NULL)",
		"CREATE UNIQUE INDEX `idx_tags_name` ON `tags`(`name`)",
		"CREATE UNIQUE INDEX `idx_tags_slug` ON `tags`(`slug`)",
		"CREATE TABLE `posts` (`id` integer PRIMARY KEY AUTOINCREMENT,`created_at` datetime NOT NULL,`updated_at` datetime NOT NULL,`title` varchar(255) NOT NULL,`content` text NOT NULL,`slug` varchar(255) NOT NULL,`status` varchar(32) NOT NULL DEFAULT \"draft\",`author` varchar(255) NOT NULL DEFAULT \"\",`category_id` integer,CONSTRAINT `fk_posts_category` FOREIGN KEY (`category_id`) REFERENCES `categories`(`id`) ON DELETE SET NULL ON UPDATE CASCADE,CONSTRAINT `chk_posts_status` CHECK (status IN ('draft','published','archived')))",
		"CREATE UNIQUE INDEX `idx_posts_slug` ON `posts`(`slug`)",
		"CREATE TABLE `post_tags` (`post_id` integer,`tag_id` integer,PRIMARY KEY (`post_id`,`tag_id`),CONSTRAINT `fk_post_tags_post` FOREIGN KEY (`post_id`) REFERENCES `posts`(`id`) ON DELETE CASCADE ON UPDATE CASCADE,CONSTRAINT `fk_post_tags_tag` FOREIGN KEY (`tag_id`) REFERENCES `tags`(`id`) ON DELETE CASCADE ON UPDATE CASCADE)",
		"CREATE TABLE `comments` (`id` integer PRIMARY KEY AUTOINCREMENT,`created_at` datetime NOT NULL,`updated_at` datetime NOT NULL,`content` text NOT NULL,`post_id` integer NOT NULL,`parent_id` integer,`rating` integer NOT NULL DEFAULT 0,`nickname` varchar(255) NOT NULL DEFAULT \"\",`email` varchar(255) NOT NULL DEFAULT \"\",`website` varchar(255) NOT NULL DEFAULT \"\",CONSTRAINT `fk_comments_post` FOREIGN KEY (`post_id`) REFERENCES `posts`(`id`) ON DELETE CASCADE ON UPDATE CASCADE,CONSTRAINT `fk_comments_parent` FOREIGN KEY (`parent_id`) REFERENCES `comments`(`id`) ON DELETE CASCADE ON UPDATE CASCADE,CONSTRAINT `chk_comments_rating` CHECK (rating >= 0 AND rating <= 5))",
		"CREATE INDEX `idx_comments_post_id` ON `comments`(`post_id`)",
	}
	for _, statement := range legacyStatements {
		if err := db.Exec(statement).Error; err != nil {
			t.Fatalf("create legacy schema: %v", err)
		}
	}
	if err := db.Exec(
		"INSERT INTO categories (created_at, updated_at, name, slug) VALUES (CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, 'Legacy', 'legacy')",
	).Error; err != nil {
		t.Fatalf("insert legacy category: %v", err)
	}
	if err := db.Exec(
		"INSERT INTO posts (created_at, updated_at, title, content, slug, status, author) VALUES (CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, 'Legacy Post', 'body', 'legacy-post', 'draft', '')",
	).Error; err != nil {
		t.Fatalf("insert legacy post: %v", err)
	}

	applied, err := migrate(t.Context(), db, "sqlite")
	if err != nil {
		t.Fatalf("migrate() error = %v", err)
	}
	if applied != 2 {
		t.Fatalf("migrate() applied = %d, want 2", applied)
	}
	applied, err = migrate(t.Context(), db, "sqlite")
	if err != nil {
		t.Fatalf("second migrate() error = %v", err)
	}
	if applied != 0 {
		t.Fatalf("second migrate() applied = %d, want 0", applied)
	}

	for _, index := range []string{
		"idx_posts_created_at",
		"idx_posts_status_created_at",
		"idx_posts_author_created_at",
		"idx_posts_category_created_at",
		"idx_comments_post_created_at",
	} {
		var count int64
		if err := db.Raw(
			"SELECT count(*) FROM sqlite_master WHERE type = 'index' AND name = ?", index,
		).Scan(&count).Error; err != nil {
			t.Fatalf("check index %s: %v", index, err)
		}
		if count != 1 {
			t.Fatalf("index %s exists = %d, want 1", index, count)
		}
	}

	var title string
	if err := db.Raw("SELECT title FROM posts WHERE slug = 'legacy-post'").Scan(&title).Error; err != nil {
		t.Fatalf("read legacy post: %v", err)
	}
	if title != "Legacy Post" {
		t.Fatalf("legacy post title = %q, want Legacy Post", title)
	}

	var triggers int64
	if err := db.Raw(
		"SELECT count(*) FROM sqlite_master WHERE type = 'trigger' AND name LIKE 'trg_%_nonblank_%'",
	).Scan(&triggers).Error; err != nil {
		t.Fatalf("count reconciliation triggers: %v", err)
	}
	if triggers != 8 {
		t.Fatalf("reconciliation triggers = %d, want 8", triggers)
	}
	if err := db.Exec(
		"UPDATE posts SET title = '   ' WHERE slug = 'legacy-post'",
	).Error; err == nil {
		t.Fatal("legacy schema accepted a blank post title after reconciliation")
	}
}
