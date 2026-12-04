-- +goose Up
-- +goose StatementBegin
ALTER TABLE site_settings
    ADD COLUMN IF NOT EXISTS llm_step_modes_json JSONB NOT NULL
    DEFAULT '{"query_mapping":"handoff","scoring_classifiers":"handoff","research":"handoff","draft":"handoff","qa":"handoff"}'::jsonb;

ALTER TABLE prompt_versions
    DROP CONSTRAINT IF EXISTS prompt_versions_stage_check;
ALTER TABLE prompt_versions
    ADD CONSTRAINT prompt_versions_stage_check
    CHECK (stage IN ('query_mapping', 'scoring_classifiers', 'research', 'draft', 'qa'));

ALTER TABLE qa_reviews
    DROP CONSTRAINT IF EXISTS qa_reviews_reviewer_type_check;
ALTER TABLE qa_reviews
    ADD CONSTRAINT qa_reviews_reviewer_type_check
    CHECK (reviewer_type IN ('automated', 'human', 'handoff_ai'));

CREATE TABLE llm_handoff_jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    site_id UUID NOT NULL REFERENCES sites(id) ON DELETE CASCADE,
    step TEXT NOT NULL CHECK (step IN ('query_mapping', 'scoring_classifiers', 'research', 'draft', 'qa')),
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'imported', 'failed', 'cancelled')),
    item_count INTEGER NOT NULL DEFAULT 1 CHECK (item_count >= 1),
    prompt_pack_markdown TEXT NOT NULL,
    expected_format TEXT NOT NULL CHECK (expected_format IN ('json', 'markdown_frontmatter')),
    allowed_source_urls TEXT[] NOT NULL DEFAULT '{}',
    context_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    pasted_output TEXT NOT NULL DEFAULT '',
    validation_errors_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_by UUID REFERENCES admin_users(id) ON DELETE SET NULL,
    imported_by UUID REFERENCES admin_users(id) ON DELETE SET NULL,
    imported_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_llm_handoff_jobs_site_step_status
    ON llm_handoff_jobs(site_id, step, status, created_at DESC);

CREATE TABLE llm_handoff_job_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    job_id UUID NOT NULL REFERENCES llm_handoff_jobs(id) ON DELETE CASCADE,
    entity_type TEXT NOT NULL CHECK (entity_type IN ('topic', 'article')),
    entity_id UUID NOT NULL,
    item_order INTEGER NOT NULL DEFAULT 0,
    UNIQUE (job_id, entity_type, entity_id)
);

CREATE INDEX idx_llm_handoff_job_items_job ON llm_handoff_job_items(job_id, item_order ASC);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS llm_handoff_job_items;
DROP TABLE IF EXISTS llm_handoff_jobs;

ALTER TABLE qa_reviews
    DROP CONSTRAINT IF EXISTS qa_reviews_reviewer_type_check;
ALTER TABLE qa_reviews
    ADD CONSTRAINT qa_reviews_reviewer_type_check
    CHECK (reviewer_type IN ('automated', 'human'));

DELETE FROM prompt_versions WHERE stage IN ('query_mapping', 'scoring_classifiers');
ALTER TABLE prompt_versions
    DROP CONSTRAINT IF EXISTS prompt_versions_stage_check;
ALTER TABLE prompt_versions
    ADD CONSTRAINT prompt_versions_stage_check
    CHECK (stage IN ('research', 'draft', 'qa'));

ALTER TABLE site_settings
    DROP COLUMN IF EXISTS llm_step_modes_json;
-- +goose StatementEnd
