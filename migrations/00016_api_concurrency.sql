-- +goose Up
-- +goose StatementBegin

ALTER TABLE cli_loop_config
    ADD COLUMN IF NOT EXISTS max_concurrent_runs SMALLINT NOT NULL DEFAULT 3;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

ALTER TABLE cli_loop_config
    DROP COLUMN IF EXISTS max_concurrent_runs;

-- +goose StatementEnd
