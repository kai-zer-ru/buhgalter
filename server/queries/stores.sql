-- name: ListStoresByUser :many
SELECT id, user_id, name, created_at
FROM stores
WHERE user_id = ANY(sqlc.arg('owner_ids')::text[])
ORDER BY lower(name) ASC;

-- name: GetStoreByNormalizedName :one
SELECT id, user_id, name, name_normalized, created_at
FROM stores
WHERE user_id = $1 AND name_normalized = $2;

-- name: InsertStore :exec
INSERT INTO stores (id, user_id, name, name_normalized, created_at)
VALUES ($1, $2, $3, $4, $5);

-- name: GetStoreUserID :one
SELECT user_id FROM stores WHERE id = $1;

-- name: GetStoreByID :one
SELECT id, user_id, name, name_normalized, created_at
FROM stores
WHERE id = sqlc.arg('id') AND user_id = ANY(sqlc.arg('owner_ids')::text[]);
