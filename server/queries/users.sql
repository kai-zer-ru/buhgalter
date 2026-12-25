-- name: GetUserByID :one
SELECT id, login, COALESCE(display_name, '') AS display_name, is_admin, status, language, currency, timezone, theme
FROM users WHERE id = $1;

-- name: GetUserByLogin :one
SELECT id, login, COALESCE(display_name, '') AS display_name, is_admin, status, language, currency, timezone, theme, password_hash
FROM users WHERE login = $1 AND kind = 'person';

-- name: InsertUser :exec
INSERT INTO users (id, login, password_hash, display_name, is_admin, status, theme)
VALUES ($1, $2, $3, $4, $5, $6, 'system');

-- name: UpdateUserProfile :exec
UPDATE users
SET display_name = $1, language = $2, currency = $3, timezone = $4, theme = $5, updated_at = utc_now_text()
WHERE id = $6;

-- name: UpdateUserPassword :execrows
UPDATE users SET password_hash = $1, updated_at = $2 WHERE id = $3;

-- name: UpdateUserStatus :exec
UPDATE users SET status = $1, updated_at = utc_now_text() WHERE id = $2;

-- name: DeleteUser :exec
DELETE FROM users WHERE id = $1;

-- name: ListUsers :many
SELECT id, login, COALESCE(display_name, '') AS display_name, is_admin, status, created_at
FROM users WHERE kind = 'person' ORDER BY created_at ASC;

-- name: GetUserLogin :one
SELECT login FROM users WHERE id = $1 AND kind = 'person';

-- name: GetUserLoginAndStatus :one
SELECT login, status FROM users WHERE id = $1 AND kind = 'person';

-- name: GetUserAdminItem :one
SELECT id, login, COALESCE(display_name, '') AS display_name, is_admin, status, created_at
FROM users WHERE id = $1 AND kind = 'person';

-- name: GetUserCreatedAtAndStatus :one
SELECT created_at, status FROM users WHERE id = $1;

-- name: CountUsers :one
SELECT COUNT(*) FROM users WHERE kind = 'person';

-- name: CountAdminUsers :one
SELECT COUNT(*) FROM users WHERE is_admin = TRUE AND kind = 'person';

-- name: ListUserIDs :many
SELECT id FROM users;

-- name: ListAdminUserIDs :many
SELECT id FROM users WHERE is_admin = TRUE AND kind = 'person';

-- name: GetUserLanguage :one
SELECT language FROM users WHERE id = $1;

-- name: GetUserIsAdmin :one
SELECT is_admin FROM users WHERE id = $1;

-- name: GetUserFormatting :one
SELECT language, timezone, currency FROM users WHERE id = $1;

-- name: ListUsersWithTimezone :many
SELECT id, timezone, kind FROM users;

-- name: InsertFamilyPrincipal :exec
INSERT INTO users (id, login, password_hash, display_name, is_admin, status, theme, kind, language, currency, timezone)
VALUES ($1, $2, '!', $3, FALSE, 'active', 'system', 'family', $4, $5, $6);

-- name: UpdatePrincipalLocale :exec
UPDATE users
SET language = $1, timezone = $2, currency = $3, updated_at = utc_now_text()
WHERE id = $4 AND kind = 'family';
