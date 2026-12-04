-- name: EnsurePromptVersion :one
INSERT INTO prompt_versions (site_id, stage, version, model_provider, model_name, system_prompt, is_active)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (site_id, stage, version) DO NOTHING
RETURNING *;

-- name: ListPromptVersionsBySite :many
SELECT *
FROM prompt_versions
WHERE site_id = $1
ORDER BY stage ASC, version DESC;

-- name: GetActivePromptVersion :one
SELECT *
FROM prompt_versions
WHERE site_id = $1 AND stage = $2 AND is_active = true
ORDER BY version DESC
LIMIT 1;

-- name: DeactivatePromptsForStage :exec
UPDATE prompt_versions
SET is_active = false
WHERE site_id = $1 AND stage = $2 AND is_active = true;

-- name: NextPromptVersionNumber :one
SELECT COALESCE(MAX(version), 0)::integer + 1 AS next_version
FROM prompt_versions
WHERE site_id = $1 AND stage = $2;

-- name: CreatePromptVersion :one
INSERT INTO prompt_versions (site_id, stage, version, model_provider, model_name, system_prompt, is_active)
VALUES ($1, $2, $3, $4, $5, $6, true)
RETURNING *;

-- name: UpsertResearchReport :one
INSERT INTO research_reports (
    site_id, topic_id, prompt_version_id, status, summary,
    sources_json, claims_json, conflicts_json, cost_usd, tokens_in, tokens_out
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
ON CONFLICT (topic_id) DO UPDATE
SET prompt_version_id = EXCLUDED.prompt_version_id,
    status = EXCLUDED.status,
    summary = EXCLUDED.summary,
    sources_json = EXCLUDED.sources_json,
    claims_json = EXCLUDED.claims_json,
    conflicts_json = EXCLUDED.conflicts_json,
    cost_usd = EXCLUDED.cost_usd,
    tokens_in = EXCLUDED.tokens_in,
    tokens_out = EXCLUDED.tokens_out,
    updated_at = now()
RETURNING *;

-- name: GetResearchReportByTopicID :one
SELECT *
FROM research_reports
WHERE topic_id = $1;

-- name: ListResearchReportsBySite :many
SELECT
    rr.*,
    t.canonical_query_vi,
    t.status AS topic_status,
    c.name AS cluster_name,
    c.slug AS cluster_slug
FROM research_reports rr
JOIN topics t ON t.id = rr.topic_id
JOIN clusters c ON c.id = t.cluster_id
WHERE rr.site_id = $1
ORDER BY rr.updated_at DESC;

-- name: UpsertArticle :one
INSERT INTO articles (
    site_id, cluster_id, topic_id, research_report_id, slug, title,
    meta_title, meta_description, direct_answer, scope_limitations,
    body_markdown, faq_json, references_json, affiliate_tools_json,
    internal_links_json, tags, status, revision_count
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)
ON CONFLICT (topic_id) DO UPDATE
SET title = EXCLUDED.title,
    meta_title = EXCLUDED.meta_title,
    meta_description = EXCLUDED.meta_description,
    direct_answer = EXCLUDED.direct_answer,
    scope_limitations = EXCLUDED.scope_limitations,
    body_markdown = EXCLUDED.body_markdown,
    faq_json = EXCLUDED.faq_json,
    references_json = EXCLUDED.references_json,
    affiliate_tools_json = EXCLUDED.affiliate_tools_json,
    internal_links_json = EXCLUDED.internal_links_json,
    tags = EXCLUDED.tags,
    status = EXCLUDED.status,
    revision_count = EXCLUDED.revision_count,
    updated_at = now()
RETURNING *;

-- name: GetArticleByID :one
SELECT *
FROM articles
WHERE id = $1;

-- name: GetArticleByTopicID :one
SELECT *
FROM articles
WHERE topic_id = $1;

-- name: ListArticlesBySite :many
SELECT
    a.*,
    c.slug AS cluster_slug,
    c.name AS cluster_name,
    t.canonical_query_vi,
    COALESCE(u.display_name, '') AS reviewer_name
FROM articles a
JOIN clusters c ON c.id = a.cluster_id
JOIN topics t ON t.id = a.topic_id
LEFT JOIN admin_users u ON u.id = a.reviewer_id
WHERE a.site_id = $1
ORDER BY a.updated_at DESC;

-- name: UpdateArticleContent :one
UPDATE articles
SET slug = $2,
    title = $3,
    meta_title = $4,
    meta_description = $5,
    direct_answer = $6,
    scope_limitations = $7,
    body_markdown = $8,
    faq_json = $9,
    references_json = $10,
    affiliate_tools_json = $11,
    tags = $12,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: UpdateArticleQAState :one
UPDATE articles
SET status = $2,
    revision_count = $3,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: ApproveArticleHumanReview :one
UPDATE articles
SET status = 'ready_to_publish',
    human_checklist_json = $2,
    reviewer_id = $3,
    reviewer_minutes = $4,
    reviewed_at = now(),
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: InsertQAReview :one
INSERT INTO qa_reviews (
    article_id, revision_number, reviewer_type, passed, quality_score,
    deterministic_checks_json, findings_json, revision_request
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: ListQAReviewsByArticle :many
SELECT *
FROM qa_reviews
WHERE article_id = $1
ORDER BY created_at DESC;
