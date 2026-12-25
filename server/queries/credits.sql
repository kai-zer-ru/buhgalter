-- name: ListCreditsByUser :many
SELECT
    c.id,
    c.user_id,
    c.name,
    c.credit_kind,
    c.principal_amount,
    c.property_price,
    c.down_payment,
    c.down_payment_affects_balance,
    c.down_payment_transaction_id,
    c.principal_affects_balance,
    c.principal_transaction_id,
    c.issue_date,
    c.term_months,
    c.interest_rate,
    c.payment_interval,
    c.paid_amount,
    c.monthly_payment,
    c.debit_wallet_id,
    a.name AS debit_wallet_name,
    c.debit_time_local,
    c.bank_id,
    c.bank_id_locked,
    b.name AS bank_name,
    c.added_retroactively,
    c.recorded_at,
    c.status,
    c.closed_at,
    c.created_at,
    c.updated_at
FROM credits c
JOIN wallets a ON a.id = c.debit_wallet_id
LEFT JOIN banks b ON b.id = c.bank_id
WHERE c.user_id = ANY(sqlc.arg('owner_ids')::text[])
  AND ($1 = '' OR c.status = $2)
ORDER BY c.status ASC, c.issue_date DESC, c.created_at DESC;

-- name: GetCreditByID :one
SELECT
    c.id,
    c.user_id,
    c.name,
    c.credit_kind,
    c.principal_amount,
    c.property_price,
    c.down_payment,
    c.down_payment_affects_balance,
    c.down_payment_transaction_id,
    c.principal_affects_balance,
    c.principal_transaction_id,
    c.issue_date,
    c.term_months,
    c.interest_rate,
    c.payment_interval,
    c.paid_amount,
    c.monthly_payment,
    c.debit_wallet_id,
    a.name AS debit_wallet_name,
    c.debit_time_local,
    c.bank_id,
    c.bank_id_locked,
    b.name AS bank_name,
    c.added_retroactively,
    c.recorded_at,
    c.status,
    c.closed_at,
    c.created_at,
    c.updated_at
FROM credits c
JOIN wallets a ON a.id = c.debit_wallet_id
LEFT JOIN banks b ON b.id = c.bank_id
WHERE c.id = sqlc.arg('id') AND c.user_id = ANY(sqlc.arg('owner_ids')::text[]);

-- name: InsertCredit :exec
INSERT INTO credits (
    id, user_id, name, credit_kind, principal_amount, property_price, down_payment,
    down_payment_affects_balance, down_payment_transaction_id,
    principal_affects_balance, principal_transaction_id,
    issue_date, term_months, interest_rate,
    payment_interval, paid_amount, monthly_payment, debit_wallet_id,
    debit_time_local, bank_id, bank_id_locked,
    added_retroactively, recorded_at, status, closed_at, created_at, updated_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25, $26, $27);

-- name: UpdateCredit :execrows
UPDATE credits
SET
    name = $1,
    monthly_payment = $2,
    debit_wallet_id = $3,
    debit_time_local = $4,
    bank_id = $5,
    bank_id_locked = $6,
    updated_at = $7
WHERE id = $8 AND user_id = $9 AND status = 'active';

-- name: UpdateCreditPaidAmount :exec
UPDATE credits
SET paid_amount = $1, updated_at = $2
WHERE id = $3 AND user_id = $4;

-- name: SetCreditDownPaymentTransaction :exec
UPDATE credits
SET down_payment_transaction_id = $1
WHERE id = $2 AND user_id = $3;

-- name: SetCreditPrincipalTransaction :exec
UPDATE credits
SET principal_transaction_id = $1
WHERE id = $2 AND user_id = $3;

-- name: ClearCreditLinkedTransactions :exec
UPDATE credits
SET down_payment_transaction_id = NULL, principal_transaction_id = NULL, updated_at = $1
WHERE id = $2 AND user_id = $3;

-- name: CloseCredit :execrows
UPDATE credits
SET status = 'closed', closed_at = $1, updated_at = $2
WHERE id = $3 AND user_id = $4 AND status = 'active';

-- name: DeleteCredit :execrows
DELETE FROM credits WHERE id = $1 AND user_id = $2;

-- name: ListCreditPayments :many
SELECT
    cp.id,
    cp.credit_id,
    cp.transaction_id,
    cp.amount,
    cp.payment_date,
    cp.kind,
    cp.is_applied,
    cp.exclude_from_stats,
    cp.created_at,
    t.kind AS transaction_kind
FROM credit_payments cp
LEFT JOIN transactions t ON t.id = cp.transaction_id
WHERE cp.credit_id = $1
ORDER BY cp.payment_date ASC, cp.created_at ASC;

-- name: GetCreditPaymentByID :one
SELECT
    id, credit_id, transaction_id, amount, payment_date, kind,
    is_applied, exclude_from_stats, created_at
FROM credit_payments
WHERE id = $1 AND credit_id = $2;

-- name: InsertCreditPayment :exec
INSERT INTO credit_payments (
    id, credit_id, transaction_id, amount, payment_date, kind,
    is_applied, exclude_from_stats, created_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: ApplyCreditPayment :execrows
UPDATE credit_payments
SET is_applied = TRUE, kind = $1, transaction_id = $2
WHERE id = $3 AND credit_id = $4 AND is_applied = FALSE;

-- name: ApplyScheduledPayment :execrows
UPDATE credit_payments
SET transaction_id = $1, is_applied = TRUE, payment_date = $2, amount = $3
WHERE id = $4 AND credit_id = $5 AND kind = 'scheduled' AND is_applied = FALSE;

-- name: MarkCreditPaymentApplied :execrows
UPDATE credit_payments
SET is_applied = TRUE
WHERE id = $1 AND credit_id = $2 AND is_applied = FALSE AND transaction_id IS NOT NULL;

-- name: DeleteUnappliedScheduledOnDate :execrows
DELETE FROM credit_payments
WHERE credit_id = $1
  AND kind = 'scheduled'
  AND is_applied = FALSE
  AND payment_date = $2;

-- name: DeleteUnappliedCreditPayments :execrows
DELETE FROM credit_payments
WHERE credit_id = $1 AND is_applied = FALSE;

-- name: DeleteCreditPaymentsByCredit :exec
DELETE FROM credit_payments WHERE credit_id = $1;

-- name: CountAppliedCreditPayments :one
SELECT COUNT(*) FROM credit_payments
WHERE credit_id = $1 AND is_applied = TRUE;

-- name: CountCreditPayments :one
SELECT COUNT(*) FROM credit_payments WHERE credit_id = $1;

-- name: ListDueCreditPayments :many
SELECT
    cp.id,
    cp.credit_id,
    cp.transaction_id,
    cp.amount,
    cp.payment_date,
    cp.kind,
    cp.is_applied,
    cp.exclude_from_stats,
    cp.created_at,
    c.user_id,
    c.name AS credit_name,
    c.debit_wallet_id,
    c.debit_time_local,
    c.status AS credit_status
FROM credit_payments cp
JOIN credits c ON c.id = cp.credit_id
WHERE cp.is_applied = FALSE
  AND cp.kind = 'scheduled'
  AND c.status = 'active'
  AND cp.payment_date <= $1
ORDER BY cp.payment_date ASC;

-- name: HasPaymentOnDate :one
SELECT COUNT(*) FROM credit_payments
WHERE credit_id = $1
  AND payment_date = $2
  AND is_applied = TRUE
  AND kind IN ('early', 'auto', 'retroactive');

-- name: ListCreditPaymentTransactionIDs :many
SELECT transaction_id FROM credit_payments
WHERE credit_id = $1 AND transaction_id IS NOT NULL;

-- name: UnlinkCreditPaymentTransactions :exec
UPDATE credit_payments SET transaction_id = NULL WHERE credit_id = $1;

-- name: GetCreditPaymentLinkByTransactionID :one
SELECT
    cp.id AS payment_id,
    cp.credit_id,
    cp.amount AS payment_amount,
    cp.kind AS payment_kind,
    cp.is_applied AS payment_is_applied,
    c.paid_amount,
    c.status AS credit_status
FROM credit_payments cp
JOIN credits c ON c.id = cp.credit_id
WHERE cp.transaction_id = sqlc.arg('transaction_id') AND c.user_id = ANY(sqlc.arg('owner_ids')::text[]);

-- name: GetCreditPaymentForUser :one
SELECT
    cp.id,
    cp.credit_id,
    cp.transaction_id,
    cp.amount,
    cp.payment_date,
    cp.kind,
    cp.is_applied,
    c.paid_amount,
    c.status AS credit_status
FROM credit_payments cp
JOIN credits c ON c.id = cp.credit_id
WHERE cp.id = sqlc.arg('id') AND cp.credit_id = sqlc.arg('credit_id') AND c.user_id = ANY(sqlc.arg('owner_ids')::text[]);

-- name: UpdateScheduledCreditPaymentAmount :execrows
UPDATE credit_payments
SET amount = $1
WHERE id = $2 AND credit_id = $3 AND is_applied = FALSE AND kind = 'scheduled';

-- name: DeleteCreditPaymentByID :execrows
DELETE FROM credit_payments
WHERE id = $1 AND credit_id = $2;

-- name: RevertCreditPaymentLink :execrows
UPDATE credit_payments
SET transaction_id = NULL, is_applied = FALSE, kind = 'scheduled'
WHERE id = $1 AND credit_id = $2 AND transaction_id = $3 AND is_applied = TRUE;

-- name: ReopenCredit :execrows
UPDATE credits
SET status = 'active', closed_at = NULL, updated_at = $1
WHERE id = $2 AND user_id = $3 AND status = 'closed';

-- name: UpdateFutureTransactionAmount :execrows
UPDATE transactions
SET amount = $1, updated_at = $2
WHERE id = $3 AND user_id = $4 AND kind = 'future';

-- name: UpdateFutureTransactionWallet :execrows
UPDATE transactions
SET wallet_id = $1, updated_at = $2
WHERE id = $3 AND user_id = $4 AND kind = 'future';

-- name: ListActiveCreditsForScheduleRepair :many
SELECT id, user_id, principal_amount, issue_date, term_months, interest_rate,
       payment_interval, monthly_payment, added_retroactively, credit_kind
FROM credits
WHERE status = 'active' AND payment_interval != 'manual';

-- name: BackdateFirstUnappliedScheduledPayment :execrows
UPDATE credit_payments SET payment_date = utc_yesterday_text()
WHERE id = (
    SELECT cp2.id FROM credit_payments cp2
    WHERE cp2.credit_id = $1 AND cp2.is_applied = FALSE AND cp2.kind = 'scheduled' LIMIT 1
);

-- name: CreditPaymentsUnappliedByUser :many
SELECT cp.id, cp.credit_id, c.name AS credit_name, c.debit_wallet_id, cp.amount, cp.payment_date, a.currency AS wallet_currency
FROM credit_payments cp
JOIN credits c ON c.id = cp.credit_id
JOIN wallets a ON a.id = c.debit_wallet_id
WHERE cp.is_applied = FALSE AND cp.kind = 'scheduled'
  AND c.status = 'active' AND c.user_id = $1;

-- name: CreditPaymentsUnappliedScheduledInMonth :many
SELECT c.debit_wallet_id, cp.amount
FROM credit_payments cp
JOIN credits c ON c.id = cp.credit_id
WHERE cp.is_applied = FALSE AND cp.kind = 'scheduled'
  AND c.status = 'active' AND c.user_id = $1
  AND cp.payment_date >= $2 AND cp.payment_date <= $3;

-- name: ListUsersWithLinkedCreditPayments :many
SELECT DISTINCT c.user_id
FROM credits c
JOIN credit_payments cp ON cp.credit_id = c.id
WHERE cp.transaction_id IS NOT NULL;

-- name: RelinkCreditPaymentExpenseCategories :execrows
UPDATE transactions
SET category_id = $1,
    subcategory_id = NULL,
    updated_at = $2
WHERE transactions.user_id = $3
  AND transactions.type = 'expense'
  AND transactions.id IN (
    SELECT cp.transaction_id
    FROM credit_payments cp
    JOIN credits c ON c.id = cp.credit_id
    WHERE c.user_id = $4
      AND cp.transaction_id IS NOT NULL
  )
  AND (
    transactions.category_id IS NULL
    OR transactions.category_id != $5
    OR transactions.subcategory_id IS NOT NULL
  );

-- name: RelinkCreditPaymentIncomeCategories :execrows
UPDATE transactions
SET category_id = $1,
    subcategory_id = NULL,
    updated_at = $2
WHERE transactions.user_id = $3
  AND transactions.type = 'income'
  AND transactions.id IN (
    SELECT cp.transaction_id
    FROM credit_payments cp
    JOIN credits c ON c.id = cp.credit_id
    WHERE c.user_id = $4
      AND cp.transaction_id IS NOT NULL
  )
  AND (
    transactions.category_id IS NULL
    OR transactions.category_id != $5
    OR transactions.subcategory_id IS NOT NULL
  );

