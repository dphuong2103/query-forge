-- +goose Up
-- +goose StatementBegin
CREATE TABLE article_versions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    article_id UUID NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
    version_number INTEGER NOT NULL CHECK (version_number >= 1),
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
    change_note TEXT NOT NULL DEFAULT '',
    published_by UUID REFERENCES admin_users(id) ON DELETE SET NULL,
    published_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (article_id, version_number)
);

CREATE INDEX idx_article_versions_article ON article_versions(article_id, version_number DESC);

CREATE TABLE publish_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    site_id UUID NOT NULL REFERENCES sites(id) ON DELETE CASCADE,
    article_id UUID NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
    idempotency_key TEXT NOT NULL UNIQUE,
    action TEXT NOT NULL CHECK (action IN ('publish', 'update', 'unpublish', 'schedule')),
    is_initial_publish BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_publish_events_site_day ON publish_events(site_id, created_at DESC);

CREATE TABLE error_reports (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    site_id UUID NOT NULL REFERENCES sites(id) ON DELETE CASCADE,
    article_id UUID NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
    reporter_note TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'resolved')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_error_reports_article ON error_reports(article_id, created_at DESC);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS error_reports;
DROP TABLE IF EXISTS publish_events;
DROP TABLE IF EXISTS article_versions;
-- +goose StatementEnd
