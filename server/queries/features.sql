-- name: ListFeatures :many
SELECT key, enabled, updated_at FROM features;

-- name: GetFeatureFlag :one
SELECT key, enabled, updated_at FROM features WHERE key = $1;

-- name: UpsertFeatureFlag :exec
INSERT INTO features (key, enabled, updated_at)
VALUES ($1, $2, utc_now_text())
ON CONFLICT(key) DO UPDATE SET
    enabled = excluded.enabled,
    updated_at = excluded.updated_at;
