-- name: ListTagsByUser :many
SELECT id, user_id, name, created_at
FROM tags
WHERE (sqlc.arg('q') = '' OR name LIKE '%' || sqlc.arg('q') || '%')
  AND user_id = ANY(sqlc.arg('owner_ids')::text[])
ORDER BY lower(name) ASC;

-- name: GetTagUserID :one
SELECT user_id FROM tags WHERE id = $1;

-- name: GetTagByID :one
SELECT id, user_id, name, created_at
FROM tags
WHERE id = sqlc.arg('id') AND user_id = ANY(sqlc.arg('owner_ids')::text[]);

-- name: GetTagByName :one
SELECT id, user_id, name, created_at
FROM tags
WHERE user_id = sqlc.arg('user_id') AND lower(name) = lower(sqlc.arg('name'));

-- name: InsertTag :exec
INSERT INTO tags (id, user_id, name, created_at)
VALUES ($1, $2, $3, $4);

-- name: UpdateTagName :execrows
UPDATE tags
SET name = $1
WHERE id = $2 AND user_id = $3;

-- name: DeleteTag :execrows
DELETE FROM tags
WHERE id = $1 AND user_id = $2;

-- name: ListTagsByTransactionID :many
SELECT tg.id, tg.user_id, tg.name, tg.created_at
FROM transaction_tags tt
JOIN tags tg ON tg.id = tt.tag_id
WHERE tt.transaction_id = $1
ORDER BY lower(tg.name) ASC;

-- name: ListTagsForTransactions :many
SELECT tt.transaction_id, tg.id AS tag_id, tg.name AS tag_name
FROM transaction_tags tt
JOIN tags tg ON tg.id = tt.tag_id
WHERE tt.transaction_id = ANY(sqlc.arg('transaction_ids')::text[])
ORDER BY lower(tg.name) ASC;

-- name: DeleteTransactionTags :exec
DELETE FROM transaction_tags WHERE transaction_id = $1;

-- name: InsertTransactionTag :exec
INSERT INTO transaction_tags (transaction_id, tag_id)
VALUES ($1, $2);
