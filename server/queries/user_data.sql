-- Wipe financial data for one user (keep profile, sessions, API tokens).
-- Family dissolve also deletes notification_settings / templates leftover on the principal.

-- name: DeleteUserCreditPayments :exec
DELETE FROM credit_payments
WHERE credit_id IN (SELECT id FROM credits WHERE user_id = $1);

-- name: DeleteUserDebtTransactions :exec
DELETE FROM debt_transactions
WHERE debt_id IN (SELECT id FROM debts WHERE user_id = $1);

-- name: DeleteUserCredits :exec
DELETE FROM credits WHERE user_id = $1;

-- name: DeleteUserDebts :exec
DELETE FROM debts WHERE user_id = $1;

-- name: DeleteUserDebtors :exec
DELETE FROM debtors WHERE user_id = $1;

-- name: DeleteUserSubscriptions :exec
DELETE FROM subscriptions WHERE user_id = $1;

-- name: DeleteUserRecurringOperations :exec
DELETE FROM recurring_operations WHERE user_id = $1;

-- name: DeleteUserBudgets :exec
DELETE FROM budgets WHERE user_id = $1;

-- name: DeleteUserTransactionTemplates :exec
DELETE FROM transaction_templates WHERE user_id = $1;

-- name: DeleteUserCategoryRules :exec
DELETE FROM category_rules WHERE user_id = $1;

-- name: DeleteUserTransactions :exec
DELETE FROM transactions WHERE user_id = $1;

-- name: DeleteUserMerchants :exec
DELETE FROM shops WHERE user_id = $1;

-- name: DeleteUserTags :exec
DELETE FROM tags WHERE user_id = $1;

-- name: ClearUserWalletSelfRefs :exec
UPDATE wallets
SET payment_wallet_id = NULL,
    auto_topup_source_wallet_id = NULL
WHERE user_id = $1;

-- name: DeleteUserWallets :exec
DELETE FROM wallets WHERE user_id = $1;

-- name: DeleteUserCategories :exec
DELETE FROM categories WHERE user_id = $1;

-- name: DeleteUserImportJobs :exec
DELETE FROM import_jobs WHERE user_id = $1;

-- name: DeleteUserImportIdempotency :exec
DELETE FROM import_keys WHERE user_id = $1;

-- name: DeleteUserChangeEvents :exec
DELETE FROM user_change_events WHERE user_id = $1;

-- name: DeleteUserNotificationLog :exec
DELETE FROM notification_log WHERE user_id = $1;

-- name: DeleteUserNotificationSettings :exec
DELETE FROM notification_settings WHERE user_id = $1;

-- name: DeleteUserNotificationTemplates :exec
DELETE FROM notification_templates WHERE user_id = $1;

-- name: DeleteUserReceiptImportItemCategories :exec
DELETE FROM receipt_import_item_categories WHERE user_id = $1;

-- name: DeleteUserStores :exec
DELETE FROM stores WHERE user_id = $1;

-- name: DeleteUserReceiptImports :exec
DELETE FROM receipt_imports WHERE user_id = $1;

-- name: DeleteUserShopAliases :exec
DELETE FROM shop_aliases WHERE user_id = $1;

-- name: DeleteUserReceiptFiscalPreviews :exec
DELETE FROM receipt_fiscal_previews WHERE user_id = $1;
