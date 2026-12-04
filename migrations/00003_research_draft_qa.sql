-- +goose Up
-- +goose StatementBegin
CREATE TABLE prompt_versions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    site_id UUID NOT NULL REFERENCES sites(id) ON DELETE CASCADE,
    stage TEXT NOT NULL CHECK (stage IN ('research', 'draft', 'qa')),
    version INTEGER NOT NULL CHECK (version >= 1),
    model_provider TEXT NOT NULL DEFAULT 'mock',
    model_name TEXT NOT NULL DEFAULT 'mock-grounded-v1',
    system_prompt TEXT NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (site_id, stage, version)
);

CREATE TABLE research_reports (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    site_id UUID NOT NULL REFERENCES sites(id) ON DELETE CASCADE,
    topic_id UUID NOT NULL UNIQUE REFERENCES topics(id) ON DELETE CASCADE,
    prompt_version_id UUID REFERENCES prompt_versions(id) ON DELETE SET NULL,
    status TEXT NOT NULL DEFAULT 'completed' CHECK (status IN ('pending', 'completed', 'failed')),
    summary TEXT NOT NULL DEFAULT '',
    sources_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    claims_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    conflicts_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    cost_usd DOUBLE PRECISION NOT NULL DEFAULT 0,
    tokens_in INTEGER NOT NULL DEFAULT 0,
    tokens_out INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE articles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    site_id UUID NOT NULL REFERENCES sites(id) ON DELETE CASCADE,
    cluster_id UUID NOT NULL REFERENCES clusters(id) ON DELETE RESTRICT,
    topic_id UUID NOT NULL UNIQUE REFERENCES topics(id) ON DELETE CASCADE,
    research_report_id UUID NOT NULL REFERENCES research_reports(id) ON DELETE RESTRICT,
    slug TEXT NOT NULL,
    title TEXT NOT NULL,
    meta_title TEXT NOT NULL DEFAULT '',
    meta_description TEXT NOT NULL DEFAULT '',
    direct_answer TEXT NOT NULL DEFAULT '',
    scope_limitations TEXT NOT NULL DEFAULT '',
    body_markdown TEXT NOT NULL DEFAULT '',
    faq_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    references_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    affiliate_tools_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    internal_links_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    status TEXT NOT NULL DEFAULT 'reviewing' CHECK (status IN ('generating', 'reviewing', 'needs_revision', 'ready_to_publish', 'scheduled', 'published', 'rejected', 'failed')),
    revision_count INTEGER NOT NULL DEFAULT 0 CHECK (revision_count >= 0),
    human_checklist_json JSONB NOT NULL DEFAULT '{"sources_verified":false,"no_fake_testing":false,"natural_vietnamese":false,"scope_verified":false}'::jsonb,
    reviewer_id UUID REFERENCES admin_users(id) ON DELETE SET NULL,
    reviewer_minutes INTEGER NOT NULL DEFAULT 0 CHECK (reviewer_minutes >= 0),
    reviewed_at TIMESTAMPTZ,
    scheduled_for TIMESTAMPTZ,
    published_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (site_id, slug)
);

CREATE INDEX idx_articles_site_status ON articles(site_id, status);
CREATE INDEX idx_articles_cluster_status ON articles(cluster_id, status);

CREATE TABLE qa_reviews (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    article_id UUID NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
    revision_number INTEGER NOT NULL DEFAULT 0,
    reviewer_type TEXT NOT NULL DEFAULT 'automated' CHECK (reviewer_type IN ('automated', 'human')),
    passed BOOLEAN NOT NULL DEFAULT false,
    quality_score INTEGER NOT NULL DEFAULT 0 CHECK (quality_score BETWEEN 0 AND 100),
    deterministic_checks_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    findings_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    revision_request TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_qa_reviews_article ON qa_reviews(article_id, created_at DESC);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS qa_reviews;
DROP TABLE IF EXISTS articles;
DROP TABLE IF EXISTS research_reports;
DROP TABLE IF EXISTS prompt_versions;
-- +goose StatementEnd
