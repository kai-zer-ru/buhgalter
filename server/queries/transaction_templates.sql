-- name: ListTransactionTemplatesByUser :many
SELECT
    id, user_id, name, type,
    wallet_id, to_wallet_id, category_id, subcategory_id,
    amount, description, shop_id, icon, sort_order,
    created_at, updated_at
FROM transaction_templates
WHERE user_id = ANY(sqlc.arg('owner_ids')::text[])
ORDER BY sort_order ASC, name ASC;

-- name: GetTransactionTemplateByID :one
SELECT
    id, user_id, name, type,
    wallet_id, to_wallet_id, category_id, subcategory_id,
    amount, description, shop_id, icon, sort_order,
    created_at, updated_at
FROM transaction_templates
WHERE id = sqlc.arg('id') AND user_id = ANY(sqlc.arg('owner_ids')::text[]);

-- name: CountTransactionTemplatesByUser :one
SELECT COUNT(*) FROM transaction_templates WHERE user_id = $1;

-- name: MaxTransactionTemplateSortOrder :one
SELECT COALESCE(MAX(sort_order), 0)
FROM transaction_templates
WHERE user_id = $1;

-- name: InsertTransactionTemplate :exec
INSERT INTO transaction_templates (
    id, user_id, name, type,
    wallet_id, to_wallet_id, category_id, subcategory_id,
    amount, description, shop_id, icon, sort_order,
    created_at, updated_at
) VALUES (
    $1, $2, $3, $4,
    $5, $6, $7, $8,
    $9, $10, $11, $12, $13,
    $14, $15
);

-- name: UpdateTransactionTemplate :execrows
UPDATE transaction_templates
SET name = $1,
    type = $2,
    wallet_id = $3,
    to_wallet_id = $4,
    category_id = $5,
    subcategory_id = $6,
    amount = $7,
    description = $8,
    shop_id = $9,
    icon = $10,
    updated_at = $11
WHERE id = $12 AND user_id = $13;

-- name: UpdateTransactionTemplateSortOrder :exec
UPDATE transaction_templates
SET sort_order = $1, updated_at = $2
WHERE id = $3 AND user_id = $4;

-- name: DeleteTransactionTemplate :execrows
DELETE FROM transaction_templates
WHERE id = $1 AND user_id = $2;

-- name: ListTagsByTemplateID :many
SELECT tg.id, tg.user_id, tg.name, tg.created_at
FROM transaction_template_tags tt
JOIN tags tg ON tg.id = tt.tag_id
WHERE tt.template_id = $1
ORDER BY lower(tg.name) ASC;

-- name: ListTagsForTemplates :many
SELECT tt.template_id, tg.id AS tag_id, tg.name AS tag_name
FROM transaction_template_tags tt
JOIN tags tg ON tg.id = tt.tag_id
WHERE tt.template_id = ANY(sqlc.arg('template_ids')::text[])
ORDER BY lower(tg.name) ASC;

-- name: DeleteTransactionTemplateTags :exec
DELETE FROM transaction_template_tags WHERE template_id = $1;

-- name: InsertTransactionTemplateTag :exec
INSERT INTO transaction_template_tags (template_id, tag_id)
VALUES ($1, $2);
