-- name: ListMerchantsByUser :many
SELECT id, user_id, name, icon, created_at
FROM shops
WHERE user_id = ANY(sqlc.arg('owner_ids')::text[])
ORDER BY lower(name) ASC;

-- name: GetMerchantUserID :one
SELECT user_id FROM shops WHERE id = $1;

-- name: GetMerchantByID :one
SELECT id, user_id, name, icon, created_at
FROM shops
WHERE id = sqlc.arg('id') AND user_id = ANY(sqlc.arg('owner_ids')::text[]);

-- name: GetMerchantByName :one
SELECT id, user_id, name, icon, created_at
FROM shops
WHERE user_id = sqlc.arg('user_id') AND lower(name) = lower(sqlc.arg('name'));

-- name: InsertMerchant :exec
INSERT INTO shops (id, user_id, name, icon, created_at)
VALUES ($1, $2, $3, $4, $5);

-- name: UpdateMerchant :execrows
UPDATE shops
SET name = $1, icon = $2
WHERE id = $3 AND user_id = $4;

-- name: DeleteMerchant :execrows
DELETE FROM shops
WHERE id = $1 AND user_id = $2;

-- name: ListShopAliasesByUser :many
SELECT id, user_id, shop_id, name, created_at
FROM shop_aliases
WHERE user_id = ANY(sqlc.arg('owner_ids')::text[])
ORDER BY lower(name) ASC, id ASC;

-- name: InsertMerchantAlias :exec
INSERT INTO shop_aliases (id, user_id, shop_id, name, created_at)
VALUES ($1, $2, $3, $4, $5);

-- name: DeleteShopAliasesByMerchant :exec
DELETE FROM shop_aliases
WHERE shop_id = $1 AND user_id = $2;

-- name: ReassignTransactionsMerchant :exec
UPDATE transactions
SET shop_id = sqlc.arg('target_id')
WHERE user_id = sqlc.arg('user_id') AND shop_id = sqlc.arg('source_id');

-- name: ReassignTemplateMerchant :exec
UPDATE transaction_templates
SET shop_id = sqlc.arg('target_id')
WHERE user_id = sqlc.arg('user_id') AND shop_id = sqlc.arg('source_id');
