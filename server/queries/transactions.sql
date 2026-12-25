-- name: GetUserTimezone :one
SELECT timezone FROM users WHERE id = $1;

-- name: GetTransactionByID :one
SELECT
    t.id,
    t.user_id,
    t.created_by_user_id,
    COALESCE(cb.display_name, '') AS created_by_display_name,
    t.wallet_id,
    t.type,
    t.kind,
    t.amount,
    t.description,
    t.category_id,
    t.subcategory_id,
    t.transfer_group_id,
    t.transfer_wallet_id,
    t.subscription_id,
    t.shop_id,
    t.store_id,
    t.receipt_import_id,
    t.receipt_item_index,
    t.transaction_date,
    t.created_at,
    t.updated_at,
    m.name AS shop_name,
    m.icon AS shop_icon,
    c.name AS category_name,
    c.icon AS category_icon,
    c.is_system AS category_is_system,
    s.name AS subcategory_name,
    s.icon AS subcategory_icon,
    a.name AS wallet_name,
    a.status AS wallet_status,
    a.currency AS wallet_currency,
    ta.name AS transfer_wallet_name,
    ta.status AS transfer_wallet_status,
    st.name AS store_name,
    CASE
        WHEN t.transfer_group_id IS NULL THEN 0
        WHEN t.id = (
            SELECT x.id FROM transactions x
            WHERE x.transfer_group_id = t.transfer_group_id
              AND x.type = 'transfer'
            ORDER BY x.created_at ASC, x.id ASC
            LIMIT 1
        ) THEN 1
        ELSE 0
    END AS transfer_is_out,
    CASE WHEN cp.id IS NOT NULL THEN 1 ELSE 0 END AS credit_payment_linked,
    CASE
        WHEN t.type = 'transfer' AND t.transfer_group_id IS NOT NULL THEN (
            SELECT CAST(COALESCE(SUM(x.amount), 0) AS BIGINT)
            FROM transactions x
            WHERE x.transfer_group_id = t.transfer_group_id
              AND x.type = 'expense'
        )
        ELSE 0
    END AS commission
FROM transactions t
LEFT JOIN shops m ON m.id = t.shop_id
LEFT JOIN stores st ON st.id = t.store_id
LEFT JOIN categories c ON c.id = t.category_id
LEFT JOIN subcategories s ON s.id = t.subcategory_id
LEFT JOIN wallets a ON a.id = t.wallet_id
LEFT JOIN wallets ta ON ta.id = t.transfer_wallet_id
LEFT JOIN users cb ON cb.id = t.created_by_user_id
LEFT JOIN credit_payments cp ON cp.transaction_id = t.id
WHERE t.id = sqlc.arg('id') AND t.user_id = ANY(sqlc.arg('owner_ids')::text[]);

-- name: ListTransactionsByTransferGroup :many
SELECT
    t.id,
    t.user_id,
    t.created_by_user_id,
    COALESCE(cb.display_name, '') AS created_by_display_name,
    t.wallet_id,
    t.type,
    t.kind,
    t.amount,
    t.description,
    t.category_id,
    t.subcategory_id,
    t.transfer_group_id,
    t.transfer_wallet_id,
    t.subscription_id,
    t.shop_id,
    t.store_id,
    t.receipt_import_id,
    t.receipt_item_index,
    t.transaction_date,
    t.created_at,
    t.updated_at,
    m.name AS shop_name,
    m.icon AS shop_icon,
    c.name AS category_name,
    c.icon AS category_icon,
    c.is_system AS category_is_system,
    s.name AS subcategory_name,
    s.icon AS subcategory_icon,
    a.name AS wallet_name,
    a.status AS wallet_status,
    a.currency AS wallet_currency,
    ta.name AS transfer_wallet_name,
    ta.status AS transfer_wallet_status,
    st.name AS store_name,
    CASE
        WHEN t.transfer_group_id IS NULL THEN 0
        WHEN t.id = (
            SELECT x.id FROM transactions x
            WHERE x.transfer_group_id = t.transfer_group_id
              AND x.type = 'transfer'
            ORDER BY x.created_at ASC, x.id ASC
            LIMIT 1
        ) THEN 1
        ELSE 0
    END AS transfer_is_out
FROM transactions t
LEFT JOIN shops m ON m.id = t.shop_id
LEFT JOIN stores st ON st.id = t.store_id
LEFT JOIN categories c ON c.id = t.category_id
LEFT JOIN subcategories s ON s.id = t.subcategory_id
LEFT JOIN wallets a ON a.id = t.wallet_id
LEFT JOIN wallets ta ON ta.id = t.transfer_wallet_id
LEFT JOIN users cb ON cb.id = t.created_by_user_id
WHERE t.transfer_group_id = sqlc.arg('transfer_group_id') AND t.user_id = ANY(sqlc.arg('owner_ids')::text[])
ORDER BY t.created_at ASC, t.id ASC;

-- name: ListTransferGroupRows :many
SELECT id, user_id, wallet_id, type, category_id
FROM transactions
WHERE transfer_group_id = sqlc.arg('transfer_group_id')
ORDER BY created_at ASC, id ASC;

-- name: GetLatestTransactionCreatedAtForWallet :one
SELECT created_at
FROM transactions
WHERE user_id = $1
  AND wallet_id = $2
  AND transaction_date = $3
ORDER BY created_at DESC, id DESC
LIMIT 1;

-- name: InsertTransaction :exec
INSERT INTO transactions (
    id, user_id, wallet_id, type, kind, amount, description,
    category_id, subcategory_id, transfer_group_id, transfer_wallet_id,
    store_id, receipt_import_id, receipt_item_index,
    transaction_date, affects_balance, subscription_id, shop_id, created_by_user_id, created_at, updated_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21);

-- name: UpdateTransaction :exec
UPDATE transactions
SET wallet_id = $1, type = $2, kind = $3, amount = $4, description = $5,
    category_id = $6, subcategory_id = $7, shop_id = $8, store_id = $9, transaction_date = $10, updated_at = $11
WHERE id = $12 AND user_id = $13;

-- name: UpdateTransactionDate :exec
UPDATE transactions
SET transaction_date = $1, updated_at = $2
WHERE id = $3 AND user_id = $4;

-- name: UpdateTransactionAffectsBalance :execrows
UPDATE transactions
SET affects_balance = $1, updated_at = $2
WHERE id = $3 AND user_id = $4;

-- name: SetTransactionSubscriptionID :exec
UPDATE transactions
SET subscription_id = $1, updated_at = $2
WHERE id = $3 AND user_id = $4;

-- name: UpdateTransferLeg :exec
UPDATE transactions
SET wallet_id = $1, amount = $2, description = $3, transaction_date = $4,
    kind = $5, updated_at = $6
WHERE id = $7 AND user_id = $8;

-- name: DeleteTransaction :execrows
DELETE FROM transactions WHERE id = $1 AND user_id = $2;

-- name: DeleteTransactionsByGroup :execrows
DELETE FROM transactions WHERE transfer_group_id = $1 AND user_id = $2;

-- name: ActivateTransaction :execrows
UPDATE transactions SET kind = 'manual', updated_at = $1 WHERE id = $2 AND user_id = $3 AND kind = 'future';

-- name: ListDueFutureTransactions :many
SELECT
    t.id,
    t.user_id,
    t.wallet_id,
    t.type,
    t.kind,
    t.amount,
    t.description,
    t.category_id,
    t.subcategory_id,
    t.transfer_group_id,
    t.transfer_wallet_id,
    t.subscription_id,
    t.shop_id,
    t.store_id,
    t.receipt_import_id,
    t.receipt_item_index,
    t.transaction_date,
    t.affects_balance,
    t.created_at,
    t.updated_at,
    a.currency AS wallet_currency
FROM transactions t
JOIN wallets a ON a.id = t.wallet_id
WHERE t.user_id = ANY(sqlc.arg('owner_ids')::text[])
  AND t.kind = 'future'
  AND t.transaction_date <= $1
ORDER BY t.transaction_date ASC, t.created_at ASC;

-- name: ActivateFutureTransactionsBefore :execrows
UPDATE transactions
SET kind = 'manual', updated_at = $1
WHERE user_id = $2
  AND kind = 'future'
  AND transaction_date <= $3;

-- name: ActivateAppliedCreditFutureTransactions :execrows
UPDATE transactions
SET kind = 'manual', updated_at = $1
WHERE user_id = $2
  AND kind = 'future'
  AND transaction_date <= $3
  AND id IN (
    SELECT cp.transaction_id
    FROM credit_payments cp
    WHERE cp.transaction_id IS NOT NULL
      AND cp.is_applied = TRUE
      AND cp.exclude_from_stats = FALSE
  );

-- name: ListUsersWithDueFutureTransactions :many
SELECT DISTINCT user_id
FROM transactions
WHERE kind = 'future'
  AND transaction_date <= $1;

-- name: CountTransactionsFiltered :one
SELECT COUNT(*) AS count
FROM transactions t
LEFT JOIN wallets a ON a.id = t.wallet_id
WHERE t.user_id = ANY(sqlc.arg('owner_ids')::text[])
  AND ($1 = '' OR t.wallet_id = $2)
  AND ($3 = '' OR t.type = $4)
  AND ($5 = '' OR t.category_id = $6)
  AND ($7 = '' OR t.kind = $8)
  AND ($9 = '' OR t.transaction_date >= $10)
  AND ($11 = '' OR t.transaction_date <= $12)
  AND ($13 = '' OR t.description LIKE '%' || $14 || '%')
  AND ($15 = '' OR t.shop_id = $16)
  AND ($17 = '' OR t.store_id = $18)
  AND ($19 = '' OR EXISTS (
    SELECT 1 FROM transaction_tags tt
    WHERE tt.transaction_id = t.id AND tt.tag_id = $20
  ))
  AND NOT (t.type = 'expense' AND t.transfer_group_id IS NOT NULL)
  -- One journal operation per transfer, unless the list is scoped to a single wallet
  -- (that wallet keeps its own leg). Commission stays inside the transfer.
  AND (
    $21 != ''
    OR t.type != 'transfer'
    OR t.transfer_group_id IS NULL
    OR t.id = (
      SELECT x.id FROM transactions x
      WHERE x.transfer_group_id = t.transfer_group_id
        AND x.type = 'transfer'
      ORDER BY x.created_at ASC, x.id ASC
      LIMIT 1
    )
  )
  AND ($22 = '' OR a.currency = $23);

-- name: ListTransactionsFilteredDateDesc :many
SELECT
    t.id,
    t.user_id,
    t.created_by_user_id,
    COALESCE(cb.display_name, '') AS created_by_display_name,
    t.wallet_id,
    t.type,
    t.kind,
    t.amount,
    t.description,
    t.category_id,
    t.subcategory_id,
    t.transfer_group_id,
    t.transfer_wallet_id,
    t.subscription_id,
    t.shop_id,
    t.store_id,
    t.receipt_import_id,
    t.receipt_item_index,
    t.transaction_date,
    t.created_at,
    t.updated_at,
    m.name AS shop_name,
    m.icon AS shop_icon,
    c.name AS category_name,
    c.icon AS category_icon,
    c.is_system AS category_is_system,
    s.name AS subcategory_name,
    s.icon AS subcategory_icon,
    a.name AS wallet_name,
    a.status AS wallet_status,
    a.currency AS wallet_currency,
    ta.name AS transfer_wallet_name,
    ta.status AS transfer_wallet_status,
    st.name AS store_name,
    CASE
        WHEN t.transfer_group_id IS NULL THEN 0
        WHEN t.id = (
            SELECT x.id FROM transactions x
            WHERE x.transfer_group_id = t.transfer_group_id
              AND x.type = 'transfer'
            ORDER BY x.created_at ASC, x.id ASC
            LIMIT 1
        ) THEN 1
        ELSE 0
    END AS transfer_is_out,
    CASE WHEN cp.id IS NOT NULL THEN 1 ELSE 0 END AS credit_payment_linked,
    CASE
        WHEN t.type = 'transfer' AND t.transfer_group_id IS NOT NULL THEN (
            SELECT CAST(COALESCE(SUM(x.amount), 0) AS BIGINT)
            FROM transactions x
            WHERE x.transfer_group_id = t.transfer_group_id
              AND x.type = 'expense'
        )
        ELSE 0
    END AS commission
FROM transactions t
LEFT JOIN shops m ON m.id = t.shop_id
LEFT JOIN stores st ON st.id = t.store_id
LEFT JOIN categories c ON c.id = t.category_id
LEFT JOIN subcategories s ON s.id = t.subcategory_id
LEFT JOIN wallets a ON a.id = t.wallet_id
LEFT JOIN wallets ta ON ta.id = t.transfer_wallet_id
LEFT JOIN users cb ON cb.id = t.created_by_user_id
LEFT JOIN credit_payments cp ON cp.transaction_id = t.id
WHERE t.user_id = ANY(sqlc.arg('owner_ids')::text[])
  AND ($1 = '' OR t.wallet_id = $2)
  AND ($3 = '' OR t.type = $4)
  AND ($5 = '' OR t.category_id = $6)
  AND ($7 = '' OR t.kind = $8)
  AND ($9 = '' OR t.transaction_date >= $10)
  AND ($11 = '' OR t.transaction_date <= $12)
  AND ($13 = '' OR t.description LIKE '%' || $14 || '%')
  AND ($15 = '' OR t.shop_id = $16)
  AND ($17 = '' OR t.store_id = $18)
  AND ($19 = '' OR EXISTS (
    SELECT 1 FROM transaction_tags tt
    WHERE tt.transaction_id = t.id AND tt.tag_id = $20
  ))
  AND NOT (t.type = 'expense' AND t.transfer_group_id IS NOT NULL)
  -- One journal operation per transfer, unless the list is scoped to a single wallet
  -- (that wallet keeps its own leg). Commission stays inside the transfer.
  AND (
    $21 != ''
    OR t.type != 'transfer'
    OR t.transfer_group_id IS NULL
    OR t.id = (
      SELECT x.id FROM transactions x
      WHERE x.transfer_group_id = t.transfer_group_id
        AND x.type = 'transfer'
      ORDER BY x.created_at ASC, x.id ASC
      LIMIT 1
    )
  )
  AND ($22 = '' OR a.currency = $23)
ORDER BY t.transaction_date DESC, t.created_at DESC
LIMIT $24 OFFSET $25;

-- name: ListTransactionsFilteredDateAsc :many
SELECT
    t.id,
    t.user_id,
    t.created_by_user_id,
    COALESCE(cb.display_name, '') AS created_by_display_name,
    t.wallet_id,
    t.type,
    t.kind,
    t.amount,
    t.description,
    t.category_id,
    t.subcategory_id,
    t.transfer_group_id,
    t.transfer_wallet_id,
    t.subscription_id,
    t.shop_id,
    t.store_id,
    t.receipt_import_id,
    t.receipt_item_index,
    t.transaction_date,
    t.created_at,
    t.updated_at,
    m.name AS shop_name,
    m.icon AS shop_icon,
    c.name AS category_name,
    c.icon AS category_icon,
    c.is_system AS category_is_system,
    s.name AS subcategory_name,
    s.icon AS subcategory_icon,
    a.name AS wallet_name,
    a.status AS wallet_status,
    a.currency AS wallet_currency,
    ta.name AS transfer_wallet_name,
    ta.status AS transfer_wallet_status,
    st.name AS store_name,
    CASE
        WHEN t.transfer_group_id IS NULL THEN 0
        WHEN t.id = (
            SELECT x.id FROM transactions x
            WHERE x.transfer_group_id = t.transfer_group_id
              AND x.type = 'transfer'
            ORDER BY x.created_at ASC, x.id ASC
            LIMIT 1
        ) THEN 1
        ELSE 0
    END AS transfer_is_out,
    CASE WHEN cp.id IS NOT NULL THEN 1 ELSE 0 END AS credit_payment_linked,
    CASE
        WHEN t.type = 'transfer' AND t.transfer_group_id IS NOT NULL THEN (
            SELECT CAST(COALESCE(SUM(x.amount), 0) AS BIGINT)
            FROM transactions x
            WHERE x.transfer_group_id = t.transfer_group_id
              AND x.type = 'expense'
        )
        ELSE 0
    END AS commission
FROM transactions t
LEFT JOIN shops m ON m.id = t.shop_id
LEFT JOIN stores st ON st.id = t.store_id
LEFT JOIN categories c ON c.id = t.category_id
LEFT JOIN subcategories s ON s.id = t.subcategory_id
LEFT JOIN wallets a ON a.id = t.wallet_id
LEFT JOIN wallets ta ON ta.id = t.transfer_wallet_id
LEFT JOIN users cb ON cb.id = t.created_by_user_id
LEFT JOIN credit_payments cp ON cp.transaction_id = t.id
WHERE t.user_id = ANY(sqlc.arg('owner_ids')::text[])
  AND ($1 = '' OR t.wallet_id = $2)
  AND ($3 = '' OR t.type = $4)
  AND ($5 = '' OR t.category_id = $6)
  AND ($7 = '' OR t.kind = $8)
  AND ($9 = '' OR t.transaction_date >= $10)
  AND ($11 = '' OR t.transaction_date <= $12)
  AND ($13 = '' OR t.description LIKE '%' || $14 || '%')
  AND ($15 = '' OR t.shop_id = $16)
  AND ($17 = '' OR t.store_id = $18)
  AND ($19 = '' OR EXISTS (
    SELECT 1 FROM transaction_tags tt
    WHERE tt.transaction_id = t.id AND tt.tag_id = $20
  ))
  AND NOT (t.type = 'expense' AND t.transfer_group_id IS NOT NULL)
  -- One journal operation per transfer, unless the list is scoped to a single wallet
  -- (that wallet keeps its own leg). Commission stays inside the transfer.
  AND (
    $21 != ''
    OR t.type != 'transfer'
    OR t.transfer_group_id IS NULL
    OR t.id = (
      SELECT x.id FROM transactions x
      WHERE x.transfer_group_id = t.transfer_group_id
        AND x.type = 'transfer'
      ORDER BY x.created_at ASC, x.id ASC
      LIMIT 1
    )
  )
  AND ($22 = '' OR a.currency = $23)
ORDER BY t.transaction_date ASC, t.created_at ASC
LIMIT $24 OFFSET $25;

-- name: ListRecentTransactions :many
SELECT
    t.id,
    t.user_id,
    t.created_by_user_id,
    COALESCE(cb.display_name, '') AS created_by_display_name,
    t.wallet_id,
    t.type,
    t.kind,
    t.amount,
    t.description,
    t.category_id,
    t.subcategory_id,
    t.transfer_group_id,
    t.transfer_wallet_id,
    t.subscription_id,
    t.shop_id,
    t.store_id,
    t.receipt_import_id,
    t.receipt_item_index,
    t.transaction_date,
    t.created_at,
    t.updated_at,
    m.name AS shop_name,
    m.icon AS shop_icon,
    c.name AS category_name,
    c.icon AS category_icon,
    c.is_system AS category_is_system,
    s.name AS subcategory_name,
    s.icon AS subcategory_icon,
    a.name AS wallet_name,
    a.status AS wallet_status,
    a.currency AS wallet_currency,
    ta.name AS transfer_wallet_name,
    ta.status AS transfer_wallet_status,
    st.name AS store_name,
    CASE
        WHEN t.transfer_group_id IS NULL THEN 0
        WHEN t.id = (
            SELECT x.id FROM transactions x
            WHERE x.transfer_group_id = t.transfer_group_id
              AND x.type = 'transfer'
            ORDER BY x.created_at ASC, x.id ASC
            LIMIT 1
        ) THEN 1
        ELSE 0
    END AS transfer_is_out,
    CASE WHEN cp.id IS NOT NULL THEN 1 ELSE 0 END AS credit_payment_linked,
    CASE
        WHEN t.type = 'transfer' AND t.transfer_group_id IS NOT NULL THEN (
            SELECT CAST(COALESCE(SUM(x.amount), 0) AS BIGINT)
            FROM transactions x
            WHERE x.transfer_group_id = t.transfer_group_id
              AND x.type = 'expense'
        )
        ELSE 0
    END AS commission
FROM transactions t
LEFT JOIN shops m ON m.id = t.shop_id
LEFT JOIN stores st ON st.id = t.store_id
LEFT JOIN categories c ON c.id = t.category_id
LEFT JOIN subcategories s ON s.id = t.subcategory_id
LEFT JOIN wallets a ON a.id = t.wallet_id
LEFT JOIN wallets ta ON ta.id = t.transfer_wallet_id
LEFT JOIN users cb ON cb.id = t.created_by_user_id
LEFT JOIN credit_payments cp ON cp.transaction_id = t.id
WHERE t.user_id = ANY(sqlc.arg('owner_ids')::text[])
  AND NOT (t.type = 'expense' AND t.transfer_group_id IS NOT NULL)
  AND (
    t.type != 'transfer'
    OR t.transfer_group_id IS NULL
    OR t.id = (
      SELECT x.id FROM transactions x
      WHERE x.transfer_group_id = t.transfer_group_id
        AND x.type = 'transfer'
      ORDER BY x.created_at ASC, x.id ASC
      LIMIT 1
    )
  )
ORDER BY t.transaction_date DESC, t.created_at DESC
LIMIT $1;

-- name: SumIncomeManual :one
SELECT CAST(COALESCE(SUM(amount), 0) AS BIGINT) AS total
FROM transactions
WHERE user_id = $1 AND wallet_id = $2 AND type = 'income' AND kind = 'manual'
  AND affects_balance = TRUE AND transaction_date <= $3;

-- name: SumExpenseManual :one
SELECT CAST(COALESCE(SUM(amount), 0) AS BIGINT) AS total
FROM transactions
WHERE user_id = $1 AND wallet_id = $2 AND type = 'expense' AND kind = 'manual'
  AND affects_balance = TRUE AND transaction_date <= $3;

-- name: SumTransferOutManual :one
SELECT CAST(COALESCE(SUM(t.amount), 0) AS BIGINT) AS total
FROM transactions t
WHERE t.user_id = ANY(sqlc.arg('owner_ids')::text[]) AND t.wallet_id = $1 AND t.type = 'transfer' AND t.kind = 'manual'
  AND t.affects_balance = TRUE AND t.transaction_date <= $2
  AND t.transfer_group_id IS NOT NULL
  AND t.id = (
    SELECT x.id FROM transactions x
    WHERE x.transfer_group_id = t.transfer_group_id
      AND x.type = 'transfer'
    ORDER BY x.created_at ASC, x.id ASC
    LIMIT 1
  );

-- name: SumTransferInManual :one
SELECT CAST(COALESCE(SUM(t.amount), 0) AS BIGINT) AS total
FROM transactions t
WHERE t.user_id = ANY(sqlc.arg('owner_ids')::text[]) AND t.wallet_id = $1 AND t.type = 'transfer' AND t.kind = 'manual'
  AND t.affects_balance = TRUE AND t.transaction_date <= $2
  AND t.transfer_group_id IS NOT NULL
  AND t.id = (
    SELECT x.id FROM transactions x
    WHERE x.transfer_group_id = t.transfer_group_id
      AND x.type = 'transfer'
    ORDER BY x.created_at ASC, x.id ASC
    LIMIT 1 OFFSET 1
  );

-- name: SumFutureIncomeInRange :one
SELECT CAST(COALESCE(SUM(amount), 0) AS BIGINT) AS total
FROM transactions
WHERE user_id = $1 AND wallet_id = $2 AND type = 'income' AND kind = 'future'
  AND affects_balance = TRUE AND transaction_date >= $3 AND transaction_date <= $4;

-- name: SumFutureExpenseInRange :one
SELECT CAST(COALESCE(SUM(amount), 0) AS BIGINT) AS total
FROM transactions
WHERE user_id = $1 AND wallet_id = $2 AND type = 'expense' AND kind = 'future'
  AND affects_balance = TRUE AND transaction_date >= $3 AND transaction_date <= $4;

-- name: SumFutureTransferOutInRange :one
SELECT CAST(COALESCE(SUM(t.amount), 0) AS BIGINT) AS total
FROM transactions t
WHERE t.user_id = ANY(sqlc.arg('owner_ids')::text[]) AND t.wallet_id = $1 AND t.type = 'transfer' AND kind = 'future'
  AND t.affects_balance = TRUE AND t.transaction_date >= $2 AND t.transaction_date <= $3
  AND t.transfer_group_id IS NOT NULL
  AND t.id = (
    SELECT x.id FROM transactions x
    WHERE x.transfer_group_id = t.transfer_group_id
      AND x.type = 'transfer'
    ORDER BY x.created_at ASC, x.id ASC
    LIMIT 1
  );

-- name: SumFutureTransferInInRange :one
SELECT CAST(COALESCE(SUM(t.amount), 0) AS BIGINT) AS total
FROM transactions t
WHERE t.user_id = ANY(sqlc.arg('owner_ids')::text[]) AND t.wallet_id = $1 AND t.type = 'transfer' AND kind = 'future'
  AND t.affects_balance = TRUE AND t.transaction_date >= $2 AND t.transaction_date <= $3
  AND t.transfer_group_id IS NOT NULL
  AND t.id = (
    SELECT x.id FROM transactions x
    WHERE x.transfer_group_id = t.transfer_group_id
      AND x.type = 'transfer'
    ORDER BY x.created_at ASC, x.id ASC
    LIMIT 1 OFFSET 1
  );

-- name: HasFutureInMonth :one
SELECT COUNT(*) AS count
FROM transactions
WHERE user_id = $1 AND wallet_id = $2 AND kind = 'future'
  AND transaction_date >= $3 AND transaction_date <= $4;

-- name: UpdateTransferCreatedAt :exec
UPDATE transactions SET created_at = $1 WHERE id = $2 AND user_id = $3;

-- name: UpdateTransferWalletID :exec
UPDATE transactions SET transfer_wallet_id = $1, updated_at = $2 WHERE id = $3 AND user_id = $4;

-- name: GetCategoryByNameAndType :one
SELECT id, name, type, icon, sort_order, is_primary, is_system, created_at
FROM categories
WHERE user_id = $1 AND name = $2 AND type = $3;

-- name: ReassignTransactionsCategoryByFilter :exec
UPDATE transactions
SET category_id = $1, updated_at = $2
WHERE user_id = $3 AND category_id = $4 AND type != $5;

-- name: ReassignTransactionSubcategory :exec
UPDATE transactions
SET subcategory_id = $1, updated_at = $2
WHERE user_id = $3 AND subcategory_id = $4;

-- name: ClearTransactionSubcategoriesByCategory :exec
UPDATE transactions
SET subcategory_id = NULL, updated_at = $1
WHERE user_id = $2 AND category_id = $3 AND type = 'transfer';

-- name: SumIncomeManualByUser :many
SELECT wallet_id, CAST(COALESCE(SUM(amount), 0) AS BIGINT) AS total
FROM transactions
WHERE user_id = $1 AND type = 'income' AND kind = 'manual'
  AND affects_balance = TRUE AND transaction_date <= $2
GROUP BY wallet_id;

-- name: SumExpenseManualByUser :many
SELECT wallet_id, CAST(COALESCE(SUM(amount), 0) AS BIGINT) AS total
FROM transactions
WHERE user_id = $1 AND type = 'expense' AND kind = 'manual'
  AND affects_balance = TRUE AND transaction_date <= $2
GROUP BY wallet_id;

-- name: SumAppliedCreditExpenseAfterCutoff :many
-- Applied credit payments stay in the current balance when only the clock
-- moves later the same local day. A later calendar day stays outside.
SELECT t.wallet_id, CAST(COALESCE(SUM(t.amount), 0) AS BIGINT) AS total
FROM transactions t
INNER JOIN credit_payments cp ON cp.transaction_id = t.id AND cp.is_applied = TRUE
WHERE t.user_id = sqlc.arg('user_id')
  AND t.type = 'expense'
  AND t.kind = 'manual'
  AND t.affects_balance = TRUE
  AND t.transaction_date > sqlc.arg('cutoff')
  AND t.transaction_date <= sqlc.arg('day_end')
GROUP BY t.wallet_id;

-- name: SumTransferOutManualByUser :many
SELECT wallet_id, CAST(COALESCE(SUM(amount), 0) AS BIGINT) AS total
FROM (
    SELECT
        t.wallet_id,
        t.amount,
        ROW_NUMBER() OVER (
            PARTITION BY t.transfer_group_id
            ORDER BY t.created_at ASC, t.id ASC
        ) AS leg
    FROM transactions t
    WHERE t.user_id = ANY(sqlc.arg('owner_ids')::text[]) AND t.type = 'transfer' AND t.kind = 'manual'
      AND t.affects_balance = TRUE AND t.transaction_date <= $1
      AND t.transfer_group_id IS NOT NULL
) ranked
WHERE leg = 1
GROUP BY wallet_id;

-- name: SumTransferInManualByUser :many
SELECT wallet_id, CAST(COALESCE(SUM(amount), 0) AS BIGINT) AS total
FROM (
    SELECT
        t.wallet_id,
        t.amount,
        ROW_NUMBER() OVER (
            PARTITION BY t.transfer_group_id
            ORDER BY t.created_at ASC, t.id ASC
        ) AS leg
    FROM transactions t
    WHERE t.user_id = ANY(sqlc.arg('owner_ids')::text[]) AND t.type = 'transfer' AND t.kind = 'manual'
      AND t.affects_balance = TRUE AND t.transaction_date <= $1
      AND t.transfer_group_id IS NOT NULL
) ranked
WHERE leg = 2
GROUP BY wallet_id;

-- name: SumFutureIncomeByUser :many
SELECT wallet_id, CAST(COALESCE(SUM(amount), 0) AS BIGINT) AS total
FROM transactions
WHERE user_id = $1 AND type = 'income' AND kind = 'future'
  AND affects_balance = TRUE AND transaction_date >= $2 AND transaction_date <= $3
GROUP BY wallet_id;

-- name: SumFutureExpenseByUser :many
SELECT wallet_id, CAST(COALESCE(SUM(amount), 0) AS BIGINT) AS total
FROM transactions
WHERE user_id = $1 AND type = 'expense' AND kind = 'future'
  AND affects_balance = TRUE AND transaction_date >= $2 AND transaction_date <= $3
GROUP BY wallet_id;

-- name: SumFutureTransferOutByUser :many
SELECT wallet_id, CAST(COALESCE(SUM(amount), 0) AS BIGINT) AS total
FROM (
    SELECT
        t.wallet_id,
        t.amount,
        ROW_NUMBER() OVER (
            PARTITION BY t.transfer_group_id
            ORDER BY t.created_at ASC, t.id ASC
        ) AS leg
    FROM transactions t
    WHERE t.user_id = ANY(sqlc.arg('owner_ids')::text[]) AND t.type = 'transfer' AND t.kind = 'future'
      AND t.affects_balance = TRUE AND t.transaction_date >= $1 AND t.transaction_date <= $2
      AND t.transfer_group_id IS NOT NULL
) ranked
WHERE leg = 1
GROUP BY wallet_id;

-- name: SumFutureTransferInByUser :many
SELECT wallet_id, CAST(COALESCE(SUM(amount), 0) AS BIGINT) AS total
FROM (
    SELECT
        t.wallet_id,
        t.amount,
        ROW_NUMBER() OVER (
            PARTITION BY t.transfer_group_id
            ORDER BY t.created_at ASC, t.id ASC
        ) AS leg
    FROM transactions t
    WHERE t.user_id = ANY(sqlc.arg('owner_ids')::text[]) AND t.type = 'transfer' AND t.kind = 'future'
      AND t.affects_balance = TRUE AND t.transaction_date >= $1 AND t.transaction_date <= $2
      AND t.transfer_group_id IS NOT NULL
) ranked
WHERE leg = 2
GROUP BY wallet_id;

-- name: WalletsWithFutureInMonth :many
SELECT DISTINCT wallet_id
FROM transactions
WHERE user_id = $1 AND kind = 'future'
  AND transaction_date >= $2 AND transaction_date <= $3;

-- name: CountInboxTransactions :one
SELECT COUNT(*) AS count
FROM transactions t
WHERE t.user_id = ANY(sqlc.arg('owner_ids')::text[])
  AND t.type IN ('income', 'expense')
  AND t.category_id IS NULL
  AND NOT (t.type = 'expense' AND t.transfer_group_id IS NOT NULL);

-- name: ListInboxTransactionsDateDesc :many
SELECT
    t.id,
    t.user_id,
    t.created_by_user_id,
    COALESCE(cb.display_name, '') AS created_by_display_name,
    t.wallet_id,
    t.type,
    t.kind,
    t.amount,
    t.description,
    t.category_id,
    t.subcategory_id,
    t.transfer_group_id,
    t.transfer_wallet_id,
    t.subscription_id,
    t.shop_id,
    t.store_id,
    t.receipt_import_id,
    t.receipt_item_index,
    t.transaction_date,
    t.created_at,
    t.updated_at,
    m.name AS shop_name,
    m.icon AS shop_icon,
    c.name AS category_name,
    c.icon AS category_icon,
    c.is_system AS category_is_system,
    s.name AS subcategory_name,
    s.icon AS subcategory_icon,
    a.name AS wallet_name,
    a.status AS wallet_status,
    a.currency AS wallet_currency,
    ta.name AS transfer_wallet_name,
    ta.status AS transfer_wallet_status,
    st.name AS store_name,
    0 AS transfer_is_out,
    CASE WHEN cp.id IS NOT NULL THEN 1 ELSE 0 END AS credit_payment_linked,
    0 AS commission
FROM transactions t
LEFT JOIN shops m ON m.id = t.shop_id
LEFT JOIN stores st ON st.id = t.store_id
LEFT JOIN categories c ON c.id = t.category_id
LEFT JOIN subcategories s ON s.id = t.subcategory_id
LEFT JOIN wallets a ON a.id = t.wallet_id
LEFT JOIN wallets ta ON ta.id = t.transfer_wallet_id
LEFT JOIN users cb ON cb.id = t.created_by_user_id
LEFT JOIN credit_payments cp ON cp.transaction_id = t.id
WHERE t.user_id = ANY(sqlc.arg('owner_ids')::text[])
  AND t.type IN ('income', 'expense')
  AND t.category_id IS NULL
  AND NOT (t.type = 'expense' AND t.transfer_group_id IS NOT NULL)
ORDER BY t.transaction_date DESC, t.created_at DESC
LIMIT $1 OFFSET $2;

-- name: ListInboxTransactionsDateAsc :many
SELECT
    t.id,
    t.user_id,
    t.created_by_user_id,
    COALESCE(cb.display_name, '') AS created_by_display_name,
    t.wallet_id,
    t.type,
    t.kind,
    t.amount,
    t.description,
    t.category_id,
    t.subcategory_id,
    t.transfer_group_id,
    t.transfer_wallet_id,
    t.subscription_id,
    t.shop_id,
    t.store_id,
    t.receipt_import_id,
    t.receipt_item_index,
    t.transaction_date,
    t.created_at,
    t.updated_at,
    m.name AS shop_name,
    m.icon AS shop_icon,
    c.name AS category_name,
    c.icon AS category_icon,
    c.is_system AS category_is_system,
    s.name AS subcategory_name,
    s.icon AS subcategory_icon,
    a.name AS wallet_name,
    a.status AS wallet_status,
    a.currency AS wallet_currency,
    ta.name AS transfer_wallet_name,
    ta.status AS transfer_wallet_status,
    st.name AS store_name,
    0 AS transfer_is_out,
    CASE WHEN cp.id IS NOT NULL THEN 1 ELSE 0 END AS credit_payment_linked,
    0 AS commission
FROM transactions t
LEFT JOIN shops m ON m.id = t.shop_id
LEFT JOIN stores st ON st.id = t.store_id
LEFT JOIN categories c ON c.id = t.category_id
LEFT JOIN subcategories s ON s.id = t.subcategory_id
LEFT JOIN wallets a ON a.id = t.wallet_id
LEFT JOIN wallets ta ON ta.id = t.transfer_wallet_id
LEFT JOIN users cb ON cb.id = t.created_by_user_id
LEFT JOIN credit_payments cp ON cp.transaction_id = t.id
WHERE t.user_id = ANY(sqlc.arg('owner_ids')::text[])
  AND t.type IN ('income', 'expense')
  AND t.category_id IS NULL
  AND NOT (t.type = 'expense' AND t.transfer_group_id IS NOT NULL)
ORDER BY t.transaction_date ASC, t.created_at ASC
LIMIT $1 OFFSET $2;
