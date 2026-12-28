-- +goose Up
-- The baseline is idempotent so databases created by the previous GORM
-- AutoMigrate workflow can be adopted in place. Existing tables are preserved;
-- missing query-aligned indexes are added below.
CREATE TABLE IF NOT EXISTS categories (
    id BIGSERIAL PRIMARY KEY,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    name VARCHAR(255) NOT NULL,
    slug VARCHAR(255) NOT NULL,
    CONSTRAINT chk_categories_name CHECK (btrim(name) <> ''),
    CONSTRAINT chk_categories_slug CHECK (btrim(slug) <> '')
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_categories_name ON categories (name);
CREATE UNIQUE INDEX IF NOT EXISTS idx_categories_slug ON categories (slug);

CREATE TABLE IF NOT EXISTS tags (
    id BIGSERIAL PRIMARY KEY,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    name VARCHAR(255) NOT NULL,
    slug VARCHAR(255) NOT NULL,
    CONSTRAINT chk_tags_name CHECK (btrim(name) <> ''),
    CONSTRAINT chk_tags_slug CHECK (btrim(slug) <> '')
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_tags_name ON tags (name);
CREATE UNIQUE INDEX IF NOT EXISTS idx_tags_slug ON tags (slug);

CREATE TABLE IF NOT EXISTS posts (
    id BIGSERIAL PRIMARY KEY,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    title VARCHAR(255) NOT NULL,
    content TEXT NOT NULL,
    slug VARCHAR(255) NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'draft',
    author VARCHAR(255) NOT NULL DEFAULT '',
    category_id BIGINT,
    CONSTRAINT fk_posts_category FOREIGN KEY (category_id)
        REFERENCES categories (id) ON DELETE SET NULL ON UPDATE CASCADE,
    CONSTRAINT chk_posts_status CHECK (status IN ('draft', 'published', 'archived')),
    CONSTRAINT chk_posts_title CHECK (btrim(title) <> ''),
    CONSTRAINT chk_posts_slug CHECK (btrim(slug) <> '')
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_posts_slug ON posts (slug);
CREATE INDEX IF NOT EXISTS idx_posts_created_at ON posts (created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_posts_status_created_at ON posts (status, created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_posts_author_created_at ON posts (author, created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_posts_category_created_at ON posts (category_id, created_at DESC, id DESC);

CREATE TABLE IF NOT EXISTS post_tags (
    post_id BIGINT NOT NULL,
    tag_id BIGINT NOT NULL,
    PRIMARY KEY (post_id, tag_id),
    CONSTRAINT fk_post_tags_post FOREIGN KEY (post_id)
        REFERENCES posts (id) ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT fk_post_tags_tag FOREIGN KEY (tag_id)
        REFERENCES tags (id) ON DELETE CASCADE ON UPDATE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_post_tags_tag_id ON post_tags (tag_id);

CREATE TABLE IF NOT EXISTS comments (
    id BIGSERIAL PRIMARY KEY,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    content TEXT NOT NULL,
    post_id BIGINT NOT NULL,
    parent_id BIGINT,
    rating INTEGER NOT NULL DEFAULT 0,
    nickname VARCHAR(255) NOT NULL DEFAULT '',
    email VARCHAR(255) NOT NULL DEFAULT '',
    website VARCHAR(255) NOT NULL DEFAULT '',
    CONSTRAINT fk_comments_post FOREIGN KEY (post_id)
        REFERENCES posts (id) ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT fk_comments_parent FOREIGN KEY (parent_id)
        REFERENCES comments (id) ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT chk_comments_rating CHECK (rating >= 0 AND rating <= 5),
    CONSTRAINT chk_comments_content CHECK (btrim(content) <> '')
);
CREATE INDEX IF NOT EXISTS idx_comments_post_created_at ON comments (post_id, created_at ASC, id ASC);
CREATE INDEX IF NOT EXISTS idx_comments_parent_id ON comments (parent_id);

-- +goose Down
DROP TABLE IF EXISTS comments;
DROP TABLE IF EXISTS post_tags;
DROP TABLE IF EXISTS posts;
DROP TABLE IF EXISTS tags;
DROP TABLE IF EXISTS categories;
