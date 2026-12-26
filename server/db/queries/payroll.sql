-- name: ListSalariesForMonth :many
-- The salary in force in a month, by member.
SELECT DISTINCT ON (member_id) member_id, amount, from_month
FROM member_salaries
WHERE workspace_id = sqlc.arg(workspace_id) AND from_month <= sqlc.arg(month)::date
  AND (sqlc.narg(member_id)::uuid IS NULL OR member_id = sqlc.narg(member_id)::uuid)
ORDER BY member_id, from_month DESC;

-- name: ListMemberSalaries :many
SELECT from_month, amount, updated_at FROM member_salaries
WHERE workspace_id = $1 AND member_id = $2
ORDER BY from_month DESC;

-- name: UpsertMemberSalary :exec
INSERT INTO member_salaries (workspace_id, member_id, from_month, amount, updated_by)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (workspace_id, member_id, from_month) DO UPDATE
SET amount = EXCLUDED.amount, updated_by = EXCLUDED.updated_by, updated_at = now();

-- name: DeleteMemberSalary :execrows
DELETE FROM member_salaries WHERE workspace_id = $1 AND member_id = $2 AND from_month = $3;

-- name: GetPayrollSettingsForMonth :one
SELECT * FROM payroll_settings
WHERE workspace_id = $1 AND from_month <= $2
ORDER BY from_month DESC LIMIT 1;

-- name: UpsertPayrollSettings :exec
INSERT INTO payroll_settings (workspace_id, from_month, standard_hours, standard_kpi, tax_percent, updated_by)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (workspace_id, from_month) DO UPDATE
SET standard_hours = EXCLUDED.standard_hours, standard_kpi = EXCLUDED.standard_kpi,
    tax_percent = EXCLUDED.tax_percent, updated_by = EXCLUDED.updated_by, updated_at = now();

-- name: ListPayrollNotes :many
SELECT member_id, note FROM payroll_notes
WHERE workspace_id = sqlc.arg(workspace_id) AND month = sqlc.arg(month)
  AND (sqlc.narg(member_id)::uuid IS NULL OR member_id = sqlc.narg(member_id)::uuid);

-- name: UpsertPayrollNote :exec
INSERT INTO payroll_notes (workspace_id, member_id, month, note) VALUES ($1, $2, $3, $4)
ON CONFLICT (workspace_id, member_id, month) DO UPDATE SET note = EXCLUDED.note;

-- name: ListBankAccounts :many
SELECT * FROM member_bank_accounts
WHERE workspace_id = sqlc.arg(workspace_id)
  AND (sqlc.narg(member_id)::uuid IS NULL OR member_id = sqlc.narg(member_id)::uuid)
ORDER BY member_id, is_primary DESC, created_at;

-- name: LockWorkspaceMember :one
-- Serialises changes to one member's bank accounts.
SELECT user_id FROM workspace_users WHERE workspace_id = $1 AND user_id = $2 FOR UPDATE;

-- name: ClearPrimaryBankAccount :exec
UPDATE member_bank_accounts SET is_primary = false, updated_at = now()
WHERE workspace_id = $1 AND member_id = $2 AND is_primary;

-- name: CreateBankAccount :one
INSERT INTO member_bank_accounts (workspace_id, member_id, bank_name, account_number, account_holder, branch, is_primary, qr_url)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING *;

-- name: UpdateBankAccount :one
UPDATE member_bank_accounts SET bank_name = $4, account_number = $5, account_holder = $6, branch = $7, is_primary = $8, qr_url = $9, updated_at = now()
WHERE id = $1 AND workspace_id = $2 AND member_id = $3 RETURNING *;

-- name: DeleteBankAccount :execrows
DELETE FROM member_bank_accounts WHERE id = $1 AND workspace_id = $2 AND member_id = $3;
