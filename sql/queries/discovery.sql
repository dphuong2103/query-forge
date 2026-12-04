-- name: EnsureSource :one
INSERT INTO sources (
    site_id, platform, name, is_enabled,
    requires_commercial_license, commercial_license_confirmed,
    license_note, config_json, rate_limit_rpm
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
ON CONFLICT (site_id, platform) DO NOTHING
RETURNING *;

-- name: ListSourcesBySite :many
SELECT *
FROM sources
WHERE site_id = $1
ORDER BY created_at ASC;

-- name: GetSourceByID :one
SELECT *
FROM sources
WHERE id = $1;

-- name: GetSourceBySiteAndPlatform :one
SELECT *
FROM sources
WHERE site_id = $1 AND platform = $2;

-- name: UpdateSource :one
UPDATE sources
SET is_enabled = $2,
    commercial_license_confirmed = $3,
    config_json = $4,
    rate_limit_rpm = $5,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: MarkSourceCollected :exec
UPDATE sources
SET last_collected_at = now(), updated_at = now()
WHERE id = $1;

-- name: UpsertRawItem :one
INSERT INTO raw_items (
    site_id, source_id, external_id, source_url, title,
    excerpt_sanitized, language, engagement_json, license_tag, expires_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
ON CONFLICT (source_id, external_id) DO UPDATE
SET engagement_json = EXCLUDED.engagement_json
RETURNING *;

-- name: GetRawItemByID :one
SELECT *
FROM raw_items
WHERE id = $1;

-- name: LinkTopicSource :exec
INSERT INTO topic_sources (topic_id, raw_item_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: ListTopicSources :many
SELECT r.*
FROM topic_sources ts
JOIN raw_items r ON r.id = ts.raw_item_id
WHERE ts.topic_id = $1
ORDER BY r.collected_at DESC;

-- name: CopyTopicSources :exec
INSERT INTO topic_sources (topic_id, raw_item_id)
SELECT sqlc.arg(target_topic_id)::uuid, ts.raw_item_id
FROM topic_sources ts
WHERE ts.topic_id = sqlc.arg(source_topic_id)
ON CONFLICT DO NOTHING;

-- name: CreateTopic :one
INSERT INTO topics (
    site_id, cluster_id, primary_raw_item_id, original_question,
    canonical_query_vi, normalized_query_key, search_intent, status, monetization_note
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: GetTopicByID :one
SELECT *
FROM topics
WHERE id = $1;

-- name: ListTopicsWithAnalysis :many
SELECT
    t.id,
    t.site_id,
    t.cluster_id,
    c.slug AS cluster_slug,
    c.name AS cluster_name,
    c.published_article_count AS cluster_published_count,
    t.original_question,
    t.canonical_query_vi,
    t.normalized_query_key,
    t.search_intent,
    t.status,
    t.reject_reason,
    t.monetization_note,
    t.monetization_override_score,
    t.merged_into_topic_id,
    t.approved_at,
    t.created_at,
    t.updated_at,
    COALESCE(src.platform, 'manual')::text AS source_platform,
    COALESCE(r.source_url, '')::text AS primary_source_url,
    COALESCE(r.license_tag, '')::text AS license_tag,
    COALESCE(sa.gates_passed, false)::boolean AS gates_passed,
    COALESCE(sa.gates_json, '{}'::jsonb)::jsonb AS gates_json,
    COALESCE(sa.total_score, 0)::integer AS total_score,
    COALESCE(sa.confidence, 'low')::text AS confidence,
    COALESCE(sa.routing_bucket, 'auto_reject')::text AS routing_bucket,
    COALESCE(sa.breakdown_json, '[]'::jsonb)::jsonb AS breakdown_json,
    COALESCE(sa.missing_data, '{}'::text[])::text[] AS missing_data,
    COALESCE(sa.serp_snapshot_json, '[]'::jsonb)::jsonb AS serp_snapshot_json,
    COALESCE(sa.official_source_url, '')::text AS official_source_url,
    COALESCE(sa.serp_cost_usd, 0)::double precision AS serp_cost_usd,
    sa.analyzed_at
FROM topics t
JOIN clusters c ON c.id = t.cluster_id
LEFT JOIN raw_items r ON r.id = t.primary_raw_item_id
LEFT JOIN sources src ON src.id = r.source_id
LEFT JOIN seo_analyses sa ON sa.topic_id = t.id
WHERE t.site_id = $1
ORDER BY COALESCE(sa.total_score, -1) DESC, t.created_at DESC;

-- name: ListActiveTopicSERPsBySite :many
SELECT t.id, t.canonical_query_vi, t.normalized_query_key, sa.serp_snapshot_json
FROM topics t
LEFT JOIN seo_analyses sa ON sa.topic_id = t.id
WHERE t.site_id = $1
  AND t.id != $2
  AND t.status NOT IN ('rejected', 'merged');

-- name: UpdateTopicEditable :one
UPDATE topics
SET cluster_id = $2,
    canonical_query_vi = $3,
    normalized_query_key = $4,
    search_intent = $5,
    monetization_note = $6,
    monetization_override_score = $7,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: UpdateTopicStatus :one
UPDATE topics
SET status = $2,
    reject_reason = $3,
    approved_by = $4,
    approved_at = $5,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: MergeTopicInto :one
UPDATE topics
SET status = 'merged',
    merged_into_topic_id = $2,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: UpsertSEOAnalysis :one
INSERT INTO seo_analyses (
    topic_id, gates_passed, gates_json, total_score, confidence,
    routing_bucket, breakdown_json, missing_data, serp_snapshot_json,
    official_source_url, serp_cost_usd
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
ON CONFLICT (topic_id) DO UPDATE
SET gates_passed = EXCLUDED.gates_passed,
    gates_json = EXCLUDED.gates_json,
    total_score = EXCLUDED.total_score,
    confidence = EXCLUDED.confidence,
    routing_bucket = EXCLUDED.routing_bucket,
    breakdown_json = EXCLUDED.breakdown_json,
    missing_data = EXCLUDED.missing_data,
    serp_snapshot_json = EXCLUDED.serp_snapshot_json,
    official_source_url = EXCLUDED.official_source_url,
    serp_cost_usd = EXCLUDED.serp_cost_usd,
    analyzed_at = now()
RETURNING *;

-- name: GetSEOAnalysisByTopicID :one
SELECT *
FROM seo_analyses
WHERE topic_id = $1;

-- name: GetValidSERPCache :one
SELECT *
FROM serp_cache
WHERE site_id = $1
  AND canonical_query = $2
  AND location_code = $3
  AND language_code = $4
  AND expires_at > now();

-- name: UpsertSERPCache :one
INSERT INTO serp_cache (
    site_id, canonical_query, location_code, language_code,
    results_json, has_ai_overview, monthly_volume,
    in_autocomplete, in_paa, provider, expires_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
ON CONFLICT (site_id, canonical_query, location_code, language_code) DO UPDATE
SET results_json = EXCLUDED.results_json,
    has_ai_overview = EXCLUDED.has_ai_overview,
    monthly_volume = EXCLUDED.monthly_volume,
    in_autocomplete = EXCLUDED.in_autocomplete,
    in_paa = EXCLUDED.in_paa,
    provider = EXCLUDED.provider,
    fetched_at = now(),
    expires_at = EXCLUDED.expires_at
RETURNING *;

-- name: InsertAPISpendLog :one
INSERT INTO api_spend_logs (site_id, category, provider, operation, cost_usd, tokens_in, tokens_out, ref_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: SumDailyAPISpend :one
SELECT COALESCE(SUM(cost_usd), 0)::double precision AS total_usd
FROM api_spend_logs
WHERE site_id = $1
  AND category = $2
  AND created_at >= date_trunc('day', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC';

-- name: CountPipelineFunnel :one
SELECT
    (SELECT COUNT(*) FROM raw_items r WHERE r.site_id = sqlc.arg(site_id))::bigint AS collected_count,
    (SELECT COUNT(*) FROM topics t WHERE t.site_id = sqlc.arg(site_id) AND (t.status = 'analyzed' OR EXISTS (SELECT 1 FROM seo_analyses sa WHERE sa.topic_id = t.id)))::bigint AS analyzed_count,
    (SELECT COUNT(*) FROM topics t WHERE t.site_id = sqlc.arg(site_id) AND t.status = 'approved')::bigint AS approved_count,
    (SELECT COUNT(*) FROM topics t WHERE t.site_id = sqlc.arg(site_id) AND t.status = 'rejected')::bigint AS rejected_count;

-- name: PurgeExpiredRawExcerpts :execrows
UPDATE raw_items
SET excerpt_sanitized = ''
WHERE expires_at IS NOT NULL
  AND expires_at <= now()
  AND excerpt_sanitized != '';
