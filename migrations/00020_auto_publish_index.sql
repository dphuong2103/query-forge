-- +goose Up
-- +goose StatementBegin
ALTER TABLE automation_settings
    ADD COLUMN IF NOT EXISTS auto_publish_index BOOLEAN NOT NULL DEFAULT TRUE;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE automation_settings
    DROP COLUMN IF EXISTS auto_publish_index;
-- +goose StatementEnd
