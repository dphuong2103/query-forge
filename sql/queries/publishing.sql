-- name: GetPublishEventByKey :one
SELECT *
FROM publish_events
WHERE idempotency_key = $1;

-- name: InsertPublishEvent :one
INSERT INTO publish_events (site_id, article_id, idempotency_key, action, is_initial_publish)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: CountTodayInitialPublishes :one
SELECT COUNT(*)::bigint AS count
FROM publish_events
WHERE site_id = $1
  AND action = 'publish'
  AND is_initial_publish = true
  AND created_at >= date_trunc('day', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC';

-- name: NextArticleVersionNumber :one
SELECT COALESCE(MAX(version_number), 0)::integer + 1 AS next_version
FROM article_versions
WHERE article_id = $1;

-- name: InsertArticleVersion :one
INSERT INTO article_versions (
    article_id, version_number, slug, title, meta_title, meta_description,
    direct_answer, scope_limitations, body_markdown, faq_json, references_json,
    affiliate_tools_json, change_note, published_by
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
RETURNING *;

-- name: ListArticleVersions :many
SELECT
    av.*,
    COALESCE(u.display_name, 'Ban biên tập') AS publisher_name
FROM article_versions av
LEFT JOIN admin_users u ON u.id = av.published_by
WHERE av.article_id = $1
ORDER BY av.version_number DESC;

-- name: MarkArticlePublished :one
UPDATE articles
SET status = 'published',
    published_at = COALESCE(published_at, now()),
    scheduled_for = NULL,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: MarkArticleScheduled :one
UPDATE articles
SET status = 'scheduled',
    scheduled_for = $2,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: MarkArticleUnpublished :one
UPDATE articles
SET status = 'ready_to_publish',
    scheduled_for = NULL,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: RecountClusterPublishedArticles :exec
UPDATE clusters
SET published_article_count = (
    SELECT COUNT(*)::integer
    FROM articles a
    WHERE a.cluster_id = clusters.id AND a.status = 'published'
),
updated_at = now()
WHERE clusters.id = $1;

-- name: ListPublishedArticlesBySite :many
SELECT
    a.id,
    a.slug,
    a.title,
    a.meta_description,
    a.direct_answer,
    a.author_name,
    a.published_at,
    a.updated_at,
    c.slug AS cluster_slug,
    c.name AS cluster_name,
    COALESCE(u.display_name, 'Ban biên tập Hỏi Đúng Chỗ') AS reviewer_name
FROM articles a
JOIN clusters c ON c.id = a.cluster_id
LEFT JOIN admin_users u ON u.id = a.reviewer_id
WHERE a.site_id = $1
  AND a.status = 'published'
  AND (sqlc.arg(cluster_slug)::text = '' OR c.slug = sqlc.arg(cluster_slug)::text)
  AND (
    sqlc.arg(search_query)::text = ''
    OR a.title ILIKE '%' || sqlc.arg(search_query)::text || '%'
    OR a.direct_answer ILIKE '%' || sqlc.arg(search_query)::text || '%'
  )
ORDER BY a.published_at DESC NULLS LAST, a.updated_at DESC
LIMIT 50;

-- name: ListPublishedArticlesByClusterPaginated :many
SELECT
    a.id,
    a.slug,
    a.title,
    a.meta_description,
    a.direct_answer,
    a.author_name,
    a.published_at,
    a.updated_at,
    c.slug AS cluster_slug,
    c.name AS cluster_name,
    COALESCE(u.display_name, 'Ban biên tập Hỏi Đúng Chỗ') AS reviewer_name
FROM articles a
JOIN clusters c ON c.id = a.cluster_id
LEFT JOIN admin_users u ON u.id = a.reviewer_id
WHERE a.site_id = $1
  AND a.status = 'published'
  AND c.slug = $2
ORDER BY a.published_at DESC NULLS LAST, a.updated_at DESC
LIMIT $3 OFFSET $4;

-- name: CountPublishedArticlesByCluster :one
SELECT COUNT(*)::bigint AS total
FROM articles a
JOIN clusters c ON c.id = a.cluster_id
WHERE a.site_id = $1
  AND a.status = 'published'
  AND c.slug = $2;

-- name: GetPublishedArticleBySlug :one
SELECT
    a.*,
    c.slug AS cluster_slug,
    c.name AS cluster_name,
    COALESCE(u.display_name, 'Ban biên tập Hỏi Đúng Chỗ') AS reviewer_name
FROM articles a
JOIN clusters c ON c.id = a.cluster_id
LEFT JOIN admin_users u ON u.id = a.reviewer_id
WHERE a.site_id = $1
  AND c.slug = $2
  AND a.slug = $3
  AND a.status = 'published';

-- name: GetClusterBySiteAndSlug :one
SELECT *
FROM clusters
WHERE site_id = $1 AND slug = $2;

-- name: InsertErrorReport :one
INSERT INTO error_reports (site_id, article_id, reporter_note)
VALUES ($1, $2, $3)
RETURNING *;

-- name: ListScheduledArticlesBySite :many
SELECT
    a.id, a.slug, a.title, a.status, a.scheduled_for, a.published_at,
    c.slug AS cluster_slug, c.name AS cluster_name
FROM articles a
JOIN clusters c ON c.id = a.cluster_id
WHERE a.site_id = $1
  AND a.status IN ('ready_to_publish', 'scheduled', 'published')
ORDER BY COALESCE(a.scheduled_for, a.published_at, a.updated_at) DESC;

-- name: ListDueScheduledArticles :many
SELECT id, site_id, cluster_id, reviewer_id
FROM articles
WHERE status = 'scheduled'
  AND scheduled_for IS NOT NULL
  AND scheduled_for <= now()
ORDER BY scheduled_for ASC
LIMIT 20;

-- name: ListPublishedArticlesByTag :many
SELECT
    a.id,
    a.slug,
    a.title,
    a.direct_answer,
    a.published_at,
    a.updated_at,
    c.slug AS cluster_slug,
    c.name AS cluster_name
FROM articles a
JOIN clusters c ON c.id = a.cluster_id
WHERE a.site_id = $1
  AND a.status = 'published'
  AND sqlc.arg(tag)::text = ANY(a.tags)
ORDER BY a.published_at DESC NULLS LAST, a.updated_at DESC
LIMIT 50;

-- name: ListErrorReportsBySite :many
SELECT
    er.*,
    a.title AS article_title,
    a.slug AS article_slug,
    c.slug AS cluster_slug
FROM error_reports er
JOIN articles a ON a.id = er.article_id
JOIN clusters c ON c.id = a.cluster_id
WHERE er.site_id = $1
ORDER BY (er.status = 'open') DESC, er.created_at DESC
LIMIT 50;

-- name: UpdateErrorReportStatus :one
UPDATE error_reports
SET status = $2
WHERE id = $1
RETURNING *;
