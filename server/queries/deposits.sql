-- name: InsertDeposit :exec
INSERT INTO deposits (
    wallet_id, opened_on, target_amount, target_date,
    interest_rate, interest_period, interest_anchor, interest_time_local,
    alert_at_percent, created_at, updated_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11);

-- name: UpdateDeposit :exec
UPDATE deposits
SET opened_on = $1,
    target_amount = $2,
    target_date = $3,
    interest_rate = $4,
    interest_period = $5,
    interest_anchor = $6,
    interest_time_local = $7,
    alert_at_percent = $8,
    updated_at = $9
WHERE wallet_id = $10;

-- name: GetDepositWallet :one
SELECT initial_balance, current_balance, user_id, status, type
FROM wallets
WHERE id = $1;

-- name: GetDeposit :one
SELECT wallet_id, opened_on, target_amount, target_date,
       interest_rate, interest_period, interest_anchor, interest_time_local,
       alert_at_percent, goal_notified_mask, created_at, updated_at
FROM deposits
WHERE wallet_id = $1;

-- name: ListDepositsByWalletIDs :many
SELECT wallet_id, opened_on, target_amount, target_date,
       interest_rate, interest_period, interest_anchor, interest_time_local,
       alert_at_percent, goal_notified_mask, created_at, updated_at
FROM deposits
WHERE wallet_id = ANY(sqlc.arg('wallet_ids')::text[]);

-- name: ListActiveInterestDeposits :many
SELECT d.wallet_id, d.opened_on, d.target_amount, d.target_date,
       d.interest_rate, d.interest_period, d.interest_anchor, d.interest_time_local,
       d.alert_at_percent, d.goal_notified_mask, d.created_at, d.updated_at,
       w.user_id, w.currency, w.current_balance, w.initial_balance, w.name
FROM deposits d
JOIN wallets w ON w.id = d.wallet_id
WHERE w.status = 'active'
  AND w.type = 'deposit'
  AND d.interest_rate IS NOT NULL
  AND d.interest_rate > 0
  AND d.interest_period IS NOT NULL;

-- name: ListActiveGoalDeposits :many
SELECT d.wallet_id, d.opened_on, d.target_amount, d.target_date,
       d.interest_rate, d.interest_period, d.interest_anchor, d.interest_time_local,
       d.alert_at_percent, d.goal_notified_mask, d.created_at, d.updated_at,
       w.user_id, w.currency, w.current_balance, w.name
FROM deposits d
JOIN wallets w ON w.id = d.wallet_id
WHERE w.status = 'active'
  AND w.type = 'deposit'
  AND d.target_amount IS NOT NULL
  AND d.target_amount > 0;

-- name: SetDepositGoalNotifiedMask :exec
UPDATE deposits
SET goal_notified_mask = $1, updated_at = $2
WHERE wallet_id = $3;

-- name: InsertDepositRateHistory :exec
INSERT INTO deposit_rate_history (
    id, wallet_id, interest_rate, interest_period, interest_anchor, effective_from, created_at
) VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: ListDepositRateHistory :many
SELECT id, wallet_id, interest_rate, interest_period, interest_anchor, effective_from, created_at
FROM deposit_rate_history
WHERE wallet_id = $1
ORDER BY effective_from ASC, created_at ASC;

-- name: UpdateDepositRateHistoryFrom :exec
UPDATE deposit_rate_history
SET effective_from = $1
WHERE wallet_id = $2 AND effective_from = $3;

-- name: InsertDepositAccrual :exec
INSERT INTO deposit_interest_accruals (
    id, wallet_id, transaction_id, period_from, period_to,
    calculated_amount, posted_amount, skipped, created_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: SumDepositInterestReceived :one
SELECT COALESCE(SUM(posted_amount), 0)::bigint AS total
FROM deposit_interest_accruals
WHERE wallet_id = $1
  AND skipped = FALSE
  AND transaction_id IS NOT NULL;

-- name: ListDepositAccruals :many
SELECT id, wallet_id, transaction_id, period_from, period_to,
       calculated_amount, posted_amount, skipped, created_at
FROM deposit_interest_accruals
WHERE wallet_id = $1
ORDER BY period_from ASC, period_to ASC;

-- name: GetDepositAccrualByTx :one
SELECT id, wallet_id, transaction_id, period_from, period_to,
       calculated_amount, posted_amount, skipped, created_at
FROM deposit_interest_accruals
WHERE transaction_id = $1;

-- name: ListDepositAccrualTxIDs :many
SELECT transaction_id
FROM deposit_interest_accruals
WHERE wallet_id = ANY(sqlc.arg('wallet_ids')::text[])
  AND transaction_id IS NOT NULL
  AND skipped = FALSE;

-- name: ListDepositAccrualsByTxIDs :many
SELECT id, wallet_id, transaction_id, period_from, period_to,
       calculated_amount, posted_amount, skipped, created_at
FROM deposit_interest_accruals
WHERE transaction_id = ANY(sqlc.arg('tx_ids')::text[])
  AND skipped = FALSE;

-- name: UpdateDepositAccrualPosted :exec
UPDATE deposit_interest_accruals
SET posted_amount = $1
WHERE id = $2;

-- name: MarkDepositAccrualSkipped :exec
UPDATE deposit_interest_accruals
SET skipped = TRUE, transaction_id = NULL, posted_amount = 0
WHERE id = $1;

-- name: CountOverlappingDepositAccruals :one
SELECT COUNT(*) AS count
FROM deposit_interest_accruals
WHERE wallet_id = $1
  AND skipped = FALSE
  AND period_from <= $3
  AND period_to >= $2;

-- name: CountCoveredDepositAccruals :one
SELECT COUNT(*) AS count
FROM deposit_interest_accruals
WHERE wallet_id = $1
  AND period_from <= $3
  AND period_to >= $2;

-- name: EarliestDepositOpDate :one
SELECT COALESCE(MIN(transaction_date)::text, '')::text AS min_date
FROM transactions
WHERE wallet_id = $1;

-- name: ListDepositBalanceEvents :many
SELECT id, type, amount, transaction_date, transfer_group_id, created_at
FROM transactions
WHERE wallet_id = $1
  AND affects_balance = TRUE
  AND kind = 'manual'
ORDER BY transaction_date ASC, created_at ASC;

-- name: TransferGroupOutCreatedAt :one
SELECT MIN(created_at)::text AS created_at
FROM transactions
WHERE transfer_group_id = $1 AND type = 'transfer';
