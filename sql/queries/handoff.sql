-- name: CreateHandoffJob :one
INSERT INTO llm_handoff_jobs (
    id, site_id, step, status, item_count, prompt_pack_markdown,
    expected_format, allowed_source_urls, context_json, created_by
)
VALUES ($1, $2, $3, 'pending', $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: InsertHandoffJobItem :exec
INSERT INTO llm_handoff_job_items (job_id, entity_type, entity_id, item_order)
VALUES ($1, $2, $3, $4)
ON CONFLICT (job_id, entity_type, entity_id) DO NOTHING;

-- name: GetHandoffJobByID :one
SELECT *
FROM llm_handoff_jobs
WHERE id = $1;

-- name: ListHandoffJobItems :many
SELECT *
FROM llm_handoff_job_items
WHERE job_id = $1
ORDER BY item_order ASC;

-- name: ListHandoffJobsBySite :many
SELECT *
FROM llm_handoff_jobs
WHERE site_id = $1
  AND ($2::text = '' OR step = $2::text)
  AND ($3::text = '' OR status = $3::text)
ORDER BY (status = 'pending') DESC, created_at DESC
LIMIT 100;

-- name: CountPendingHandoffJobsByStep :many
SELECT step, COUNT(*)::bigint AS pending_count
FROM llm_handoff_jobs
WHERE site_id = $1 AND status = 'pending'
GROUP BY step;

-- name: MarkHandoffJobImported :one
UPDATE llm_handoff_jobs
SET status = 'imported',
    pasted_output = $2,
    validation_errors_json = '[]'::jsonb,
    imported_by = $3,
    imported_at = now(),
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: RecordHandoffValidationFailure :one
UPDATE llm_handoff_jobs
SET pasted_output = $2,
    validation_errors_json = $3,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: CancelHandoffJob :one
UPDATE llm_handoff_jobs
SET status = 'cancelled',
    updated_at = now()
WHERE id = $1
RETURNING *;
