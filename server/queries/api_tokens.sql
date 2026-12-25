-- name: GetAPITokenByHash :one
SELECT id, user_id, expires_at FROM api_tokens WHERE token_hash = $1;

-- name: GetAPITokenExpiresAt :one
SELECT expires_at FROM api_tokens WHERE token_hash = $1;

-- name: TouchAPITokenByID :exec
UPDATE api_tokens SET last_used_at = utc_now_text() WHERE id = $1;

-- name: TouchAPITokenByHash :exec
UPDATE api_tokens SET last_used_at = utc_now_text() WHERE token_hash = $1;

-- name: ListAPITokensByUser :many
SELECT id, name, token_prefix, expires_at, last_used_at, created_at
FROM api_tokens WHERE user_id = $1 ORDER BY created_at DESC;

-- name: InsertAPIToken :exec
INSERT INTO api_tokens (id, user_id, name, token_hash, token_prefix, expires_at)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: GetAPITokenCreatedAt :one
SELECT created_at FROM api_tokens WHERE id = $1;

-- name: GetAPITokenMeta :one
SELECT name, token_prefix FROM api_tokens WHERE id = $1 AND user_id = $2;

-- name: DeleteAPIToken :exec
DELETE FROM api_tokens WHERE id = $1 AND user_id = $2;

-- name: DeleteAPITokensByUserID :exec
DELETE FROM api_tokens WHERE user_id = $1;
