-- name: ListDebtorsByUser :many
SELECT id, user_id, name, created_at
FROM debtors
WHERE user_id = ANY(sqlc.arg('owner_ids')::text[])
ORDER BY lower(name) ASC;

-- name: GetDebtorByID :one
SELECT id, user_id, name, created_at
FROM debtors
WHERE id = sqlc.arg('id') AND user_id = ANY(sqlc.arg('owner_ids')::text[]);

-- name: GetDebtorByName :one
SELECT id, user_id, name, created_at
FROM debtors
WHERE user_id = sqlc.arg('user_id') AND lower(name) = lower(sqlc.arg('name'));

-- name: InsertDebtor :exec
INSERT INTO debtors (id, user_id, name, created_at)
VALUES ($1, $2, $3, $4);

-- name: UpdateDebtorName :execrows
UPDATE debtors
SET name = $1
WHERE id = $2 AND user_id = $3;

-- name: DeleteDebtor :execrows
DELETE FROM debtors
WHERE id = $1 AND user_id = $2;

-- name: CountActiveDebtsByDebtor :one
SELECT COUNT(*) FROM debts
WHERE debtor_id = $1 AND user_id = $2 AND is_settled = FALSE;

-- name: CountActiveDebtsByDebtorAndDirection :one
SELECT COUNT(*) FROM debts
WHERE debtor_id = $1 AND user_id = $2 AND is_settled = FALSE AND direction = $3;

-- name: ListActiveDebtsByUser :many
SELECT
    d.id,
    d.user_id,
    d.debtor_id,
    dt.name AS debtor_name,
    d.direction,
    d.amount,
    d.affects_balance,
    d.debt_date,
    d.due_date,
    d.description,
    d.transaction_id,
    d.is_settled,
    d.settled_at,
    d.created_at,
    d.currency,
    tx.wallet_id AS open_wallet_id,
    acc.name AS open_wallet_name
FROM debts d
JOIN debtors dt ON dt.id = d.debtor_id
LEFT JOIN debt_transactions dtx_open ON dtx_open.debt_id = d.id AND dtx_open.role = 'open'
LEFT JOIN transactions tx ON tx.id = COALESCE(dtx_open.transaction_id, d.transaction_id) AND tx.user_id = d.user_id
LEFT JOIN wallets acc ON acc.id = tx.wallet_id
WHERE d.user_id = ANY(sqlc.arg('owner_ids')::text[]) AND d.is_settled = FALSE
ORDER BY d.debt_date DESC, d.created_at DESC;

-- name: ListSettledDebtsByUser :many
SELECT
    d.id,
    d.user_id,
    d.debtor_id,
    dt.name AS debtor_name,
    d.direction,
    d.amount,
    d.affects_balance,
    d.debt_date,
    d.due_date,
    d.description,
    d.transaction_id,
    d.is_settled,
    d.settled_at,
    d.created_at,
    d.currency,
    tx.wallet_id AS open_wallet_id,
    acc.name AS open_wallet_name
FROM debts d
JOIN debtors dt ON dt.id = d.debtor_id
LEFT JOIN debt_transactions dtx_open ON dtx_open.debt_id = d.id AND dtx_open.role = 'open'
LEFT JOIN transactions tx ON tx.id = COALESCE(dtx_open.transaction_id, d.transaction_id) AND tx.user_id = d.user_id
LEFT JOIN wallets acc ON acc.id = tx.wallet_id
WHERE d.user_id = ANY(sqlc.arg('owner_ids')::text[]) AND d.is_settled = TRUE
ORDER BY d.settled_at DESC, d.created_at DESC;

-- name: ListAllDebtsByUser :many
SELECT
    d.id,
    d.user_id,
    d.debtor_id,
    dt.name AS debtor_name,
    d.direction,
    d.amount,
    d.affects_balance,
    d.debt_date,
    d.due_date,
    d.description,
    d.transaction_id,
    d.is_settled,
    d.settled_at,
    d.created_at,
    d.currency,
    tx.wallet_id AS open_wallet_id,
    acc.name AS open_wallet_name
FROM debts d
JOIN debtors dt ON dt.id = d.debtor_id
LEFT JOIN debt_transactions dtx_open ON dtx_open.debt_id = d.id AND dtx_open.role = 'open'
LEFT JOIN transactions tx ON tx.id = COALESCE(dtx_open.transaction_id, d.transaction_id) AND tx.user_id = d.user_id
LEFT JOIN wallets acc ON acc.id = tx.wallet_id
WHERE d.user_id = ANY(sqlc.arg('owner_ids')::text[])
ORDER BY d.is_settled ASC, d.debt_date DESC, d.created_at DESC;

-- name: GetDebtByID :one
SELECT
    d.id,
    d.user_id,
    d.debtor_id,
    dt.name AS debtor_name,
    d.direction,
    d.amount,
    d.affects_balance,
    d.debt_date,
    d.due_date,
    d.description,
    d.transaction_id,
    d.is_settled,
    d.settled_at,
    d.created_at,
    d.currency,
    tx.wallet_id AS open_wallet_id,
    acc.name AS open_wallet_name
FROM debts d
JOIN debtors dt ON dt.id = d.debtor_id
LEFT JOIN debt_transactions dtx_open ON dtx_open.debt_id = d.id AND dtx_open.role = 'open'
LEFT JOIN transactions tx ON tx.id = COALESCE(dtx_open.transaction_id, d.transaction_id) AND tx.user_id = d.user_id
LEFT JOIN wallets acc ON acc.id = tx.wallet_id
WHERE d.id = sqlc.arg('id') AND d.user_id = ANY(sqlc.arg('owner_ids')::text[]);

-- name: InsertDebt :exec
INSERT INTO debts (
    id, user_id, debtor_id, direction, amount, affects_balance,
    debt_date, due_date, description, transaction_id, is_settled, settled_at, created_at, currency
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14);

-- name: SettleDebt :execrows
UPDATE debts
SET is_settled = TRUE, settled_at = $1
WHERE id = $2 AND user_id = $3 AND is_settled = FALSE;

-- name: ReduceDebtAmount :execrows
UPDATE debts
SET amount = $1
WHERE id = $2 AND user_id = $3 AND is_settled = FALSE;

-- name: UpdateDebtAmount :execrows
UPDATE debts
SET amount = $1
WHERE id = $2 AND user_id = $3;

-- name: ReopenDebt :execrows
UPDATE debts
SET is_settled = FALSE, settled_at = NULL
WHERE id = $1 AND user_id = $2 AND is_settled = TRUE;

-- name: UpdateDebtTransactionID :exec
UPDATE debts SET transaction_id = $1 WHERE id = $2 AND user_id = $3;

-- name: ClearDebtTransactionLink :exec
UPDATE debts
SET transaction_id = NULL, affects_balance = FALSE
WHERE transaction_id = $1 AND user_id = $2;

-- name: ClearDebtTransactionLinkByDebtID :exec
UPDATE debts
SET transaction_id = NULL, affects_balance = FALSE
WHERE id = $1 AND user_id = $2;

-- name: InsertDebtTransactionLink :exec
INSERT INTO debt_transactions (debt_id, transaction_id, role)
VALUES ($1, $2, $3);

-- name: DeleteDebtTransactionLink :exec
DELETE FROM debt_transactions
WHERE transaction_id = $1;

-- name: ListDebtLinksByUser :many
SELECT dtx.debt_id, dtx.transaction_id, dtx.role
FROM debt_transactions dtx
INNER JOIN debts d ON d.id = dtx.debt_id
WHERE d.user_id = $1
ORDER BY dtx.debt_id, dtx.role;

-- name: ListTransactionIDsByDebt :many
SELECT transaction_id
FROM debt_transactions
WHERE debt_id = $1;

-- name: ListTransactionIDsByDebtor :many
SELECT dtx.transaction_id
FROM debt_transactions dtx
INNER JOIN debts d ON d.id = dtx.debt_id
INNER JOIN transactions t ON t.id = dtx.transaction_id
WHERE d.user_id = $1 AND d.debtor_id = $2
GROUP BY dtx.transaction_id
ORDER BY MAX(t.transaction_date) DESC, MAX(t.created_at) DESC;

-- name: CountSettleLinksByDebt :one
SELECT COUNT(*)
FROM debt_transactions
WHERE debt_id = $1 AND role = 'settle';

-- name: CountDebtLinksByDebt :one
SELECT COUNT(*)
FROM debt_transactions
WHERE debt_id = $1;

-- name: SumSettleTxAmountsByDebtExcluding :one
SELECT CAST(COALESCE(SUM(t.amount), 0) AS BIGINT)
FROM debt_transactions dtx
INNER JOIN transactions t ON t.id = dtx.transaction_id AND t.user_id = sqlc.arg('user_id')
WHERE dtx.debt_id = sqlc.arg('debt_id') AND dtx.role = 'settle'
  AND dtx.transaction_id != sqlc.arg('exclude_tx_id');

-- name: GetDebtLinkByTransactionID :one
SELECT debt_id, role
FROM debt_transactions
WHERE transaction_id = $1;

-- name: DeleteDebt :execrows
DELETE FROM debts WHERE id = $1 AND user_id = $2;

-- name: ListDebtsByDebtor :many
SELECT
    d.id,
    d.user_id,
    d.debtor_id,
    dt.name AS debtor_name,
    d.direction,
    d.amount,
    d.affects_balance,
    d.debt_date,
    d.due_date,
    d.description,
    d.transaction_id,
    d.is_settled,
    d.settled_at,
    d.created_at,
    d.currency,
    tx.wallet_id AS open_wallet_id,
    acc.name AS open_wallet_name
FROM debts d
JOIN debtors dt ON dt.id = d.debtor_id
LEFT JOIN debt_transactions dtx_open ON dtx_open.debt_id = d.id AND dtx_open.role = 'open'
LEFT JOIN transactions tx ON tx.id = COALESCE(dtx_open.transaction_id, d.transaction_id) AND tx.user_id = d.user_id
LEFT JOIN wallets acc ON acc.id = tx.wallet_id
WHERE d.user_id = $1 AND d.debtor_id = $2
ORDER BY d.is_settled ASC, d.debt_date DESC, d.created_at DESC;

-- name: ListActiveDebtsForSummary :many
SELECT direction, amount, due_date, currency
FROM debts
WHERE is_settled = FALSE AND user_id = ANY(sqlc.arg('owner_ids')::text[]);
