-- name: InsertMediaAsset :one
INSERT INTO media_assets (
    site_id,
    article_id,
    storage_backend,
    object_key,
    public_url,
    mime_type,
    byte_size,
    width,
    height,
    alt_text,
    caption,
    uploaded_by
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
RETURNING *;

-- name: GetMediaAssetByID :one
SELECT *
FROM media_assets
WHERE id = $1;

-- name: ListMediaAssetsBySite :many
SELECT *
FROM media_assets
WHERE site_id = $1
ORDER BY created_at DESC
LIMIT 100;

-- name: ListMediaAssetsByArticle :many
SELECT *
FROM media_assets
WHERE site_id = $1
  AND article_id = $2
ORDER BY created_at DESC
LIMIT 100;

-- name: DeleteMediaAsset :exec
DELETE FROM media_assets
WHERE id = $1;
