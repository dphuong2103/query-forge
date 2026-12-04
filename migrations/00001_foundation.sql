-- +goose Up
-- +goose StatementBegin
CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE sites (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slug TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    domain TEXT NOT NULL DEFAULT '',
    language TEXT NOT NULL DEFAULT 'vi',
    country_code TEXT NOT NULL DEFAULT 'VN',
    umbrella_description TEXT NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE site_settings (
    site_id UUID PRIMARY KEY REFERENCES sites(id) ON DELETE CASCADE,
    auto_publish BOOLEAN NOT NULL DEFAULT false,
    daily_publish_cap INTEGER NOT NULL DEFAULT 5 CHECK (daily_publish_cap BETWEEN 1 AND 50),
    target_daily_cadence_min DOUBLE PRECISION NOT NULL DEFAULT 1.0 CHECK (target_daily_cadence_min > 0),
    target_daily_cadence_max DOUBLE PRECISION NOT NULL DEFAULT 1.5 CHECK (target_daily_cadence_max >= target_daily_cadence_min),
    hub_min_published_articles INTEGER NOT NULL DEFAULT 5 CHECK (hub_min_published_articles >= 1),
    daily_ai_budget_usd DOUBLE PRECISION NOT NULL DEFAULT 5.0 CHECK (daily_ai_budget_usd >= 0),
    daily_serp_budget_usd DOUBLE PRECISION NOT NULL DEFAULT 2.0 CHECK (daily_serp_budget_usd >= 0),
    per_job_ai_budget_usd DOUBLE PRECISION NOT NULL DEFAULT 1.0 CHECK (per_job_ai_budget_usd >= 0),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE clusters (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    site_id UUID NOT NULL REFERENCES sites(id) ON DELETE CASCADE,
    slug TEXT NOT NULL,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'scale', 'watch', 'killed')),
    incumbent_domains TEXT[] NOT NULL DEFAULT '{}',
    min_published_articles INTEGER NOT NULL DEFAULT 5 CHECK (min_published_articles >= 1),
    published_article_count INTEGER NOT NULL DEFAULT 0 CHECK (published_article_count >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (site_id, slug)
);

CREATE INDEX idx_clusters_site_status ON clusters(site_id, status);

CREATE TABLE admin_users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email TEXT NOT NULL UNIQUE,
    display_name TEXT NOT NULL,
    role TEXT NOT NULL DEFAULT 'admin' CHECK (role IN ('admin', 'editor')),
    password_hash TEXT NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE admin_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    admin_user_id UUID NOT NULL REFERENCES admin_users(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    ip_address TEXT NOT NULL DEFAULT '',
    user_agent TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_admin_sessions_user ON admin_sessions(admin_user_id);
CREATE INDEX idx_admin_sessions_expires ON admin_sessions(expires_at);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS admin_sessions;
DROP TABLE IF EXISTS admin_users;
DROP TABLE IF EXISTS clusters;
DROP TABLE IF EXISTS site_settings;
DROP TABLE IF EXISTS sites;
-- +goose StatementEnd
