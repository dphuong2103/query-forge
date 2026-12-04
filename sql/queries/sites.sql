-- name: ListSitesWithSettings :many
SELECT
    s.id,
    s.slug,
    s.name,
    s.domain,
    s.language,
    s.country_code,
    s.umbrella_description,
    s.is_active,
    s.created_at,
    s.updated_at,
    ss.auto_publish,
    ss.daily_publish_cap,
    ss.target_daily_cadence_min,
    ss.target_daily_cadence_max,
    ss.hub_min_published_articles,
    ss.daily_ai_budget_usd,
    ss.daily_serp_budget_usd,
    ss.per_job_ai_budget_usd,
    ss.llm_step_modes_json,
    ss.updated_at AS settings_updated_at
FROM sites s
JOIN site_settings ss ON ss.site_id = s.id
ORDER BY s.created_at ASC;

-- name: GetSiteBySlug :one
SELECT
    s.id,
    s.slug,
    s.name,
    s.domain,
    s.language,
    s.country_code,
    s.umbrella_description,
    s.is_active,
    s.created_at,
    s.updated_at,
    ss.auto_publish,
    ss.daily_publish_cap,
    ss.target_daily_cadence_min,
    ss.target_daily_cadence_max,
    ss.hub_min_published_articles,
    ss.daily_ai_budget_usd,
    ss.daily_serp_budget_usd,
    ss.per_job_ai_budget_usd,
    ss.llm_step_modes_json,
    ss.updated_at AS settings_updated_at
FROM sites s
JOIN site_settings ss ON ss.site_id = s.id
WHERE s.slug = $1;

-- name: GetSiteByID :one
SELECT
    s.id,
    s.slug,
    s.name,
    s.domain,
    s.language,
    s.country_code,
    s.umbrella_description,
    s.is_active,
    s.created_at,
    s.updated_at,
    ss.auto_publish,
    ss.daily_publish_cap,
    ss.target_daily_cadence_min,
    ss.target_daily_cadence_max,
    ss.hub_min_published_articles,
    ss.daily_ai_budget_usd,
    ss.daily_serp_budget_usd,
    ss.per_job_ai_budget_usd,
    ss.llm_step_modes_json,
    ss.updated_at AS settings_updated_at
FROM sites s
JOIN site_settings ss ON ss.site_id = s.id
WHERE s.id = $1;

-- name: UpsertSite :one
INSERT INTO sites (slug, name, domain, language, country_code, umbrella_description, is_active)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (slug) DO UPDATE
SET name = EXCLUDED.name,
    umbrella_description = EXCLUDED.umbrella_description,
    updated_at = now()
RETURNING *;

-- name: EnsureSiteSettings :one
INSERT INTO site_settings (
    site_id,
    auto_publish,
    daily_publish_cap,
    target_daily_cadence_min,
    target_daily_cadence_max,
    hub_min_published_articles,
    daily_ai_budget_usd,
    daily_serp_budget_usd,
    per_job_ai_budget_usd
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
ON CONFLICT (site_id) DO NOTHING
RETURNING *;

-- name: UpdateSiteSettings :one
UPDATE site_settings
SET auto_publish = $2,
    daily_publish_cap = $3,
    target_daily_cadence_min = $4,
    target_daily_cadence_max = $5,
    hub_min_published_articles = $6,
    daily_ai_budget_usd = $7,
    daily_serp_budget_usd = $8,
    per_job_ai_budget_usd = $9,
    llm_step_modes_json = $10,
    updated_at = now()
WHERE site_id = $1
RETURNING *;
