-- +goose Up
-- SQLite cannot add CHECK constraints to existing tables. These triggers give
-- databases adopted from the previous AutoMigrate schema the same nonblank
-- invariants as freshly created tables. They are harmless duplicates on new
-- databases, which already carry equivalent CHECK constraints.
-- +goose StatementBegin
CREATE TRIGGER IF NOT EXISTS trg_categories_nonblank_insert
BEFORE INSERT ON categories
FOR EACH ROW WHEN length(trim(NEW.name)) = 0 OR length(trim(NEW.slug)) = 0
BEGIN
    SELECT RAISE(ABORT, 'categories name and slug must not be blank');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER IF NOT EXISTS trg_categories_nonblank_update
BEFORE UPDATE OF name, slug ON categories
FOR EACH ROW WHEN length(trim(NEW.name)) = 0 OR length(trim(NEW.slug)) = 0
BEGIN
    SELECT RAISE(ABORT, 'categories name and slug must not be blank');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER IF NOT EXISTS trg_tags_nonblank_insert
BEFORE INSERT ON tags
FOR EACH ROW WHEN length(trim(NEW.name)) = 0 OR length(trim(NEW.slug)) = 0
BEGIN
    SELECT RAISE(ABORT, 'tags name and slug must not be blank');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER IF NOT EXISTS trg_tags_nonblank_update
BEFORE UPDATE OF name, slug ON tags
FOR EACH ROW WHEN length(trim(NEW.name)) = 0 OR length(trim(NEW.slug)) = 0
BEGIN
    SELECT RAISE(ABORT, 'tags name and slug must not be blank');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER IF NOT EXISTS trg_posts_nonblank_insert
BEFORE INSERT ON posts
FOR EACH ROW WHEN length(trim(NEW.title)) = 0 OR length(trim(NEW.slug)) = 0
BEGIN
    SELECT RAISE(ABORT, 'posts title and slug must not be blank');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER IF NOT EXISTS trg_posts_nonblank_update
BEFORE UPDATE OF title, slug ON posts
FOR EACH ROW WHEN length(trim(NEW.title)) = 0 OR length(trim(NEW.slug)) = 0
BEGIN
    SELECT RAISE(ABORT, 'posts title and slug must not be blank');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER IF NOT EXISTS trg_comments_nonblank_insert
BEFORE INSERT ON comments
FOR EACH ROW WHEN length(trim(NEW.content)) = 0
BEGIN
    SELECT RAISE(ABORT, 'comments content must not be blank');
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER IF NOT EXISTS trg_comments_nonblank_update
BEFORE UPDATE OF content ON comments
FOR EACH ROW WHEN length(trim(NEW.content)) = 0
BEGIN
    SELECT RAISE(ABORT, 'comments content must not be blank');
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER IF EXISTS trg_comments_nonblank_update;
DROP TRIGGER IF EXISTS trg_comments_nonblank_insert;
DROP TRIGGER IF EXISTS trg_posts_nonblank_update;
DROP TRIGGER IF EXISTS trg_posts_nonblank_insert;
DROP TRIGGER IF EXISTS trg_tags_nonblank_update;
DROP TRIGGER IF EXISTS trg_tags_nonblank_insert;
DROP TRIGGER IF EXISTS trg_categories_nonblank_update;
DROP TRIGGER IF EXISTS trg_categories_nonblank_insert;
