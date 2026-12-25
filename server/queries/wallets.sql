-- name: GetWalletOwnerDisplay :one
SELECT a.user_id, COALESCE(u.display_name, '') AS display_name
FROM wallets a
JOIN users u ON u.id = a.user_id
WHERE a.id = $1;

-- name: GetWalletByID :one
SELECT
    a.id,
    a.user_id,
    a.original_owner_user_id,
    COALESCE(ou.display_name, '') AS original_owner_display_name,
    a.name,
    a.type,
    a.bank_id,
    a.initial_balance,
    a.current_balance,
    a.credit_limit,
    a.payment_wallet_id,
    a.auto_topup_enabled,
    a.auto_topup_threshold,
    a.auto_topup_target,
    a.auto_topup_source_wallet_id,
    a.status,
    a.is_primary,
    a.currency,
    a.created_at,
    a.updated_at,
    b.name AS bank_name,
    b.icon_path AS bank_icon
FROM wallets a
LEFT JOIN banks b ON b.id = a.bank_id
LEFT JOIN users ou ON ou.id = a.original_owner_user_id
WHERE a.id = sqlc.arg('id') AND a.user_id = ANY(sqlc.arg('owner_ids')::text[]);

-- name: ListWalletsByUserActive :many
SELECT
    a.id,
    a.user_id,
    a.original_owner_user_id,
    COALESCE(ou.display_name, '') AS original_owner_display_name,
    a.name,
    a.type,
    a.bank_id,
    a.initial_balance,
    a.current_balance,
    a.credit_limit,
    a.payment_wallet_id,
    a.auto_topup_enabled,
    a.auto_topup_threshold,
    a.auto_topup_target,
    a.auto_topup_source_wallet_id,
    a.status,
    a.is_primary,
    a.currency,
    a.created_at,
    a.updated_at,
    b.name AS bank_name,
    b.icon_path AS bank_icon
FROM wallets a
LEFT JOIN banks b ON b.id = a.bank_id
LEFT JOIN users ou ON ou.id = a.original_owner_user_id
WHERE a.user_id = ANY(sqlc.arg('owner_ids')::text[]) AND a.status = 'active'
ORDER BY a.name;

-- name: ListWalletsForExport :many
SELECT
    a.id,
    a.name,
    a.type,
    a.bank_id,
    a.initial_balance,
    a.credit_limit,
    a.payment_wallet_id,
    pa.name AS payment_wallet_name,
    a.auto_topup_enabled,
    a.auto_topup_threshold,
    a.auto_topup_target,
    a.auto_topup_source_wallet_id,
    src.name AS auto_topup_source_name,
    a.status,
    a.is_primary,
    a.currency,
    b.name AS bank_name
FROM wallets a
LEFT JOIN banks b ON b.id = a.bank_id
LEFT JOIN wallets pa ON pa.id = a.payment_wallet_id
LEFT JOIN wallets src ON src.id = a.auto_topup_source_wallet_id
WHERE a.user_id = $1 AND a.status IN ('active', 'archived')
ORDER BY CASE a.type WHEN 'cash' THEN 0 WHEN 'bank' THEN 1 ELSE 2 END, a.name;

-- name: ListWalletsByUserAndStatus :many
SELECT
    a.id,
    a.user_id,
    a.original_owner_user_id,
    COALESCE(ou.display_name, '') AS original_owner_display_name,
    a.name,
    a.type,
    a.bank_id,
    a.initial_balance,
    a.current_balance,
    a.credit_limit,
    a.payment_wallet_id,
    a.auto_topup_enabled,
    a.auto_topup_threshold,
    a.auto_topup_target,
    a.auto_topup_source_wallet_id,
    a.status,
    a.is_primary,
    a.currency,
    a.created_at,
    a.updated_at,
    b.name AS bank_name,
    b.icon_path AS bank_icon
FROM wallets a
LEFT JOIN banks b ON b.id = a.bank_id
LEFT JOIN users ou ON ou.id = a.original_owner_user_id
WHERE a.status = sqlc.arg('status') AND a.user_id = ANY(sqlc.arg('owner_ids')::text[])
ORDER BY a.name;

-- name: InsertWallet :exec
INSERT INTO wallets (
    id, user_id, name, type, bank_id, initial_balance, current_balance,
    credit_limit, payment_wallet_id, status, is_primary, currency, created_at, updated_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, 'active', $10, $11, $12, $13);

-- name: UpdateWallet :exec
UPDATE wallets
SET name = $1, bank_id = $2, initial_balance = $3, credit_limit = $4, payment_wallet_id = $5, updated_at = $6
WHERE id = $7 AND user_id = $8;

-- name: UpdateWalletCurrency :exec
UPDATE wallets
SET currency = $1, updated_at = $2
WHERE id = $3 AND user_id = $4;

-- name: WalletCurrencyInUse :one
SELECT CAST(
    EXISTS (
        SELECT 1 FROM transactions t
        WHERE t.user_id = sqlc.arg('user_id')
          AND (t.wallet_id = sqlc.arg('wallet_id') OR t.transfer_wallet_id = sqlc.arg('wallet_id'))
    )
    OR EXISTS (SELECT 1 FROM credits c WHERE c.debit_wallet_id = sqlc.arg('wallet_id'))
    OR EXISTS (SELECT 1 FROM subscriptions s WHERE s.wallet_id = sqlc.arg('wallet_id'))
    OR EXISTS (SELECT 1 FROM recurring_operations r WHERE r.wallet_id = sqlc.arg('wallet_id'))
    OR EXISTS (SELECT 1 FROM budgets b WHERE b.wallet_id = sqlc.arg('wallet_id'))
    OR EXISTS (
        SELECT 1 FROM wallets x
        WHERE x.id != sqlc.arg('wallet_id')
          AND (x.payment_wallet_id = sqlc.arg('wallet_id') OR x.auto_topup_source_wallet_id = sqlc.arg('wallet_id'))
    )
AS INTEGER) AS in_use;

-- name: UpdateWalletStatus :execrows
UPDATE wallets
SET status = $1, updated_at = $2
WHERE id = $3 AND user_id = $4;

-- name: LockWalletRow :execrows
UPDATE wallets
SET updated_at = updated_at
WHERE id = $1 AND user_id = $2;

-- name: CountActiveWalletsByName :one
SELECT COUNT(*) AS count
FROM wallets
WHERE user_id = $1 AND name = $2 AND status = 'active';

-- name: CountActiveWalletsByNameExcluding :one
SELECT COUNT(*) AS count
FROM wallets
WHERE user_id = $1 AND name = $2 AND status = 'active' AND id != $3;

-- name: CountActiveWalletsByUser :one
SELECT COUNT(*) AS count
FROM wallets
WHERE user_id = $1 AND status = 'active';

-- name: ClearPrimaryWallets :exec
UPDATE wallets
SET is_primary = FALSE
WHERE user_id = $1 AND status = 'active';

-- name: SetWalletPrimary :exec
UPDATE wallets
SET is_primary = TRUE
WHERE id = $1 AND user_id = $2 AND status = 'active';

-- name: ClearWalletPrimaryFlag :exec
UPDATE wallets
SET is_primary = FALSE
WHERE id = $1 AND user_id = $2;

-- name: FirstActiveWalletID :one
SELECT id
FROM wallets
WHERE user_id = $1 AND status = 'active' AND type IN ('cash', 'bank')
ORDER BY created_at, name
LIMIT 1;

-- name: CountActivePrimaryEligibleWalletsByUser :one
SELECT COUNT(*) AS count
FROM wallets
WHERE user_id = $1 AND status = 'active' AND type IN ('cash', 'bank');

-- name: GetActiveWalletByName :one
SELECT
    a.id,
    a.name,
    a.type,
    a.bank_id,
    a.initial_balance,
    a.current_balance,
    a.credit_limit,
    a.payment_wallet_id,
    a.auto_topup_enabled,
    a.auto_topup_threshold,
    a.auto_topup_target,
    a.auto_topup_source_wallet_id,
    a.status,
    a.is_primary,
    a.currency,
    a.created_at,
    a.updated_at,
    b.name AS bank_name,
    b.icon_path AS bank_icon
FROM wallets a
LEFT JOIN banks b ON b.id = a.bank_id
WHERE a.user_id = $1 AND a.status = 'active' AND a.name = $2
LIMIT 1;

-- name: ListActiveWalletNames :many
SELECT name
FROM wallets
WHERE user_id = $1 AND status = 'active';

-- name: ListWalletRefsByUser :many
SELECT id, name, type, status, bank_id
FROM wallets
WHERE user_id = ANY(sqlc.arg('owner_ids')::text[])
ORDER BY name;

-- name: UpdateWalletCurrentBalance :exec
UPDATE wallets
SET current_balance = $1, updated_at = $2
WHERE id = $3 AND user_id = $4;

-- name: ListAllWalletIDsByUser :many
SELECT id, initial_balance
FROM wallets
WHERE user_id = $1;

-- name: ListDistinctWalletUserIDs :many
SELECT DISTINCT user_id FROM wallets;

-- name: ListAutoTopupBeneficiaryWalletIDs :many
SELECT id
FROM wallets
WHERE user_id = $1
  AND status = 'active'
  AND type = 'bank'
  AND auto_topup_enabled = TRUE;

-- name: UpdateWalletAutoTopup :exec
UPDATE wallets
SET
    auto_topup_enabled = $1,
    auto_topup_threshold = $2,
    auto_topup_target = $3,
    auto_topup_source_wallet_id = $4,
    updated_at = $5
WHERE id = $6 AND user_id = $7;

-- name: DisableAutoTopup :exec
UPDATE wallets
SET auto_topup_enabled = FALSE, updated_at = $1
WHERE id = $2 AND user_id = $3;

-- name: DisableAutoTopupUsingSource :exec
UPDATE wallets
SET auto_topup_enabled = FALSE, updated_at = $1
WHERE user_id = $2
  AND auto_topup_enabled = TRUE
  AND auto_topup_source_wallet_id = $3;

-- name: DisableAutoTopupForBeneficiary :exec
UPDATE wallets
SET auto_topup_enabled = FALSE, updated_at = $1
WHERE id = $2 AND user_id = $3;
