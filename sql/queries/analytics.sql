-- name: UpsertArticleDailyMetric :one
INSERT INTO article_daily_metrics (
    site_id, article_id, metric_date, is_indexed, impressions, clicks,
    avg_position, affiliate_outbound_clicks, affiliate_conversions,
    affiliate_revenue_usd, data_source
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
ON CONFLICT (article_id, metric_date) DO UPDATE
SET is_indexed = EXCLUDED.is_indexed,
    impressions = EXCLUDED.impressions,
    clicks = EXCLUDED.clicks,
    avg_position = EXCLUDED.avg_position,
    affiliate_outbound_clicks = EXCLUDED.affiliate_outbound_clicks,
    affiliate_conversions = EXCLUDED.affiliate_conversions,
    affiliate_revenue_usd = EXCLUDED.affiliate_revenue_usd,
    data_source = EXCLUDED.data_source,
    synced_at = now()
RETURNING *;

-- name: ListRecentAPISpendLogs :many
SELECT *
FROM api_spend_logs
WHERE site_id = $1
ORDER BY created_at DESC
LIMIT 50;

-- name: SummarizeAPISpendBySite :one
SELECT
    COALESCE(SUM(cost_usd) FILTER (WHERE category = 'ai' AND created_at >= date_trunc('day', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC'), 0)::double precision AS today_ai_usd,
    COALESCE(SUM(cost_usd) FILTER (WHERE category = 'serp' AND created_at >= date_trunc('day', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC'), 0)::double precision AS today_serp_usd,
    COALESCE(SUM(cost_usd), 0)::double precision AS total_usd,
    COALESCE(SUM(tokens_in), 0)::bigint AS total_tokens_in,
    COALESCE(SUM(tokens_out), 0)::bigint AS total_tokens_out
FROM api_spend_logs
WHERE site_id = $1;
