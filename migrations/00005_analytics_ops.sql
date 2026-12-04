-- +goose Up
-- +goose StatementBegin
CREATE TABLE article_daily_metrics (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    site_id UUID NOT NULL REFERENCES sites(id) ON DELETE CASCADE,
    article_id UUID NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
    metric_date DATE NOT NULL,
    is_indexed BOOLEAN NOT NULL DEFAULT false,
    impressions INTEGER NOT NULL DEFAULT 0 CHECK (impressions >= 0),
    clicks INTEGER NOT NULL DEFAULT 0 CHECK (clicks >= 0),
    avg_position DOUBLE PRECISION NOT NULL DEFAULT 0 CHECK (avg_position >= 0),
    affiliate_outbound_clicks INTEGER NOT NULL DEFAULT 0 CHECK (affiliate_outbound_clicks >= 0),
    affiliate_conversions INTEGER NOT NULL DEFAULT 0 CHECK (affiliate_conversions >= 0),
    affiliate_revenue_usd DOUBLE PRECISION NOT NULL DEFAULT 0 CHECK (affiliate_revenue_usd >= 0),
    data_source TEXT NOT NULL DEFAULT 'gsc_api' CHECK (data_source IN ('gsc_api', 'manual_affiliate', 'demo_mock')),
    synced_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (article_id, metric_date)
);

CREATE INDEX idx_article_daily_metrics_site_date ON article_daily_metrics(site_id, metric_date DESC);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS article_daily_metrics;
-- +goose StatementEnd
