-- +goose Up
-- +goose StatementBegin
CREATE TABLE sources (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    site_id UUID NOT NULL REFERENCES sites(id) ON DELETE CASCADE,
    platform TEXT NOT NULL CHECK (platform IN ('manual', 'dataforseo_vn', 'stackexchange', 'github', 'youtube', 'reddit')),
    name TEXT NOT NULL,
    is_enabled BOOLEAN NOT NULL DEFAULT false,
    requires_commercial_license BOOLEAN NOT NULL DEFAULT false,
    commercial_license_confirmed BOOLEAN NOT NULL DEFAULT false,
    license_note TEXT NOT NULL DEFAULT '',
    config_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    rate_limit_rpm INTEGER NOT NULL DEFAULT 30 CHECK (rate_limit_rpm >= 1),
    last_collected_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (site_id, platform)
);

CREATE TABLE raw_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    site_id UUID NOT NULL REFERENCES sites(id) ON DELETE CASCADE,
    source_id UUID NOT NULL REFERENCES sources(id) ON DELETE CASCADE,
    external_id TEXT NOT NULL,
    source_url TEXT NOT NULL DEFAULT '',
    title TEXT NOT NULL,
    excerpt_sanitized TEXT NOT NULL DEFAULT '',
    language TEXT NOT NULL DEFAULT 'vi',
    engagement_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    license_tag TEXT NOT NULL DEFAULT '',
    expires_at TIMESTAMPTZ,
    collected_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (source_id, external_id)
);

CREATE INDEX idx_raw_items_site_collected ON raw_items(site_id, collected_at DESC);

CREATE TABLE serp_cache (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    site_id UUID NOT NULL REFERENCES sites(id) ON DELETE CASCADE,
    canonical_query TEXT NOT NULL,
    location_code INTEGER NOT NULL DEFAULT 2704,
    language_code TEXT NOT NULL DEFAULT 'vi',
    results_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    has_ai_overview BOOLEAN NOT NULL DEFAULT false,
    monthly_volume INTEGER,
    in_autocomplete BOOLEAN NOT NULL DEFAULT false,
    in_paa BOOLEAN NOT NULL DEFAULT false,
    provider TEXT NOT NULL DEFAULT 'demo_mock',
    fetched_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL,
    UNIQUE (site_id, canonical_query, location_code, language_code)
);

CREATE TABLE topics (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    site_id UUID NOT NULL REFERENCES sites(id) ON DELETE CASCADE,
    cluster_id UUID NOT NULL REFERENCES clusters(id) ON DELETE RESTRICT,
    primary_raw_item_id UUID REFERENCES raw_items(id) ON DELETE SET NULL,
    merged_into_topic_id UUID REFERENCES topics(id) ON DELETE SET NULL,
    original_question TEXT NOT NULL,
    canonical_query_vi TEXT NOT NULL,
    normalized_query_key TEXT NOT NULL,
    search_intent TEXT NOT NULL DEFAULT 'troubleshooting' CHECK (search_intent IN ('troubleshooting', 'configuration', 'how_to', 'comparison')),
    status TEXT NOT NULL DEFAULT 'discovered' CHECK (status IN ('discovered', 'analyzed', 'approved', 'rejected', 'merged')),
    reject_reason TEXT NOT NULL DEFAULT '',
    monetization_note TEXT NOT NULL DEFAULT '',
    monetization_override_score INTEGER CHECK (monetization_override_score IS NULL OR (monetization_override_score BETWEEN 0 AND 10)),
    approved_by UUID REFERENCES admin_users(id) ON DELETE SET NULL,
    approved_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_topics_site_status ON topics(site_id, status);
CREATE INDEX idx_topics_cluster ON topics(cluster_id);
CREATE INDEX idx_topics_norm_key ON topics(site_id, normalized_query_key);

CREATE TABLE topic_sources (
    topic_id UUID NOT NULL REFERENCES topics(id) ON DELETE CASCADE,
    raw_item_id UUID NOT NULL REFERENCES raw_items(id) ON DELETE CASCADE,
    PRIMARY KEY (topic_id, raw_item_id)
);

CREATE TABLE seo_analyses (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    topic_id UUID NOT NULL UNIQUE REFERENCES topics(id) ON DELETE CASCADE,
    gates_passed BOOLEAN NOT NULL DEFAULT false,
    gates_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    total_score INTEGER NOT NULL DEFAULT 0 CHECK (total_score BETWEEN 0 AND 100),
    confidence TEXT NOT NULL DEFAULT 'low' CHECK (confidence IN ('high', 'medium', 'low')),
    routing_bucket TEXT NOT NULL DEFAULT 'auto_reject' CHECK (routing_bucket IN ('priority_approval', 'cluster_backlog', 'auto_reject')),
    breakdown_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    missing_data TEXT[] NOT NULL DEFAULT '{}',
    serp_snapshot_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    official_source_url TEXT NOT NULL DEFAULT '',
    serp_cost_usd DOUBLE PRECISION NOT NULL DEFAULT 0,
    analyzed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE api_spend_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    site_id UUID NOT NULL REFERENCES sites(id) ON DELETE CASCADE,
    category TEXT NOT NULL CHECK (category IN ('serp', 'ai')),
    provider TEXT NOT NULL,
    operation TEXT NOT NULL,
    cost_usd DOUBLE PRECISION NOT NULL DEFAULT 0 CHECK (cost_usd >= 0),
    tokens_in INTEGER NOT NULL DEFAULT 0,
    tokens_out INTEGER NOT NULL DEFAULT 0,
    ref_id TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_api_spend_site_cat_day ON api_spend_logs(site_id, category, created_at DESC);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS api_spend_logs;
DROP TABLE IF EXISTS seo_analyses;
DROP TABLE IF EXISTS topic_sources;
DROP TABLE IF EXISTS topics;
DROP TABLE IF EXISTS serp_cache;
DROP TABLE IF EXISTS raw_items;
DROP TABLE IF EXISTS sources;
-- +goose StatementEnd
