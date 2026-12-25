-- +goose Up
DROP INDEX IF EXISTS idx_receipt_scan_jobs_user_created;
DROP TABLE IF EXISTS receipt_scan_jobs;

-- +goose Down
-- Forward-only migration.
