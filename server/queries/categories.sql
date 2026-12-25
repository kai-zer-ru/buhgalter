-- name: ListCategoriesByUser :many
SELECT
    c.id,
    c.user_id,
    c.name,
    c.type,
    c.icon,
    c.sort_order,
    c.is_primary,
    c.is_system,
    c.created_at,
    (SELECT COUNT(*) FROM subcategories s WHERE s.category_id = c.id) AS sub_count
FROM categories c
WHERE c.user_id = ANY(sqlc.arg('owner_ids')::text[])
ORDER BY c.is_system ASC, c.sort_order ASC, c.name ASC;

-- name: ListCategoriesByUserAndType :many
SELECT
    c.id,
    c.user_id,
    c.name,
    c.type,
    c.icon,
    c.sort_order,
    c.is_primary,
    c.is_system,
    c.created_at,
    (SELECT COUNT(*) FROM subcategories s WHERE s.category_id = c.id) AS sub_count
FROM categories c
WHERE c.type = sqlc.arg('type') AND c.user_id = ANY(sqlc.arg('owner_ids')::text[])
ORDER BY c.is_system ASC, c.sort_order ASC, c.name ASC;

-- name: GetCategoryUserID :one
SELECT user_id FROM categories WHERE id = $1;

-- name: GetSubcategoryOwner :one
SELECT c.user_id, s.category_id
FROM subcategories s
JOIN categories c ON c.id = s.category_id
WHERE s.id = $1;

-- name: GetCategoryByID :one
SELECT
    c.id,
    c.user_id,
    c.name,
    c.type,
    c.icon,
    c.sort_order,
    c.is_primary,
    c.is_system,
    c.created_at,
    (SELECT COUNT(*) FROM subcategories s WHERE s.category_id = c.id) AS sub_count
FROM categories c
WHERE c.id = sqlc.arg('id') AND c.user_id = ANY(sqlc.arg('owner_ids')::text[]);

-- name: InsertCategory :exec
INSERT INTO categories (id, user_id, name, type, icon, sort_order, is_primary, is_system, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: SetCategorySystem :exec
UPDATE categories SET is_system = $1 WHERE id = $2 AND user_id = $3;

-- name: UpdateSystemCategoryIcon :exec
UPDATE categories SET icon = $1 WHERE id = $2 AND user_id = $3 AND is_system = TRUE;

-- name: UpdateCategory :exec
UPDATE categories
SET name = $1, icon = $2, sort_order = $3
WHERE id = $4 AND user_id = $5;

-- name: UpdateCategorySortOrder :exec
UPDATE categories
SET sort_order = $1
WHERE id = $2 AND user_id = $3;

-- name: ClearPrimaryCategories :exec
UPDATE categories
SET is_primary = FALSE
WHERE user_id = $1 AND type = $2;

-- name: SetCategoryPrimary :exec
UPDATE categories
SET is_primary = TRUE
WHERE id = $1 AND user_id = $2;

-- name: MaxCategorySortOrder :one
SELECT COALESCE(MAX(sort_order), 0)
FROM categories
WHERE user_id = $1 AND type = $2 AND is_system = FALSE;

-- name: CountCategoriesByType :one
SELECT COUNT(*) AS count
FROM categories
WHERE user_id = $1 AND type = $2;

-- name: DeleteCategory :execrows
DELETE FROM categories
WHERE id = $1 AND user_id = $2;

-- name: CountCategoriesByName :one
SELECT COUNT(*) AS count
FROM categories
WHERE user_id = $1 AND name = $2 AND type = $3;

-- name: CountCategoriesByNameExcluding :one
SELECT COUNT(*) AS count
FROM categories
WHERE user_id = $1 AND name = $2 AND type = $3 AND id != $4;

-- name: ListSubcategoriesByCategory :many
SELECT id, category_id, name, icon, sort_order, created_at
FROM subcategories
WHERE category_id = $1
ORDER BY sort_order, name;

-- name: ListSubcategoriesByUser :many
SELECT s.id, s.category_id, s.name, s.icon, s.sort_order, s.created_at
FROM subcategories s
INNER JOIN categories c ON c.id = s.category_id
WHERE c.user_id = ANY(sqlc.arg('owner_ids')::text[])
ORDER BY s.category_id, s.sort_order, s.name;

-- name: InsertSubcategory :exec
INSERT INTO subcategories (id, category_id, name, icon, sort_order, created_at)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: GetSubcategoryByID :one
SELECT s.id, s.category_id, s.name, s.icon, s.sort_order, s.created_at
FROM subcategories s
JOIN categories c ON c.id = s.category_id
WHERE s.id = sqlc.arg('id') AND c.user_id = ANY(sqlc.arg('owner_ids')::text[]);

-- name: UpdateSubcategory :exec
UPDATE subcategories
SET name = $1, icon = $2
WHERE id = $3;

-- name: UpdateSubcategorySortOrder :exec
UPDATE subcategories
SET sort_order = $1
WHERE id = $2;

-- name: MaxSubcategorySortOrder :one
SELECT COALESCE(MAX(sort_order), 0)
FROM subcategories
WHERE category_id = $1;

-- name: DeleteSubcategory :execrows
DELETE FROM subcategories
WHERE id = $1;

-- name: MoveSubcategoryToCategory :exec
UPDATE subcategories
SET category_id = $1
WHERE id = $2;

-- name: ClearCategoryPrimary :exec
UPDATE categories
SET is_primary = FALSE
WHERE id = $1 AND user_id = $2;
