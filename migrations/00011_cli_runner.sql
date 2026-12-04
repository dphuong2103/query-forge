-- +goose Up
-- +goose StatementBegin

CREATE TABLE IF NOT EXISTS cli_providers (
    id TEXT PRIMARY KEY,
    display_name TEXT NOT NULL,
    binary_name TEXT NOT NULL,
    is_builtin BOOLEAN NOT NULL DEFAULT FALSE,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    default_model TEXT NOT NULL DEFAULT '',
    exec_args_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    login_args_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    stdin_prompt BOOLEAN NOT NULL DEFAULT TRUE,
    output_mode TEXT NOT NULL DEFAULT 'stdout',
    output_json_field TEXT NOT NULL DEFAULT '',
    env_vars_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    notes TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS cli_runs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    handoff_job_id UUID NOT NULL REFERENCES llm_handoff_jobs(id) ON DELETE CASCADE,
    provider_id TEXT NOT NULL,
    model_used TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'running',
    command_summary TEXT NOT NULL DEFAULT '',
    log_output TEXT NOT NULL DEFAULT '',
    raw_output TEXT NOT NULL DEFAULT '',
    error_message TEXT NOT NULL DEFAULT '',
    created_by UUID REFERENCES admin_users(id) ON DELETE SET NULL,
    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_cli_runs_handoff_job ON cli_runs (handoff_job_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_cli_runs_status ON cli_runs (status, created_at DESC);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS cli_runs;
DROP TABLE IF EXISTS cli_providers;
-- +goose StatementEnd
