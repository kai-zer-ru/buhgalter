-- name: GetImportIdempotency :one
SELECT response_json
FROM import_keys
WHERE user_id = $1 AND idempotency_key = $2;

-- name: InsertImportIdempotency :exec
INSERT INTO import_keys (id, user_id, idempotency_key, response_json, created_at)
VALUES ($1, $2, $3, $4, $5);

-- name: UpdateImportIdempotency :exec
UPDATE import_keys
SET response_json = $1
WHERE user_id = $2 AND idempotency_key = $3;

-- name: DeleteImportIdempotency :exec
DELETE FROM import_keys
WHERE user_id = $1 AND idempotency_key = $2;

-- name: ListTransactionDedupRows :many
SELECT
    t.type,
    t.amount,
    substr(t.transaction_date, 1, 10) AS tx_date,
    CAST(COALESCE(substr(t.transaction_date, 12, 8), '') AS TEXT) AS tx_time,
    a.name AS wallet_name,
    COALESCE(ta.name, '') AS transfer_wallet_name,
    COALESCE(c.name, '') AS category_name,
    COALESCE(s.name, '') AS subcategory_name,
    COALESCE(t.description, '') AS description,
    COALESCE(m.name, '') AS shop_name,
    CAST(COALESCE((
        SELECT string_agg(tg.name, ',')
        FROM transaction_tags tt
        JOIN tags tg ON tg.id = tt.tag_id
        WHERE tt.transaction_id = t.id
    ), '') AS TEXT) AS tag_names,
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
JOIN wallets a ON a.id = t.wallet_id
LEFT JOIN wallets ta ON ta.id = t.transfer_wallet_id
LEFT JOIN categories c ON c.id = t.category_id
LEFT JOIN subcategories s ON s.id = t.subcategory_id
LEFT JOIN shops m ON m.id = t.shop_id
WHERE t.user_id = $1
  AND t.type IN ('income', 'expense', 'transfer')
  AND NOT (t.type = 'expense' AND t.transfer_group_id IS NOT NULL)
  AND (t.transfer_group_id IS NULL OR t.id = (
      SELECT x.id FROM transactions x
      WHERE x.transfer_group_id = t.transfer_group_id
        AND x.type = 'transfer'
      ORDER BY x.created_at ASC, x.id ASC
      LIMIT 1
  ));

-- name: InsertImportJob :exec
INSERT INTO import_jobs (id, user_id, filename, status, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: GetImportJob :one
SELECT id, filename, status, error_message, report_json, created_at, started_at, finished_at
FROM import_jobs WHERE id = $1 AND user_id = $2;

-- name: SetImportJobRunning :exec
UPDATE import_jobs
SET status = $1, started_at = $2, updated_at = $3
WHERE id = $4 AND user_id = $5;

-- name: SetImportJobDone :exec
UPDATE import_jobs
SET status = $1, report_json = $2, error_message = NULL, finished_at = $3, updated_at = $4
WHERE id = $5 AND user_id = $6;

-- name: SetImportJobProgress :exec
UPDATE import_jobs
SET report_json = $1, updated_at = $2
WHERE id = $3 AND user_id = $4;

-- name: SetImportJobFailed :exec
UPDATE import_jobs
SET status = $1, error_message = $2, finished_at = $3, updated_at = $4
WHERE id = $5 AND user_id = $6;

-- name: FailInterruptedImportJobs :execrows
UPDATE import_jobs
SET status = $1, error_message = $2, finished_at = $3, updated_at = $4
WHERE status IN ($5, $6) AND finished_at IS NULL;

