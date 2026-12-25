-- name: ListNotificationInterceptBankBindings :many
SELECT wallet_id, bank_id, package_name
FROM notification_intercept_bank_bindings
WHERE user_id = $1
ORDER BY wallet_id;

-- name: ListNotificationInterceptCardBindings :many
SELECT bank_id, last4, wallet_id
FROM notification_intercept_card_bindings
WHERE user_id = $1
ORDER BY bank_id, last4;

-- name: DeleteNotificationInterceptBankBindings :exec
DELETE FROM notification_intercept_bank_bindings
WHERE user_id = $1;

-- name: DeleteNotificationInterceptCardBindings :exec
DELETE FROM notification_intercept_card_bindings
WHERE user_id = $1;

-- name: InsertNotificationInterceptBankBinding :exec
INSERT INTO notification_intercept_bank_bindings (user_id, wallet_id, bank_id, package_name)
VALUES ($1, $2, $3, $4);

-- name: InsertNotificationInterceptCardBinding :exec
INSERT INTO notification_intercept_card_bindings (user_id, bank_id, last4, wallet_id)
VALUES ($1, $2, $3, $4);

-- name: DeleteInterceptBankBindingsOnPrincipalWallets :exec
DELETE FROM notification_intercept_bank_bindings
WHERE notification_intercept_bank_bindings.user_id = $1 AND wallet_id IN (SELECT id FROM wallets WHERE wallets.user_id = $2);

-- name: DeleteInterceptCardBindingsOnPrincipalWallets :exec
DELETE FROM notification_intercept_card_bindings
WHERE notification_intercept_card_bindings.user_id = $1 AND wallet_id IN (SELECT id FROM wallets WHERE wallets.user_id = $2);
