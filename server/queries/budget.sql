-- name: ListBudgetsByUser :many
SELECT
    b.id,
    b.user_id,
    b.name,
    b.scope,
    b.category_id,
    c.name AS category_name,
    c.icon AS category_icon,
    b.subcategory_id,
    s.name AS subcategory_name,
    b.amount,
    b.period,
    b.wallet_id,
    a.name AS wallet_name,
    b.month,
    b.copy_forward,
    b.rollover,
    b.alert_at_percent,
    b.is_active,
    b.currency,
    b.created_at,
    b.updated_at
FROM budgets b
LEFT JOIN categories c ON c.id = b.category_id
LEFT JOIN subcategories s ON s.id = b.subcategory_id
LEFT JOIN wallets a ON a.id = b.wallet_id
WHERE b.user_id = ANY(sqlc.arg('owner_ids')::text[])
  AND ($1 = '' OR b.month = $2)
ORDER BY b.created_at DESC;

-- name: CountActiveBudgetsByUserMonth :one
SELECT COUNT(*) AS cnt
FROM budgets
WHERE user_id = $1
  AND month = $2
  AND is_active = TRUE;

-- name: GetBudgetByID :one
SELECT
    b.id,
    b.user_id,
    b.name,
    b.scope,
    b.category_id,
    c.name AS category_name,
    c.icon AS category_icon,
    b.subcategory_id,
    s.name AS subcategory_name,
    b.amount,
    b.period,
    b.wallet_id,
    a.name AS wallet_name,
    b.month,
    b.copy_forward,
    b.rollover,
    b.alert_at_percent,
    b.is_active,
    b.currency,
    b.created_at,
    b.updated_at
FROM budgets b
LEFT JOIN categories c ON c.id = b.category_id
LEFT JOIN subcategories s ON s.id = b.subcategory_id
LEFT JOIN wallets a ON a.id = b.wallet_id
WHERE b.id = sqlc.arg('id') AND b.user_id = ANY(sqlc.arg('owner_ids')::text[]);

-- name: InsertBudget :exec
INSERT INTO budgets (
    id, user_id, name, scope,
    category_id, subcategory_id, amount, period, wallet_id,
    month, copy_forward,
    rollover, alert_at_percent, is_active, currency,
    created_at, updated_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17);

-- name: UpdateBudget :execrows
UPDATE budgets
SET name = $1, scope = $2,
    category_id = $3, subcategory_id = $4, amount = $5,
    wallet_id = $6, copy_forward = $7, alert_at_percent = $8, is_active = $9,
    updated_at = $10
WHERE id = $11 AND user_id = $12;

-- name: DeleteBudget :execrows
DELETE FROM budgets
WHERE id = $1 AND user_id = $2;

-- name: ReassignBudgetsCategory :exec
UPDATE budgets
SET category_id = $1, updated_at = $2
WHERE user_id = $3 AND category_id = $4;

-- name: ReassignBudgetSubcategory :exec
UPDATE budgets
SET subcategory_id = $1, updated_at = $2
WHERE user_id = $3 AND subcategory_id = $4;

-- name: CountActiveBudgetConflict :one
SELECT COUNT(*) AS cnt
FROM budgets
WHERE user_id = $1
  AND scope = $2
  AND COALESCE(category_id, '') = COALESCE($3, '')
  AND COALESCE(subcategory_id, '') = COALESCE($4, '')
  AND month = $5
  AND currency = $6
  AND is_active = TRUE
  AND (sqlc.arg('exclude_id') = '' OR id != sqlc.arg('exclude_id'));

-- name: GetBudgetPeriod :one
SELECT
    id,
    budget_id,
    period_start,
    planned_amount,
    rollover_amount,
    created_at,
    updated_at
FROM budget_periods
WHERE budget_id = $1 AND period_start = $2;

-- name: InsertBudgetPeriod :exec
INSERT INTO budget_periods (
    id, budget_id, period_start, planned_amount, rollover_amount,
    created_at, updated_at
) VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: UpdateBudgetPeriodPlannedAmount :execrows
UPDATE budget_periods
SET planned_amount = $1, updated_at = $2
WHERE budget_id = $3 AND period_start = $4;

-- name: BudgetSpent :one
SELECT CAST(COALESCE(SUM(t.amount), 0) AS BIGINT) AS spent
FROM transactions t
JOIN wallets a ON a.id = t.wallet_id AND a.currency = $1
WHERE t.user_id = $2
  AND t.type = 'expense'
  AND ($3 = '' OR t.wallet_id = $4)
  AND ($5 = '' OR t.category_id = $6)
  AND ($7 = '' OR t.subcategory_id = $8)
  AND t.kind = 'manual'
  AND t.transaction_date >= $9
  AND t.transaction_date < $10
  AND t.transfer_group_id IS NULL
  AND NOT EXISTS (
    SELECT 1
    FROM credit_payments cp
    WHERE cp.transaction_id = t.id
      AND cp.exclude_from_stats = TRUE
  );

-- name: HasBudgetAlertSent :one
SELECT COUNT(*) AS cnt
FROM budget_alerts
WHERE budget_id = $1 AND period_start = $2 AND threshold_percent = $3;

-- name: InsertBudgetAlertSent :exec
INSERT INTO budget_alerts (budget_id, period_start, threshold_percent, sent_at)
VALUES ($1, $2, $3, $4);

-- name: ListActiveBudgetsByUser :many
SELECT
    b.id,
    b.user_id,
    b.name,
    b.scope,
    b.category_id,
    b.subcategory_id,
    b.amount,
    b.wallet_id,
    b.month,
    b.alert_at_percent,
    b.currency
FROM budgets b
WHERE b.user_id = $1 AND b.is_active = TRUE
  AND ($2 = '' OR b.month = $3);
