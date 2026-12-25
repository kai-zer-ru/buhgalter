-- name: BankExists :one
SELECT EXISTS(SELECT 1 FROM banks WHERE id = $1) AS ok;

-- name: ListBanks :many
SELECT id, name, bic, icon_path, sort_order
FROM banks
ORDER BY sort_order, name;

-- name: UpsertBank :exec
INSERT INTO banks (id, name, bic, icon_path, sort_order)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT(id) DO UPDATE SET
    name = excluded.name,
    bic = excluded.bic,
    icon_path = excluded.icon_path,
    sort_order = excluded.sort_order;

