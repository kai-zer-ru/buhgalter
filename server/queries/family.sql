-- name: GetFamilyByUserID :one
SELECT h.id, h.name, h.kind, h.created_at, h.owner_user_id, h.principal_user_id, hm.role
FROM family_members hm
JOIN family h ON h.id = hm.family_id
WHERE hm.user_id = $1;

-- name: GetFamilyByID :one
SELECT id, name, kind, created_at, owner_user_id, principal_user_id
FROM family
WHERE id = $1;

-- name: InsertFamily :exec
INSERT INTO family (id, name, kind, owner_user_id, principal_user_id, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, utc_now_text(), utc_now_text());

-- name: UpdateFamilyName :exec
UPDATE family
SET name = $1, updated_at = utc_now_text()
WHERE id = $2;

-- name: UpdateFamilyOwner :exec
UPDATE family
SET owner_user_id = $1, updated_at = utc_now_text()
WHERE id = $2;

-- name: InsertFamilyMember :exec
INSERT INTO family_members (family_id, user_id, role, joined_at)
VALUES ($1, $2, $3, utc_now_text());

-- name: ListFamilyMembers :many
SELECT hm.user_id, hm.role, hm.joined_at,
       COALESCE(u.display_name, '') AS display_name, u.login
FROM family_members hm
JOIN users u ON u.id = hm.user_id
WHERE hm.family_id = $1
ORDER BY CASE hm.role WHEN 'owner' THEN 0 ELSE 1 END, hm.joined_at ASC;

-- name: ListFamilyMemberIDs :many
SELECT user_id FROM family_members WHERE family_id = $1;

-- name: CountFamilyMembers :one
SELECT COUNT(*) FROM family_members WHERE family_id = $1;

-- name: GetFamilyMember :one
SELECT family_id, user_id, role, joined_at
FROM family_members
WHERE family_id = $1 AND user_id = $2;

-- name: DeleteFamilyMember :execrows
DELETE FROM family_members WHERE family_id = $1 AND user_id = $2;

-- name: UpdateFamilyMemberRole :exec
UPDATE family_members SET role = $1 WHERE family_id = $2 AND user_id = $3;

-- name: InsertFamilyInvite :exec
INSERT INTO family_invites (id, family_id, code, status, created_by, created_at, expires_at)
VALUES ($1, $2, $3, 'pending', $4, utc_now_text(), $5);

-- name: ListPendingFamilyInvites :many
SELECT id, code, created_at, expires_at
FROM family_invites
WHERE family_id = $1 AND status = 'pending' AND expires_at > $2
ORDER BY created_at DESC;

-- name: GetFamilyInviteByCode :one
SELECT i.id, i.family_id, i.code, i.status, i.created_by, i.created_at, i.expires_at, i.used_by, i.used_at,
       h.name AS family_name, h.owner_user_id, h.principal_user_id
FROM family_invites i
JOIN family h ON h.id = i.family_id
WHERE i.code = $1;

-- name: GetFamilyInviteByID :one
SELECT id, family_id, code, status, created_by, created_at, expires_at
FROM family_invites
WHERE id = $1 AND family_id = $2;

-- name: ConsumeFamilyInvite :execrows
UPDATE family_invites
SET status = 'used', used_by = $1, used_at = utc_now_text()
WHERE id = $2 AND status = 'pending' AND expires_at > $3;

-- name: RevokeFamilyInvite :execrows
UPDATE family_invites
SET status = 'revoked'
WHERE id = $1 AND family_id = $2 AND status = 'pending';

-- name: DeletePendingFamilyInvites :exec
DELETE FROM family_invites WHERE family_id = $1 AND status = 'pending';

-- name: CountNonDeletedWalletsByUser :one
SELECT COUNT(*) FROM wallets WHERE user_id = $1 AND status != 'deleted';

-- name: ListFamilyMemberIDsByPrincipal :many
SELECT hm.user_id
FROM family_members hm
JOIN family h ON h.id = hm.family_id
WHERE h.principal_user_id = $1;

-- name: DeleteFamilyMembersByFamily :exec
DELETE FROM family_members WHERE family_id = $1;

-- name: DeleteFamily :exec
DELETE FROM family WHERE id = $1;

-- name: ReassignInviteCreatedBy :exec
UPDATE family_invites SET created_by = $1
WHERE family_id = $2 AND created_by = $3;
