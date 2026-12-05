-- +goose Up
-- +goose StatementBegin

ALTER TABLE cli_loop_config
    ADD COLUMN IF NOT EXISTS stage_timeout_minutes INTEGER NOT NULL DEFAULT 0;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

ALTER TABLE cli_loop_config
    DROP COLUMN IF EXISTS stage_timeout_minutes;

-- +goose StatementEnd
