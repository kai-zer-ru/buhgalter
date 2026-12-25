-- name: GetReceiptFiscalPreview :one
SELECT result_json
FROM receipt_fiscal_previews
WHERE user_id = $1
  AND fiscal_drive_number = $2
  AND fiscal_document_number = $3
  AND fiscal_sign = $4;

-- name: UpsertReceiptFiscalPreview :exec
INSERT INTO receipt_fiscal_previews (
    user_id,
    fiscal_drive_number,
    fiscal_document_number,
    fiscal_sign,
    result_json,
    fetched_at
) VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT(user_id, fiscal_drive_number, fiscal_document_number, fiscal_sign) DO UPDATE SET
    result_json = excluded.result_json,
    fetched_at = excluded.fetched_at;
