-- +goose Up
-- Reconcile constraints that were absent from databases created by the old
-- GORM AutoMigrate workflow while remaining a no-op for fresh databases.
-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid = 'categories'::regclass AND conname = 'chk_categories_name'
    ) THEN
        ALTER TABLE categories ADD CONSTRAINT chk_categories_name CHECK (btrim(name) <> '');
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid = 'categories'::regclass AND conname = 'chk_categories_slug'
    ) THEN
        ALTER TABLE categories ADD CONSTRAINT chk_categories_slug CHECK (btrim(slug) <> '');
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid = 'tags'::regclass AND conname = 'chk_tags_name'
    ) THEN
        ALTER TABLE tags ADD CONSTRAINT chk_tags_name CHECK (btrim(name) <> '');
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid = 'tags'::regclass AND conname = 'chk_tags_slug'
    ) THEN
        ALTER TABLE tags ADD CONSTRAINT chk_tags_slug CHECK (btrim(slug) <> '');
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid = 'posts'::regclass AND conname = 'chk_posts_title'
    ) THEN
        ALTER TABLE posts ADD CONSTRAINT chk_posts_title CHECK (btrim(title) <> '');
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid = 'posts'::regclass AND conname = 'chk_posts_slug'
    ) THEN
        ALTER TABLE posts ADD CONSTRAINT chk_posts_slug CHECK (btrim(slug) <> '');
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid = 'comments'::regclass AND conname = 'chk_comments_content'
    ) THEN
        ALTER TABLE comments ADD CONSTRAINT chk_comments_content CHECK (btrim(content) <> '');
    END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
-- Constraints are part of the baseline schema and intentionally remain.
