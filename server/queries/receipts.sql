-- name: GetReceiptImportByID :one
SELECT
    ri.id,
    ri.user_id,
    ri.fiscal_drive_number,
    ri.fiscal_document_number,
    ri.fiscal_sign,
    ri.total_sum,
    ri.store_id,
    ri.transaction_date,
    ri.payload_json,
    ri.check_url,
    ri.created_at,
    s.name AS store_name
FROM receipt_imports ri
LEFT JOIN stores s ON s.id = ri.store_id
WHERE ri.id = sqlc.arg('id') AND ri.user_id = ANY(sqlc.arg('owner_ids')::text[]);

-- name: GetReceiptImportByFiscalKey :one
SELECT id
FROM receipt_imports
WHERE user_id = $1
  AND fiscal_drive_number = $2
  AND fiscal_document_number = $3
  AND fiscal_sign = $4;

-- name: InsertReceiptImport :exec
INSERT INTO receipt_imports (
    id, user_id, fiscal_drive_number, fiscal_document_number, fiscal_sign,
    total_sum, store_id, transaction_date, payload_json, check_url, created_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11);

-- name: GetTransactionReceiptItemIndex :one
SELECT receipt_item_index
FROM transactions
WHERE id = $1 AND user_id = $2 AND receipt_import_id = $3;

-- name: AttachReceiptToTransaction :execrows
UPDATE transactions
SET receipt_import_id = $1,
    receipt_item_index = NULL,
    store_id = COALESCE(store_id, $2),
    shop_id = COALESCE(shop_id, $3),
    updated_at = $4
WHERE id = $5 AND user_id = $6 AND type = 'expense' AND receipt_import_id IS NULL;

-- name: DetachReceiptFromTransaction :execrows
UPDATE transactions
SET receipt_import_id = NULL,
    receipt_item_index = NULL,
    updated_at = $1
WHERE id = $2 AND user_id = $3 AND receipt_import_id IS NOT NULL;

-- name: ListReceiptLinkedTransactions :many
SELECT t.id, t.receipt_item_index
FROM transactions t
WHERE t.user_id = $1 AND t.receipt_import_id = $2
ORDER BY t.receipt_item_index ASC, t.transaction_date ASC, t.id ASC;

-- name: ListReceiptLinkedTransactionCategories :many
SELECT t.receipt_item_index, t.category_id, t.subcategory_id
FROM transactions t
WHERE t.user_id = $1 AND t.receipt_import_id = $2
  AND t.category_id IS NOT NULL AND t.category_id != ''
  AND t.receipt_item_index IS NOT NULL;

-- name: ListReceiptImportItemCategories :many
SELECT item_index, category_id, subcategory_id
FROM receipt_import_item_categories
WHERE user_id = $1 AND receipt_import_id = $2
ORDER BY item_index ASC;

-- name: UpsertReceiptImportItemCategory :exec
INSERT INTO receipt_import_item_categories (
    receipt_import_id, item_index, user_id, category_id, subcategory_id
) VALUES ($1, $2, $3, $4, $5)
ON CONFLICT(receipt_import_id, item_index) DO UPDATE SET
    category_id = excluded.category_id,
    subcategory_id = excluded.subcategory_id;

-- name: DeleteReceiptImportItemCategories :exec
DELETE FROM receipt_import_item_categories
WHERE user_id = $1 AND receipt_import_id = $2;

-- name: CountReceiptLinkedTransactions :one
SELECT COUNT(*) AS n
FROM transactions t
WHERE t.user_id = $1 AND t.receipt_import_id = $2;
