-- name: GetAdminUserByEmail :one
SELECT *
FROM admin_users
WHERE email = $1;

-- name: GetAdminUserByID :one
SELECT *
FROM admin_users
WHERE id = $1;

-- name: UpsertAdminUser :one
INSERT INTO admin_users (email, display_name, role, password_hash, is_active)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (email) DO UPDATE
SET display_name = EXCLUDED.display_name,
    updated_at = now()
RETURNING *;

-- name: CreateAdminSession :one
INSERT INTO admin_sessions (admin_user_id, token_hash, expires_at, ip_address, user_agent)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: GetActiveSessionWithUser :one
SELECT
    s.id AS session_id,
    s.admin_user_id,
    s.expires_at,
    u.email,
    u.display_name,
    u.role,
    u.is_active
FROM admin_sessions s
JOIN admin_users u ON u.id = s.admin_user_id
WHERE s.token_hash = $1
  AND s.revoked_at IS NULL
  AND s.expires_at > now()
  AND u.is_active = true;

-- name: RevokeAdminSessionByTokenHash :exec
UPDATE admin_sessions
SET revoked_at = now()
WHERE token_hash = $1
  AND revoked_at IS NULL;
