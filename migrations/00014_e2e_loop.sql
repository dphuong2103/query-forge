-- +goose Up
-- +goose StatementBegin

ALTER TABLE cli_runs
    ALTER COLUMN handoff_job_id DROP NOT NULL;

ALTER TABLE cli_runs
    ADD COLUMN IF NOT EXISTS article_id UUID REFERENCES articles(id) ON DELETE CASCADE;

CREATE TABLE IF NOT EXISTS cli_loop_config (
    id SMALLINT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    auto_approve_topic BOOLEAN NOT NULL DEFAULT TRUE,
    run_research BOOLEAN NOT NULL DEFAULT TRUE,
    run_draft BOOLEAN NOT NULL DEFAULT TRUE,
    run_qa BOOLEAN NOT NULL DEFAULT TRUE,
    auto_revise_on_qa_fail BOOLEAN NOT NULL DEFAULT FALSE,
    max_qa_auto_revisions SMALLINT NOT NULL DEFAULT 1,
    allow_web_search_on_revision BOOLEAN NOT NULL DEFAULT TRUE,
    research_prompt TEXT NOT NULL DEFAULT '',
    draft_prompt TEXT NOT NULL DEFAULT '',
    qa_prompt TEXT NOT NULL DEFAULT '',
    revision_prompt TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO cli_loop_config (id) VALUES (1) ON CONFLICT (id) DO NOTHING;

CREATE TABLE IF NOT EXISTS e2e_runs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    topic_id UUID NOT NULL REFERENCES topics(id) ON DELETE CASCADE,
    article_id UUID REFERENCES articles(id) ON DELETE SET NULL,
    provider_id TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'running',
    current_stage TEXT NOT NULL DEFAULT 'approve',
    stages_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    log_output TEXT NOT NULL DEFAULT '',
    error_message TEXT NOT NULL DEFAULT '',
    created_by UUID REFERENCES admin_users(id) ON DELETE SET NULL,
    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_e2e_runs_topic ON e2e_runs (topic_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_cli_runs_article ON cli_runs (article_id, created_at DESC);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS e2e_runs;
DROP TABLE IF EXISTS cli_loop_config;
ALTER TABLE cli_runs DROP COLUMN IF EXISTS article_id;
-- +goose StatementEnd
