-- name: ListRecurringOperationsByUser :many
SELECT
    ro.id,
    ro.user_id,
    ro.type,
    ro.amount,
    ro.description,
    ro.wallet_id,
    a.name AS wallet_name,
    ro.category_id,
    c.name AS category_name,
    ro.subcategory_id,
    s.name AS subcategory_name,
    ro.period,
    ro.weekday,
    ro.day_of_month,
    ro.start_date,
    ro.time_local,
    ro.next_run_at,
    ro.last_run_at,
    ro.active,
    ro.created_at,
    ro.updated_at
FROM recurring_operations ro
JOIN wallets a ON a.id = ro.wallet_id
JOIN categories c ON c.id = ro.category_id
LEFT JOIN subcategories s ON s.id = ro.subcategory_id
WHERE ro.user_id = ANY(sqlc.arg('owner_ids')::text[])
ORDER BY ro.created_at DESC;

-- name: GetRecurringOperationByID :one
SELECT
    ro.id,
    ro.user_id,
    ro.type,
    ro.amount,
    ro.description,
    ro.wallet_id,
    a.name AS wallet_name,
    ro.category_id,
    c.name AS category_name,
    ro.subcategory_id,
    s.name AS subcategory_name,
    ro.period,
    ro.weekday,
    ro.day_of_month,
    ro.start_date,
    ro.time_local,
    ro.next_run_at,
    ro.last_run_at,
    ro.active,
    ro.created_at,
    ro.updated_at
FROM recurring_operations ro
JOIN wallets a ON a.id = ro.wallet_id
JOIN categories c ON c.id = ro.category_id
LEFT JOIN subcategories s ON s.id = ro.subcategory_id
WHERE ro.id = sqlc.arg('id') AND ro.user_id = ANY(sqlc.arg('owner_ids')::text[]);

-- name: InsertRecurringOperation :exec
INSERT INTO recurring_operations (
    id, user_id, type, amount, description,
    wallet_id, category_id, subcategory_id,
    period, weekday, day_of_month,
    start_date, time_local, next_run_at, last_run_at, active,
    created_at, updated_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18);

-- name: UpdateRecurringOperation :execrows
UPDATE recurring_operations
SET type = $1, amount = $2, description = $3,
    wallet_id = $4, category_id = $5, subcategory_id = $6,
    period = $7, weekday = $8, day_of_month = $9,
    start_date = $10, time_local = $11, next_run_at = $12, active = $13, updated_at = $14
WHERE id = $15 AND user_id = $16;

-- name: DeleteRecurringOperation :execrows
DELETE FROM recurring_operations
WHERE id = $1 AND user_id = $2;

-- name: ReassignRecurringOperationsCategory :exec
UPDATE recurring_operations
SET category_id = $1, updated_at = $2
WHERE user_id = $3 AND category_id = $4;

-- name: ReassignRecurringSubcategory :exec
UPDATE recurring_operations
SET subcategory_id = $1, updated_at = $2
WHERE user_id = $3 AND subcategory_id = $4;

-- name: ListDueRecurringOperations :many
SELECT
    id,
    user_id,
    type,
    amount,
    description,
    wallet_id,
    category_id,
    subcategory_id,
    period,
    weekday,
    day_of_month,
    start_date,
    time_local,
    next_run_at,
    last_run_at,
    active,
    created_at,
    updated_at
FROM recurring_operations
WHERE user_id = $1 AND active = TRUE AND next_run_at <= $2
ORDER BY next_run_at ASC;

-- name: ListActiveRecurringForForecast :many
SELECT
    type,
    amount,
    wallet_id,
    period,
    weekday,
    day_of_month,
    start_date,
    time_local,
    next_run_at
FROM recurring_operations
WHERE user_id = $1 AND active = TRUE AND next_run_at <= $2
ORDER BY next_run_at ASC;

-- name: MarkRecurringOperationRan :execrows
UPDATE recurring_operations
SET next_run_at = $1, last_run_at = $2, updated_at = $3
WHERE id = $4 AND user_id = $5;

-- name: SetRecurringOperationNextRunAt :execrows
UPDATE recurring_operations SET next_run_at = $1
WHERE id = $2 AND user_id = $3;
