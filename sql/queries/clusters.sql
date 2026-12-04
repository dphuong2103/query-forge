-- name: ListClustersBySite :many
SELECT *
FROM clusters
WHERE site_id = $1
ORDER BY created_at ASC;

-- name: ListPublicActiveHubsBySite :many
SELECT *
FROM clusters
WHERE site_id = $1
  AND status != 'killed'
  AND published_article_count >= GREATEST(min_published_articles, sqlc.arg(site_min_articles)::integer)
ORDER BY published_article_count DESC, created_at ASC;

-- name: GetClusterByID :one
SELECT *
FROM clusters
WHERE id = $1;

-- name: CreateCluster :one
INSERT INTO clusters (site_id, slug, name, description, status, incumbent_domains, min_published_articles)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: EnsureCluster :one
INSERT INTO clusters (site_id, slug, name, description, status, incumbent_domains, min_published_articles)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (site_id, slug) DO NOTHING
RETURNING *;

-- name: UpdateCluster :one
UPDATE clusters
SET name = $2,
    description = $3,
    status = $4,
    incumbent_domains = $5,
    min_published_articles = $6,
    updated_at = now()
WHERE id = $1
RETURNING *;
