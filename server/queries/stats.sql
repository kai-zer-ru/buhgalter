-- name: StatsSummary :one
SELECT
    CAST(COALESCE(SUM(CASE WHEN t.type = 'income' THEN t.amount ELSE 0 END), 0) AS BIGINT) AS income_total,
    CAST(COALESCE(SUM(CASE WHEN t.type = 'expense' THEN t.amount ELSE 0 END), 0) AS BIGINT) AS expense_total,
    COUNT(*) AS transaction_count
FROM transactions t
JOIN wallets a ON a.id = t.wallet_id AND a.currency = $1
WHERE t.user_id = ANY(sqlc.arg('owner_ids')::text[])
  AND t.type IN ('income', 'expense')
  AND ($2 = '' OR t.wallet_id = $3)
  AND ($4 = '' OR t.category_id = $5)
  AND ($6 = '' OR t.type = $7)
  AND ($8 = '' OR t.kind = $9)
  AND ($10 = '' OR t.transaction_date >= $11)
  AND ($12 = '' OR t.transaction_date <= $13)
  AND ($14 = '' OR t.description LIKE '%' || $15 || '%')
  AND ($16 = '' OR t.store_id = $17)
  AND ($18 = '' OR t.shop_id = $19)
  AND NOT EXISTS (
    SELECT 1
    FROM credit_payments cp
    WHERE cp.transaction_id = t.id
      AND cp.exclude_from_stats = TRUE
  );

-- name: StatsSummaryWallet :one
-- Wallet-scoped totals: incoming transfers count as income, outgoing as expense (matches balance).
SELECT
    CAST(COALESCE(SUM(
        CASE
            WHEN t.type = 'income' THEN t.amount
            WHEN t.type = 'transfer' AND t.transfer_group_id IS NOT NULL AND t.id = (
                SELECT x.id FROM transactions x
                WHERE x.transfer_group_id = t.transfer_group_id
                ORDER BY x.created_at ASC, x.id ASC
                LIMIT 1 OFFSET 1
            ) THEN t.amount
            ELSE 0
        END
    ), 0) AS BIGINT) AS income_total,
    CAST(COALESCE(SUM(
        CASE
            WHEN t.type = 'expense' THEN t.amount
            WHEN t.type = 'transfer' AND t.transfer_group_id IS NOT NULL AND t.id = (
                SELECT x.id FROM transactions x
                WHERE x.transfer_group_id = t.transfer_group_id
                ORDER BY x.created_at ASC, x.id ASC
                LIMIT 1
            ) THEN t.amount
            ELSE 0
        END
    ), 0) AS BIGINT) AS expense_total,
    COUNT(*) AS transaction_count
FROM transactions t
JOIN wallets a ON a.id = t.wallet_id AND a.currency = $1
WHERE t.user_id = ANY(sqlc.arg('owner_ids')::text[])
  AND t.wallet_id = $2
  AND t.type IN ('income', 'expense', 'transfer')
  AND ($3 = '' OR t.category_id = $4)
  AND ($5 = '' OR t.type = $6)
  AND ($7 = '' OR t.kind = $8)
  AND ($9 = '' OR t.transaction_date >= $10)
  AND ($11 = '' OR t.transaction_date <= $12)
  AND ($13 = '' OR t.description LIKE '%' || $14 || '%')
  AND ($15 = '' OR t.store_id = $16)
  AND ($17 = '' OR t.shop_id = $18)
  AND NOT EXISTS (
    SELECT 1
    FROM credit_payments cp
    WHERE cp.transaction_id = t.id
      AND cp.exclude_from_stats = TRUE
  );

-- name: StatsByCategory :many
SELECT
    c.id AS category_id,
    c.name AS category_name,
    c.icon AS category_icon,
    c.type AS category_type,
    CAST(COALESCE(SUM(t.amount), 0) AS BIGINT) AS total,
    COUNT(*) AS tx_count
FROM transactions t
JOIN wallets a ON a.id = t.wallet_id AND a.currency = $1
JOIN categories c ON c.id = t.category_id
WHERE t.user_id = ANY(sqlc.arg('owner_ids')::text[])
  AND t.type IN ('income', 'expense')
  AND ($2 = '' OR t.wallet_id = $3)
  AND ($4 = '' OR t.category_id = $5)
  AND ($6 = '' OR t.type = $7)
  AND ($8 = '' OR t.kind = $9)
  AND ($10 = '' OR t.transaction_date >= $11)
  AND ($12 = '' OR t.transaction_date <= $13)
  AND ($14 = '' OR t.description LIKE '%' || $15 || '%')
  AND ($16 = '' OR t.store_id = $17)
  AND ($18 = '' OR t.shop_id = $19)
  AND NOT EXISTS (
    SELECT 1
    FROM credit_payments cp
    WHERE cp.transaction_id = t.id
      AND cp.exclude_from_stats = TRUE
  )
GROUP BY c.id, c.name, c.icon, c.type
ORDER BY total DESC;

-- name: StatsByStore :many
SELECT
    m.id AS store_id,
    m.name AS store_name,
    CAST(COALESCE(SUM(t.amount), 0) AS BIGINT) AS total,
    COUNT(*) AS tx_count
FROM transactions t
JOIN wallets a ON a.id = t.wallet_id AND a.currency = $1
JOIN shops m ON m.id = t.shop_id AND m.user_id = t.user_id
WHERE t.user_id = ANY(sqlc.arg('owner_ids')::text[])
  AND t.type = 'expense'
  AND ($2 = '' OR t.wallet_id = $3)
  AND ($4 = '' OR t.category_id = $5)
  AND ($6 = '' OR t.kind = $7)
  AND ($8 = '' OR t.transaction_date >= $9)
  AND ($10 = '' OR t.transaction_date <= $11)
  AND ($12 = '' OR t.description LIKE '%' || $13 || '%')
  AND ($14 = '' OR t.store_id = $15)
  AND ($16 = '' OR t.shop_id = $17)
  AND NOT EXISTS (
    SELECT 1
    FROM credit_payments cp
    WHERE cp.transaction_id = t.id
      AND cp.exclude_from_stats = TRUE
  )
GROUP BY m.id, m.name
ORDER BY total DESC;

-- name: StatsBySubcategory :many
SELECT
    c.id AS category_id,
    c.name AS category_name,
    c.icon AS category_icon,
    s.id AS subcategory_id,
    s.name AS subcategory_name,
    CAST(COALESCE(SUM(t.amount), 0) AS BIGINT) AS total,
    COUNT(*) AS tx_count
FROM transactions t
JOIN wallets a ON a.id = t.wallet_id AND a.currency = $1
JOIN categories c ON c.id = t.category_id
JOIN subcategories s ON s.id = t.subcategory_id
WHERE t.user_id = ANY(sqlc.arg('owner_ids')::text[])
  AND t.type IN ('income', 'expense')
  AND ($2 = '' OR t.wallet_id = $3)
  AND ($4 = '' OR t.category_id = $5)
  AND ($6 = '' OR t.type = $7)
  AND ($8 = '' OR t.kind = $9)
  AND ($10 = '' OR t.transaction_date >= $11)
  AND ($12 = '' OR t.transaction_date <= $13)
  AND ($14 = '' OR t.description LIKE '%' || $15 || '%')
  AND ($16 = '' OR t.store_id = $17)
  AND ($18 = '' OR t.shop_id = $19)
  AND NOT (
    t.receipt_import_id IS NOT NULL
    AND t.receipt_item_index IS NULL
  )
  AND NOT EXISTS (
    SELECT 1
    FROM credit_payments cp
    WHERE cp.transaction_id = t.id
      AND cp.exclude_from_stats = TRUE
  )
GROUP BY c.id, c.name, c.icon, s.id, s.name
ORDER BY total DESC;

-- name: StatsBySubcategoryReceiptLines :many
-- Import and attach: one transaction per receipt (receipt_item_index IS NULL);
-- subcategories per line in receipt_import_item_categories.
SELECT
    c.id AS category_id,
    c.name AS category_name,
    c.icon AS category_icon,
    s.id AS subcategory_id,
    s.name AS subcategory_name,
    CAST(COALESCE(SUM(
        CASE
            WHEN COALESCE(CAST((ri.payload_json::jsonb -> 'items' -> (ric.item_index::integer) ->> 'sum') AS BIGINT), 0) > 0
            THEN CAST((ri.payload_json::jsonb -> 'items' -> (ric.item_index::integer) ->> 'sum') AS BIGINT)
            ELSE COALESCE(CAST((ri.payload_json::jsonb -> 'items' -> (ric.item_index::integer) ->> 'price') AS BIGINT), 0)
        END
    ), 0) AS BIGINT) AS total,
    COUNT(*) AS tx_count
FROM transactions t
JOIN wallets a ON a.id = t.wallet_id AND a.currency = $1
JOIN receipt_imports ri ON ri.id = t.receipt_import_id AND ri.user_id = t.user_id
JOIN receipt_import_item_categories ric ON ric.receipt_import_id = t.receipt_import_id AND ric.user_id = t.user_id
JOIN categories c ON c.id = ric.category_id
JOIN subcategories s ON s.id = ric.subcategory_id
WHERE t.user_id = ANY(sqlc.arg('owner_ids')::text[])
  AND t.receipt_import_id IS NOT NULL
  AND t.receipt_item_index IS NULL
  AND ric.subcategory_id IS NOT NULL
  AND trim(ric.subcategory_id) != ''
  AND t.type IN ('income', 'expense')
  AND ($2 = '' OR t.wallet_id = $3)
  AND ($4 = '' OR ric.category_id = $5)
  AND ($6 = '' OR t.type = $7)
  AND ($8 = '' OR t.kind = $9)
  AND ($10 = '' OR t.transaction_date >= $11)
  AND ($12 = '' OR t.transaction_date <= $13)
  AND ($14 = '' OR t.description LIKE '%' || $15 || '%')
  AND ($16 = '' OR t.store_id = $17)
  AND ($18 = '' OR t.shop_id = $19)
  AND NOT EXISTS (
    SELECT 1
    FROM credit_payments cp
    WHERE cp.transaction_id = t.id
      AND cp.exclude_from_stats = TRUE
  )
GROUP BY c.id, c.name, c.icon, s.id, s.name
ORDER BY total DESC;

-- name: StatsPeriodRows :many
SELECT
    t.transaction_date,
    t.type,
    t.amount
FROM transactions t
JOIN wallets a ON a.id = t.wallet_id AND a.currency = $1
WHERE t.user_id = ANY(sqlc.arg('owner_ids')::text[])
  AND t.type IN ('income', 'expense')
  AND ($2 = '' OR t.wallet_id = $3)
  AND ($4 = '' OR t.category_id = $5)
  AND ($6 = '' OR t.type = $7)
  AND ($8 = '' OR t.kind = $9)
  AND ($10 = '' OR t.transaction_date >= $11)
  AND ($12 = '' OR t.transaction_date <= $13)
  AND ($14 = '' OR t.description LIKE '%' || $15 || '%')
  AND ($16 = '' OR t.store_id = $17)
  AND ($18 = '' OR t.shop_id = $19)
  AND NOT EXISTS (
    SELECT 1
    FROM credit_payments cp
    WHERE cp.transaction_id = t.id
      AND cp.exclude_from_stats = TRUE
  )
ORDER BY t.transaction_date ASC;

-- name: StatsContextDebtor :one
SELECT
    CAST(COALESCE(SUM(CASE WHEN t.type = 'income' THEN t.amount ELSE 0 END), 0) AS BIGINT) AS income_total,
    CAST(COALESCE(SUM(CASE WHEN t.type = 'expense' THEN t.amount ELSE 0 END), 0) AS BIGINT) AS expense_total,
    CAST(COALESCE(SUM(CASE WHEN t.type = 'expense' THEN t.amount ELSE 0 END), 0) AS BIGINT) AS lent_total,
    CAST(COALESCE(SUM(CASE WHEN t.type = 'income' THEN t.amount ELSE 0 END), 0) AS BIGINT) AS borrowed_total,
    COUNT(DISTINCT t.id) AS transaction_count
FROM transactions t
JOIN debt_transactions dtx ON dtx.transaction_id = t.id
JOIN debts d ON d.id = dtx.debt_id AND d.currency = $1
WHERE t.user_id = ANY(sqlc.arg('owner_ids')::text[])
  AND d.user_id = t.user_id
  AND d.debtor_id = $2
  AND t.type IN ('income', 'expense')
  AND ($3 = '' OR t.kind = $4)
  AND ($5 = '' OR t.transaction_date >= $6)
  AND ($7 = '' OR t.transaction_date <= $8);

-- name: StatsContextCredit :one
SELECT
    CAST(COALESCE(SUM(CASE WHEN t.type = 'income' THEN t.amount ELSE 0 END), 0) AS BIGINT) AS income_total,
    CAST(COALESCE(SUM(CASE WHEN t.type = 'expense' THEN t.amount ELSE 0 END), 0) AS BIGINT) AS expense_total,
    COUNT(DISTINCT t.id) AS transaction_count
FROM transactions t
JOIN credit_payments cp ON cp.transaction_id = t.id
JOIN credits c ON c.id = cp.credit_id
JOIN wallets a ON a.id = c.debit_wallet_id AND a.currency = $1
WHERE t.user_id = ANY(sqlc.arg('owner_ids')::text[])
  AND c.user_id = t.user_id
  AND c.id = $2
  AND t.type IN ('income', 'expense')
  AND cp.exclude_from_stats = FALSE
  AND ($3 = '' OR t.kind = $4)
  AND ($5 = '' OR t.transaction_date >= $6)
  AND ($7 = '' OR t.transaction_date <= $8);

-- name: StatsContextCreditPaid :one
SELECT
    CAST(COALESCE(SUM(cp.amount), 0) AS BIGINT) AS paid_total,
    COUNT(*) AS payment_count
FROM credit_payments cp
JOIN credits c ON c.id = cp.credit_id
JOIN wallets a ON a.id = c.debit_wallet_id AND a.currency = sqlc.arg('currency')
WHERE (sqlc.arg('date_from') = '' OR cp.payment_date >= sqlc.arg('date_from'))
  AND (sqlc.arg('date_to') = '' OR cp.payment_date <= sqlc.arg('date_to'))
  AND cp.transaction_id IS NOT NULL
  AND cp.exclude_from_stats = FALSE
  AND c.id = sqlc.arg('id')
  AND c.user_id = ANY(sqlc.arg('owner_ids')::text[]);

-- name: StatsContextCreditRemaining :one
SELECT
    principal_amount,
    paid_amount
FROM credits c
JOIN wallets a ON a.id = c.debit_wallet_id AND a.currency = sqlc.arg('currency')
WHERE c.id = sqlc.arg('id') AND c.user_id = ANY(sqlc.arg('owner_ids')::text[]);

-- name: StatsContextDebts :one
SELECT
    CAST(COALESCE(SUM(CASE WHEN t.type = 'income' THEN t.amount ELSE 0 END), 0) AS BIGINT) AS income_total,
    CAST(COALESCE(SUM(CASE WHEN t.type = 'expense' THEN t.amount ELSE 0 END), 0) AS BIGINT) AS expense_total,
    COUNT(DISTINCT t.id) AS transaction_count
FROM transactions t
JOIN debt_transactions dtx ON dtx.transaction_id = t.id
JOIN debts d ON d.id = dtx.debt_id AND d.currency = $1
WHERE t.user_id = ANY(sqlc.arg('owner_ids')::text[])
  AND d.user_id = t.user_id
  AND t.type IN ('income', 'expense')
  AND ($2 = '' OR t.kind = $3)
  AND ($4 = '' OR t.transaction_date >= $5)
  AND ($6 = '' OR t.transaction_date <= $7);
