-- +goose Up
-- +goose StatementBegin
ALTER TABLE articles
    ADD COLUMN IF NOT EXISTS tags TEXT[] NOT NULL DEFAULT '{}';

CREATE INDEX IF NOT EXISTS idx_articles_tags_gin ON articles USING GIN(tags);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_articles_tags_gin;
ALTER TABLE articles DROP COLUMN IF EXISTS tags;
-- +goose StatementEnd
