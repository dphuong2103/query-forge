-- +goose Up
-- +goose StatementBegin

ALTER TABLE topics
    ADD COLUMN IF NOT EXISTS user_example TEXT NOT NULL DEFAULT '';

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

ALTER TABLE topics
    DROP COLUMN IF EXISTS user_example;

-- +goose StatementEnd
