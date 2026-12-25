-- name: ListSubscriptionsByUser :many
SELECT
    s.id,
    s.user_id,
    s.name,
    s.description,
    s.icon,
    s.website_url,
    s.amount,
    s.wallet_id,
    a.name AS wallet_name,
    a.currency AS wallet_currency,
    s.subcategory_id,
    sub.name AS subcategory_name,
    sub.icon AS subcategory_icon,
    s.period,
    s.weekday,
    s.day_of_month,
    s.start_date,
    s.time_local,
    s.next_run_at,
    s.upcoming_run_ats,
    s.last_run_at,
    s.active,
    s.created_at,
    s.updated_at
FROM subscriptions s
JOIN wallets a ON a.id = s.wallet_id
LEFT JOIN subcategories sub ON sub.id = s.subcategory_id
WHERE s.user_id = ANY(sqlc.arg('owner_ids')::text[])
ORDER BY s.next_run_at ASC, s.created_at DESC;

-- name: GetSubscriptionByID :one
SELECT
    s.id,
    s.user_id,
    s.name,
    s.description,
    s.icon,
    s.website_url,
    s.amount,
    s.wallet_id,
    a.name AS wallet_name,
    a.currency AS wallet_currency,
    s.subcategory_id,
    sub.name AS subcategory_name,
    sub.icon AS subcategory_icon,
    s.period,
    s.weekday,
    s.day_of_month,
    s.start_date,
    s.time_local,
    s.next_run_at,
    s.upcoming_run_ats,
    s.last_run_at,
    s.active,
    s.created_at,
    s.updated_at
FROM subscriptions s
JOIN wallets a ON a.id = s.wallet_id
LEFT JOIN subcategories sub ON sub.id = s.subcategory_id
WHERE s.id = sqlc.arg('id') AND s.user_id = ANY(sqlc.arg('owner_ids')::text[]);

-- name: InsertSubscription :exec
INSERT INTO subscriptions (
    id, user_id, name, description, icon, website_url,
    amount, wallet_id, subcategory_id,
    period, weekday, day_of_month,
    start_date, time_local, next_run_at, upcoming_run_ats, last_run_at, active,
    created_at, updated_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20);

-- name: UpdateSubscription :execrows
UPDATE subscriptions
SET name = $1, description = $2, icon = $3, website_url = $4,
    amount = $5, wallet_id = $6, subcategory_id = $7,
    period = $8, weekday = $9, day_of_month = $10,
    start_date = $11, time_local = $12, next_run_at = $13, upcoming_run_ats = $14, active = $15, updated_at = $16
WHERE id = $17 AND user_id = $18;

-- name: DeleteSubscription :execrows
DELETE FROM subscriptions
WHERE id = $1 AND user_id = $2;

-- name: ListDueSubscriptions :many
SELECT
    id,
    user_id,
    name,
    description,
    icon,
    website_url,
    amount,
    wallet_id,
    subcategory_id,
    period,
    weekday,
    day_of_month,
    start_date,
    time_local,
    next_run_at,
    upcoming_run_ats,
    last_run_at,
    active,
    created_at,
    updated_at
FROM subscriptions
WHERE user_id = $1 AND active = TRUE AND next_run_at <= $2
ORDER BY next_run_at ASC;

-- name: ListActiveSubscriptionsForForecast :many
SELECT
    amount,
    wallet_id,
    period,
    weekday,
    day_of_month,
    start_date,
    time_local,
    next_run_at,
    upcoming_run_ats
FROM subscriptions
WHERE user_id = $1 AND active = TRUE AND next_run_at <= $2
ORDER BY next_run_at ASC;

-- name: ListSubscriptionsForUpcomingBackfill :many
SELECT
    id,
    user_id,
    period,
    weekday,
    day_of_month,
    start_date,
    time_local,
    next_run_at,
    upcoming_run_ats
FROM subscriptions
WHERE upcoming_run_ats = '[]' OR upcoming_run_ats = '' OR upcoming_run_ats IS NULL;

-- name: MarkSubscriptionRan :execrows
UPDATE subscriptions
SET next_run_at = $1, upcoming_run_ats = $2, last_run_at = $3, subcategory_id = $4, updated_at = $5
WHERE id = $6 AND user_id = $7;

-- name: SetSubscriptionUpcoming :execrows
UPDATE subscriptions
SET next_run_at = $1, upcoming_run_ats = $2, updated_at = $3
WHERE id = $4;

-- name: SetSubscriptionSubcategory :execrows
UPDATE subscriptions
SET subcategory_id = $1, updated_at = $2
WHERE id = $3 AND user_id = $4;

-- name: CountSubscriptionsBySubcategory :one
SELECT COUNT(*)
FROM subscriptions
WHERE user_id = $1 AND subcategory_id = $2;

-- name: ListActiveSubscriptionsForNotify :many
SELECT
    s.id,
    s.name,
    s.description,
    s.website_url,
    s.amount,
    s.wallet_id,
    a.name AS wallet_name,
    a.currency AS wallet_currency,
    s.next_run_at
FROM subscriptions s
JOIN wallets a ON a.id = s.wallet_id
WHERE s.user_id = $1 AND s.active = TRUE;

-- name: ListCandidateExpenseTransactions :many
SELECT
    t.id,
    t.user_id,
    t.wallet_id,
    a.name AS wallet_name,
    t.type,
    t.kind,
    t.amount,
    t.description,
    t.category_id,
    c.name AS category_name,
    c.is_system AS category_is_system,
    t.subcategory_id,
    s.name AS subcategory_name,
    t.transaction_date,
    t.created_at,
    t.updated_at
FROM transactions t
JOIN wallets a ON a.id = t.wallet_id
LEFT JOIN categories c ON c.id = t.category_id
LEFT JOIN subcategories s ON s.id = t.subcategory_id
WHERE t.user_id = $1
  AND t.type = 'expense'
  AND t.subscription_id IS NULL
  AND (sqlc.narg(wallet_id) IS NULL OR t.wallet_id = sqlc.narg(wallet_id))
  AND (sqlc.narg(amount_min) IS NULL OR t.amount >= sqlc.narg(amount_min))
  AND (sqlc.narg(amount_max) IS NULL OR t.amount <= sqlc.narg(amount_max))
  AND (sqlc.narg(date_from) IS NULL OR t.transaction_date >= sqlc.narg(date_from))
  AND (sqlc.narg(date_to) IS NULL OR t.transaction_date <= sqlc.narg(date_to))
ORDER BY t.transaction_date DESC, t.created_at DESC;

-- name: AttachTransactionToSubscription :execrows
UPDATE transactions
SET category_id = $1, subcategory_id = $2, subscription_id = $3, description = $4, updated_at = $5
WHERE id = $6 AND user_id = $7 AND type = 'expense' AND subscription_id IS NULL;

-- name: GetSubcategoryByCategoryAndName :one
SELECT s.id, s.category_id, s.name, s.icon, s.sort_order, s.created_at
FROM subcategories s
JOIN categories c ON c.id = s.category_id
WHERE s.category_id = $1 AND s.name = $2 AND c.user_id = $3;
