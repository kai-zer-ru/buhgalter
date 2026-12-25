-- name: GetAdminSettings :one
SELECT external_url, notification_secret_key, receipt_api_token_encrypted
FROM system_settings WHERE id = 1;

-- name: GetReceiptAPITokenEncrypted :one
SELECT receipt_api_token_encrypted FROM system_settings WHERE id = 1;

-- name: GetSetupStatus :one
SELECT external_url FROM system_settings WHERE id = 1;

-- name: GetDiagnosticsSettings :one
SELECT external_url, previous_app_version FROM system_settings WHERE id = 1;

-- name: GetExternalURL :one
SELECT external_url FROM system_settings WHERE id = 1;

-- name: GetNotificationSecretKey :one
SELECT notification_secret_key FROM system_settings WHERE id = 1;

-- name: GetIsConfigured :one
SELECT is_configured FROM system_settings WHERE id = 1;

-- name: GetAppVersion :one
SELECT app_version FROM system_settings WHERE id = 1;

-- name: GetBackupRetention :one
SELECT backup_retention FROM system_settings WHERE id = 1;

-- name: GetBackupSettings :one
SELECT backup_enabled, backup_time, backup_retention FROM system_settings WHERE id = 1;

-- name: UpdateAdminSettings :exec
UPDATE system_settings
SET external_url = $1, updated_at = utc_now_text()
WHERE id = 1;

-- name: UpdateNotificationSecretKey :exec
UPDATE system_settings
SET notification_secret_key = $1, updated_at = utc_now_text()
WHERE id = 1;

-- name: UpdateReceiptAPIToken :exec
UPDATE system_settings
SET receipt_api_token_encrypted = $1, updated_at = utc_now_text()
WHERE id = 1;

-- name: CompleteSetup :exec
UPDATE system_settings
SET is_configured = TRUE, external_url = $1, updated_at = utc_now_text()
WHERE id = 1;

-- name: SetAppVersionFirst :exec
UPDATE system_settings
SET app_version = $1, previous_app_version = NULL, updated_at = utc_now_text()
WHERE id = 1;

-- name: SetAppVersionUpgrade :exec
UPDATE system_settings
SET previous_app_version = $1, app_version = $2, updated_at = utc_now_text()
WHERE id = 1;

-- name: UpdateBackupSettings :exec
UPDATE system_settings
SET backup_enabled = $1, backup_time = $2, backup_retention = $3, updated_at = utc_now_text()
WHERE id = 1;
