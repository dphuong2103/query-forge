-- +goose Up
-- +goose StatementBegin

CREATE TABLE IF NOT EXISTS cli_settings (
    id SMALLINT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    auto_run_cli BOOLEAN NOT NULL DEFAULT TRUE,
    default_cli_provider TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO cli_settings (id, auto_run_cli, default_cli_provider)
VALUES (1, TRUE, '')
ON CONFLICT (id) DO NOTHING;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS cli_settings;
-- +goose StatementEnd
