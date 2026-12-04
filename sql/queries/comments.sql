-- name: InsertArticleComment :one
INSERT INTO article_comments (
    site_id,
    article_id,
    parent_id,
    comment_type,
    is_editorial_reply,
    author_name,
    author_email,
    body,
    status,
    updated_article,
    linked_topic_id,
    linked_error_report_id,
    ip_hash
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
RETURNING *;

-- name: CountRecentCommentsByIPHash :one
SELECT COUNT(*)::bigint AS count
FROM article_comments
WHERE ip_hash = $1
  AND is_editorial_reply = false
  AND created_at >= now() - interval '10 minutes';

-- name: ListApprovedCommentsByArticle :many
SELECT
    id,
    article_id,
    parent_id,
    comment_type,
    is_editorial_reply,
    author_name,
    body,
    updated_article,
    created_at
FROM article_comments
WHERE article_id = $1
  AND status = 'approved'
ORDER BY created_at ASC;

-- name: ListCommentsForAdmin :many
SELECT
    c.id,
    c.site_id,
    c.article_id,
    c.parent_id,
    c.comment_type,
    c.is_editorial_reply,
    c.author_name,
    c.author_email,
    c.body,
    c.status,
    c.updated_article,
    c.linked_topic_id,
    c.linked_error_report_id,
    c.created_at,
    c.updated_at,
    a.title AS article_title,
    a.slug AS article_slug,
    cl.slug AS cluster_slug,
    cl.name AS cluster_name,
    COALESCE(t.status, '') AS linked_topic_status,
    COALESCE(er.status, '') AS linked_error_report_status
FROM article_comments c
JOIN articles a ON a.id = c.article_id
JOIN clusters cl ON cl.id = a.cluster_id
LEFT JOIN topics t ON t.id = c.linked_topic_id
LEFT JOIN error_reports er ON er.id = c.linked_error_report_id
WHERE c.site_id = $1
  AND c.is_editorial_reply = false
  AND (sqlc.arg(status_filter)::text = '' OR c.status = sqlc.arg(status_filter)::text)
  AND (sqlc.arg(type_filter)::text = '' OR c.comment_type = sqlc.arg(type_filter)::text)
ORDER BY (c.status = 'pending') DESC, c.created_at DESC
LIMIT 100;

-- name: ListEditorialRepliesForSite :many
SELECT
    id,
    article_id,
    parent_id,
    author_name,
    body,
    created_at
FROM article_comments
WHERE site_id = $1
  AND is_editorial_reply = true
  AND parent_id IS NOT NULL
ORDER BY created_at ASC;

-- name: GetArticleCommentByID :one
SELECT *
FROM article_comments
WHERE id = $1;

-- name: UpdateArticleCommentModeration :one
UPDATE article_comments
SET status = $2,
    updated_article = $3,
    updated_at = now()
WHERE id = $1
RETURNING *;
