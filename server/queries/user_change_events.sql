-- name: ListUserChangeEventsAfter :many
SELECT id, user_id, entity_type, entity_id, action, occurred_at
FROM user_change_events
WHERE id > sqlc.arg('after_id')
  AND (sqlc.arg('since') = '' OR occurred_at >= sqlc.arg('since'))
  AND user_id = ANY(sqlc.arg('owner_ids')::text[])
ORDER BY id ASC
LIMIT sqlc.arg('limit');

-- name: MaxUserChangeEventID :one
SELECT COALESCE(MAX(id), 0)
FROM user_change_events
WHERE user_id = ANY(sqlc.arg('owner_ids')::text[]);
