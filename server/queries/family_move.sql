-- name: ReassignWalletOwner :execrows
UPDATE wallets
SET user_id = $1,
    original_owner_user_id = $2,
    is_primary = FALSE,
    updated_at = $3
WHERE id = $4 AND user_id = $5;

-- name: ListWalletsForMove :many
SELECT id, original_owner_user_id, status FROM wallets WHERE user_id = $1;

-- name: DeleteUserChangeEventsForPrincipalTransactions :exec
DELETE FROM user_change_events
WHERE user_change_events.user_id = $1
  AND entity_type = 'transaction'
  AND entity_id IN (SELECT id FROM transactions WHERE transactions.user_id = $2);

-- name: ReassignTransactionsByWallet :execrows
UPDATE transactions
SET user_id = $1, updated_at = $2
WHERE wallet_id = $3 AND user_id = $4;

-- name: ReassignCreditsByDebitWallet :execrows
UPDATE credits
SET user_id = $1, updated_at = $2
WHERE debit_wallet_id = $3 AND user_id = $4;

-- name: ReassignSubscriptionsByWallet :execrows
UPDATE subscriptions
SET user_id = $1, updated_at = $2
WHERE wallet_id = $3 AND user_id = $4;

-- name: ReassignRecurringByWallet :execrows
UPDATE recurring_operations
SET user_id = $1, updated_at = $2
WHERE wallet_id = $3 AND user_id = $4;

-- name: ReassignTemplatesByWallet :execrows
UPDATE transaction_templates
SET user_id = $1, updated_at = $2
WHERE wallet_id = $3 AND user_id = $4;

-- name: ReassignBudgetsByWallet :execrows
UPDATE budgets
SET user_id = $1, updated_at = $2
WHERE wallet_id = $3 AND user_id = $4;

-- name: ReassignDebtsByOpenWallet :execrows
UPDATE debts
SET user_id = $1
WHERE id IN (
    SELECT d.id FROM debts d
    JOIN debt_transactions dtx ON dtx.debt_id = d.id AND dtx.role = 'open'
    JOIN transactions t ON t.id = dtx.transaction_id
    WHERE t.wallet_id = $2 AND d.user_id = $3
);

-- name: ReassignReceiptImportsByWallet :execrows
UPDATE receipt_imports
SET user_id = $1
WHERE receipt_imports.user_id = $2
  AND receipt_imports.id IN (
    SELECT DISTINCT t.receipt_import_id
    FROM transactions t
    WHERE t.wallet_id = $3
      AND t.receipt_import_id IS NOT NULL
  );

-- name: ClearCategoryRuleDefaultWallet :exec
UPDATE category_rules
SET default_wallet_id = NULL
WHERE default_wallet_id = $1 AND user_id = $2;

-- name: ListTransactionCatalogRefsByWallet :many
SELECT id, category_id, subcategory_id, shop_id, store_id
FROM transactions
WHERE wallet_id = $1 AND user_id = $2;

-- name: UpdateTransactionCatalogRefs :exec
UPDATE transactions
SET category_id = $1, subcategory_id = $2, shop_id = $3, store_id = $4, updated_at = $5
WHERE id = $6 AND user_id = $7;

-- name: ListTransactionTagIDs :many
SELECT tag_id FROM transaction_tags WHERE transaction_id = $1;

-- name: ReplaceTransactionTag :exec
UPDATE transaction_tags SET tag_id = $1
WHERE transaction_id = $2 AND tag_id = $3;

-- name: GetWalletPaymentLink :one
SELECT id, type, payment_wallet_id, auto_topup_enabled, auto_topup_source_wallet_id, is_primary, status, user_id
FROM wallets
WHERE id = $1 AND user_id = $2;

-- name: GetWalletOwnerID :one
SELECT user_id FROM wallets WHERE id = $1;

-- name: ListCreditPaymentWalletIDs :many
SELECT DISTINCT t.wallet_id
FROM credit_payments cp
JOIN credits c ON c.id = cp.credit_id
JOIN transactions t ON t.id = cp.transaction_id
WHERE c.debit_wallet_id = $1 AND c.user_id = $2 AND t.wallet_id != $3;

-- name: ListDebtSettleWalletIDs :many
SELECT DISTINCT t.wallet_id
FROM debts d
JOIN debt_transactions dtx ON dtx.debt_id = d.id AND dtx.role = 'settle'
JOIN transactions t ON t.id = dtx.transaction_id
JOIN debt_transactions open_dtx ON open_dtx.debt_id = d.id AND open_dtx.role = 'open'
JOIN transactions open_t ON open_t.id = open_dtx.transaction_id
WHERE open_t.wallet_id = $1 AND d.user_id = $2 AND t.wallet_id != $3;

-- name: ListDebtsOpenedOnWallet :many
SELECT d.id, d.debtor_id
FROM debts d
JOIN debt_transactions dtx ON dtx.debt_id = d.id AND dtx.role = 'open'
JOIN transactions t ON t.id = dtx.transaction_id
WHERE t.wallet_id = $1 AND d.user_id = $2;

-- name: UpdateDebtDebtor :exec
UPDATE debts SET debtor_id = $1 WHERE id = $2;

-- name: ListBudgetsCatalogByWallet :many
SELECT id, category_id, subcategory_id FROM budgets WHERE wallet_id = $1 AND user_id = $2;

-- name: UpdateBudgetCatalog :exec
UPDATE budgets SET category_id = $1, subcategory_id = $2 WHERE id = $3;

-- name: ListSubscriptionsCatalogByWallet :many
SELECT id, subcategory_id FROM subscriptions WHERE wallet_id = $1 AND user_id = $2;

-- name: UpdateSubscriptionCatalog :exec
UPDATE subscriptions SET subcategory_id = $1 WHERE id = $2;

-- name: ListRecurringCatalogByWallet :many
SELECT id, category_id, subcategory_id FROM recurring_operations WHERE wallet_id = $1 AND user_id = $2;

-- name: UpdateRecurringCatalog :exec
UPDATE recurring_operations SET category_id = $1, subcategory_id = $2 WHERE id = $3;

-- name: ListTemplatesCatalogByWallet :many
SELECT id, category_id, subcategory_id, shop_id FROM transaction_templates WHERE wallet_id = $1 AND user_id = $2;

-- name: UpdateTemplateCatalog :exec
UPDATE transaction_templates SET category_id = $1, subcategory_id = $2, shop_id = $3 WHERE id = $4;

-- name: ListBudgetsWithoutWallet :many
SELECT id, category_id, subcategory_id FROM budgets WHERE user_id = $1 AND wallet_id IS NULL;

-- name: ReassignBudgetsWithoutWallet :exec
UPDATE budgets SET user_id = $1, updated_at = $2 WHERE user_id = $3 AND wallet_id IS NULL;

-- name: ListCategoryRulesByOwner :many
SELECT id, category_id, subcategory_id FROM category_rules WHERE user_id = $1;

-- name: UpdateCategoryRuleCatalog :exec
UPDATE category_rules SET category_id = $1, subcategory_id = $2 WHERE id = $3;

-- name: ReassignCategoryRulesOwner :exec
UPDATE category_rules SET user_id = $1, updated_at = $2 WHERE user_id = $3;

-- name: ListTemplatesWithoutWallet :many
SELECT id, category_id, subcategory_id, shop_id FROM transaction_templates WHERE user_id = $1 AND wallet_id IS NULL;

-- name: ReassignTemplatesWithoutWallet :exec
UPDATE transaction_templates SET user_id = $1, updated_at = $2 WHERE user_id = $3 AND wallet_id IS NULL;

-- name: ListDebtsWithoutTransactions :many
SELECT d.id, d.debtor_id
FROM debts d
WHERE d.user_id = $1 AND NOT EXISTS (SELECT 1 FROM debt_transactions dt WHERE dt.debt_id = d.id);

-- name: ReassignDebtOwner :exec
UPDATE debts SET user_id = $1 WHERE id = $2 AND user_id = $3;

-- name: ClearPersonalRuleDefaultsOnPrincipalWallets :exec
UPDATE category_rules
SET default_wallet_id = NULL, updated_at = $1
WHERE category_rules.user_id = $2 AND default_wallet_id IN (SELECT id FROM wallets WHERE wallets.user_id = $3);

-- name: ClearPersonalTemplateWalletsOnPrincipal :exec
UPDATE transaction_templates
SET wallet_id = NULL, updated_at = $1
WHERE transaction_templates.user_id = $2 AND wallet_id IN (SELECT id FROM wallets WHERE wallets.user_id = $3);

-- name: ClearPersonalTemplateToWalletsOnPrincipal :exec
UPDATE transaction_templates
SET to_wallet_id = NULL, updated_at = $1
WHERE transaction_templates.user_id = $2 AND to_wallet_id IN (SELECT id FROM wallets WHERE wallets.user_id = $3);
