-- +goose Up
ALTER TABLE receipt_imports RENAME COLUMN fns_check_url TO check_url;

-- +goose Down
ALTER TABLE receipt_imports RENAME COLUMN check_url TO fns_check_url;
