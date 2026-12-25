-- name: ListCategoryRulesByUser :many
SELECT
    id, user_id, kind, pattern,
    category_id, subcategory_id, default_wallet_id,
    priority, created_at, updated_at
FROM category_rules
WHERE user_id = ANY(sqlc.arg('owner_ids')::text[])
ORDER BY priority ASC, id ASC;

-- name: ListCategoryRulesByUserAndKind :many
SELECT
    id, user_id, kind, pattern,
    category_id, subcategory_id, default_wallet_id,
    priority, created_at, updated_at
FROM category_rules
WHERE kind = sqlc.arg('kind') AND user_id = ANY(sqlc.arg('owner_ids')::text[])
ORDER BY priority ASC, id ASC;

-- name: GetCategoryRuleByID :one
SELECT
    id, user_id, kind, pattern,
    category_id, subcategory_id, default_wallet_id,
    priority, created_at, updated_at
FROM category_rules
WHERE id = sqlc.arg('id') AND user_id = ANY(sqlc.arg('owner_ids')::text[]);

-- name: CountCategoryRulesByUser :one
SELECT COUNT(*) FROM category_rules WHERE user_id = $1;

-- name: MaxCategoryRulePriority :one
SELECT COALESCE(MAX(priority), 0)
FROM category_rules
WHERE user_id = $1;

-- name: InsertCategoryRule :exec
INSERT INTO category_rules (
    id, user_id, kind, pattern,
    category_id, subcategory_id, default_wallet_id,
    priority, created_at, updated_at
) VALUES (
    $1, $2, $3, $4,
    $5, $6, $7,
    $8, $9, $10
);

-- name: UpdateCategoryRule :execrows
UPDATE category_rules
SET kind = $1,
    pattern = $2,
    category_id = $3,
    subcategory_id = $4,
    default_wallet_id = $5,
    updated_at = $6
WHERE id = $7 AND user_id = $8;

-- name: UpdateCategoryRulePriority :exec
UPDATE category_rules
SET priority = $1, updated_at = $2
WHERE id = $3 AND user_id = $4;

-- name: DeleteCategoryRule :execrows
DELETE FROM category_rules
WHERE id = $1 AND user_id = $2;
