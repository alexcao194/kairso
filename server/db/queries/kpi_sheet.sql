-- name: ListKPISheets :many
-- Signed sheets of a month (all members, or one).
SELECT id, member_id, snapshot FROM kpi_sheets
WHERE workspace_id = sqlc.arg(workspace_id) AND month = sqlc.arg(month)::date
  AND (sqlc.narg(member_id)::uuid IS NULL OR member_id = sqlc.narg(member_id)::uuid);

-- name: ListKPISheetSignatures :many
SELECT sheet_id, role, user_id, name, signed_at FROM kpi_sheet_signatures
WHERE sheet_id = ANY(sqlc.arg(sheet_ids)::uuid[])
ORDER BY signed_at;

-- name: CreateKPISheet :exec
INSERT INTO kpi_sheets (workspace_id, member_id, month, snapshot)
VALUES ($1, $2, $3, $4)
ON CONFLICT (workspace_id, member_id, month) DO NOTHING;

-- name: LockKPISheet :one
-- Serialises signing and unsigning of one sheet.
SELECT id FROM kpi_sheets
WHERE workspace_id = $1 AND member_id = $2 AND month = $3
FOR UPDATE;

-- name: InsertKPISheetSignature :exec
INSERT INTO kpi_sheet_signatures (sheet_id, role, user_id, name)
SELECT sqlc.arg(sheet_id), sqlc.arg(role), u.id, COALESCE(NULLIF(btrim(u.name), ''), u.alias)
FROM users u WHERE u.id = sqlc.arg(user_id);

-- name: DeleteKPISheetSignature :exec
DELETE FROM kpi_sheet_signatures WHERE sheet_id = $1 AND role = $2;

-- name: DeleteKPISheet :exec
DELETE FROM kpi_sheets WHERE id = $1;
