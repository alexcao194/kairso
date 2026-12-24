-- Instance administration (self-hosted installs).

-- ---------- settings ----------

-- name: GetInstanceSettings :one
SELECT * FROM instance_settings WHERE id = 1;

-- name: UpdateInstanceSettings :one
UPDATE instance_settings
SET instance_name = sqlc.arg(instance_name),
    signup_mode = sqlc.arg(signup_mode),
    allowed_domains = sqlc.arg(allowed_domains)::text[],
    allowed_emails = sqlc.arg(allowed_emails)::text[],
    max_workspaces_per_user = sqlc.arg(max_workspaces_per_user),
    announcement = sqlc.arg(announcement),
    announcement_level = sqlc.arg(announcement_level),
    updated_at = now(),
    updated_by = sqlc.arg(updated_by)
WHERE id = 1
RETURNING *;

-- ---------- users: gate and bootstrap ----------

-- name: GetUserAdminState :one
SELECT u.id, u.name, u.alias, u.email, u.email_verified, u.is_instance_admin, u.disabled_at, c.sessions_valid_after
FROM users u LEFT JOIN user_credentials c ON c.user_id = u.id
WHERE u.id = $1 AND u.deleted_at IS NULL;

-- name: CountInstanceAdmins :one
SELECT count(*)::int FROM users WHERE is_instance_admin AND deleted_at IS NULL AND disabled_at IS NULL;

-- name: SetUserInstanceAdmin :exec
UPDATE users SET is_instance_admin = sqlc.arg(is_admin), updated_at = now() WHERE id = sqlc.arg(id) AND deleted_at IS NULL;

-- name: SetUserDisabled :exec
UPDATE users
SET disabled_at = CASE WHEN sqlc.arg(disabled)::boolean THEN COALESCE(disabled_at, now()) ELSE NULL END,
    updated_at = now()
WHERE id = sqlc.arg(id) AND deleted_at IS NULL;

-- name: AdminUpdateUserProfile :exec
-- A changed email has to be verified again.
UPDATE users
SET name = sqlc.arg(name), alias = sqlc.arg(alias),
    email_verified = email_verified AND lower(COALESCE(email, '')) = lower(sqlc.arg(email)::text),
    email = NULLIF(sqlc.arg(email)::text, '')
WHERE id = sqlc.arg(id) AND deleted_at IS NULL;

-- name: DeleteUserCredentials :exec
DELETE FROM user_credentials WHERE user_id = $1;

-- name: DeleteUserAuthTokens :exec
DELETE FROM auth_tokens WHERE user_id = $1;

-- name: RevokeUserApiKeys :exec
UPDATE api_keys SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL;

-- name: SoftDeleteUser :exec
-- Keeps the row (tasks, comments and history still point at it) but frees the unique alias,
-- email and Firebase UID so the person could sign up again later.
UPDATE users
SET deleted_at = now(), disabled_at = COALESCE(disabled_at, now()), is_instance_admin = false,
    alias = left(alias, 200) || '-deleted-' || left(id::text, 8),
    email = NULL,
    firebase_uid = 'deleted:' || id::text,
    updated_at = now()
WHERE id = $1 AND deleted_at IS NULL;

-- ---------- dashboard ----------

-- name: AdminCounts :one
SELECT
  (SELECT count(*) FROM users WHERE deleted_at IS NULL)::int AS users,
  (SELECT count(*) FROM users WHERE deleted_at IS NULL AND disabled_at IS NOT NULL)::int AS disabled_users,
  (SELECT count(*) FROM users WHERE deleted_at IS NULL AND is_instance_admin)::int AS admins,
  (SELECT count(*) FROM users WHERE deleted_at IS NULL AND last_sign_in_at > now() - interval '7 days')::int AS active_7d,
  (SELECT count(*) FROM users WHERE deleted_at IS NULL AND last_sign_in_at > now() - interval '30 days')::int AS active_30d,
  (SELECT count(*) FROM workspaces WHERE deleted_at IS NULL)::int AS workspaces,
  (SELECT count(*) FROM workspaces WHERE deleted_at IS NULL AND disabled_at IS NOT NULL)::int AS disabled_workspaces,
  (SELECT count(*) FROM projects p JOIN workspaces w ON w.id = p.workspace_id AND w.deleted_at IS NULL WHERE p.deleted_at IS NULL)::int AS projects,
  (SELECT count(*) FROM tasks t WHERE t.deleted_at IS NULL)::int AS tasks,
  (SELECT count(*) FROM tasks t WHERE t.deleted_at IS NULL AND t.created_at > now() - interval '7 days')::int AS tasks_7d,
  (SELECT count(*) FROM api_keys WHERE revoked_at IS NULL AND (expires_at IS NULL OR expires_at > now()))::int AS api_keys,
  (
    COALESCE((SELECT sum(size_bytes) FROM files WHERE deleted_at IS NULL), 0)
    + COALESCE((SELECT sum(size_bytes) FROM entity_attachments), 0)
    + COALESCE((SELECT sum(size_bytes) FROM project_files), 0)
    + COALESCE((SELECT sum(size_bytes) FROM workspace_files), 0)
  )::bigint AS storage_bytes;

-- name: AdminWeeklyGrowth :many
-- New users, workspaces and tasks per week for the last `weeks` weeks (oldest first).
WITH weeks AS (
  SELECT generate_series(date_trunc('week', now()) - (sqlc.arg(weeks)::int - 1) * interval '1 week', date_trunc('week', now()), interval '1 week') AS week
)
SELECT
  w.week::timestamptz AS week,
  (SELECT count(*) FROM users u WHERE u.created_at >= w.week AND u.created_at < w.week + interval '1 week')::int AS users,
  (SELECT count(*) FROM workspaces x WHERE x.created_at >= w.week AND x.created_at < w.week + interval '1 week')::int AS workspaces,
  (SELECT count(*) FROM tasks t WHERE t.created_at >= w.week AND t.created_at < w.week + interval '1 week')::int AS tasks
FROM weeks w
ORDER BY w.week;

-- name: AdminWebhookFailures :one
SELECT
  count(*) FILTER (WHERE NOT success)::int AS failed_24h,
  count(*)::int AS total_24h
FROM webhook_deliveries WHERE created_at > now() - interval '24 hours';

-- ---------- users list ----------

-- name: AdminListUsers :many
SELECT u.id, u.name, u.alias, u.email, u.avatar, u.created_at, u.last_sign_in_at,
       u.is_instance_admin, u.disabled_at, u.firebase_provider, u.email_verified,
       EXISTS (SELECT 1 FROM user_credentials c WHERE c.user_id = u.id AND c.password_hash IS NOT NULL) AS has_password,
       (SELECT count(*) FROM workspace_users wu JOIN workspaces w ON w.id = wu.workspace_id AND w.deleted_at IS NULL WHERE wu.user_id = u.id)::int AS workspaces
FROM users u
WHERE u.deleted_at IS NULL
  AND (sqlc.narg(q)::text IS NULL OR u.name ILIKE '%' || sqlc.narg(q) || '%' OR u.alias ILIKE '%' || sqlc.narg(q) || '%' OR u.email ILIKE '%' || sqlc.narg(q) || '%')
  AND (sqlc.narg(status)::text IS NULL
       OR (sqlc.narg(status) = 'admin' AND u.is_instance_admin)
       OR (sqlc.narg(status) = 'disabled' AND u.disabled_at IS NOT NULL)
       OR (sqlc.narg(status) = 'active' AND u.disabled_at IS NULL))
ORDER BY u.created_at DESC
LIMIT sqlc.arg(row_limit) OFFSET sqlc.arg(row_offset);

-- name: AdminGetUser :one
SELECT u.id, u.name, u.alias, u.email, u.avatar, u.created_at, u.last_sign_in_at,
       u.is_instance_admin, u.disabled_at, u.firebase_provider, u.email_verified,
       EXISTS (SELECT 1 FROM user_credentials c WHERE c.user_id = u.id AND c.password_hash IS NOT NULL) AS has_password,
       (SELECT count(*) FROM workspace_users wu JOIN workspaces w ON w.id = wu.workspace_id AND w.deleted_at IS NULL WHERE wu.user_id = u.id)::int AS workspaces
FROM users u
WHERE u.id = $1 AND u.deleted_at IS NULL;

-- name: AdminUserWorkspaces :many
SELECT w.id, w.name, wu.role
FROM workspace_users wu JOIN workspaces w ON w.id = wu.workspace_id AND w.deleted_at IS NULL
WHERE wu.user_id = $1
ORDER BY w.name;

-- ---------- workspaces ----------

-- name: AdminListWorkspaces :many
SELECT w.id, w.name, w.avatar, w.created_at, w.disabled_at,
       owner.id AS owner_id, COALESCE(owner.name, '') AS owner_name, owner.email AS owner_email,
       (SELECT count(*) FROM workspace_users wu WHERE wu.workspace_id = w.id)::int AS members,
       (SELECT count(*) FROM projects p WHERE p.workspace_id = w.id AND p.deleted_at IS NULL)::int AS projects,
       (SELECT count(*) FROM tasks t JOIN projects p ON p.id = t.project_id WHERE p.workspace_id = w.id AND t.deleted_at IS NULL)::int AS tasks,
       (SELECT max(t.updated_at) FROM tasks t JOIN projects p ON p.id = t.project_id WHERE p.workspace_id = w.id)::timestamptz AS last_activity,
       (COALESCE((SELECT sum(f.size_bytes) FROM files f WHERE f.workspace_id = w.id AND f.deleted_at IS NULL), 0)
        + COALESCE((SELECT sum(wf.size_bytes) FROM workspace_files wf WHERE wf.workspace_id = w.id), 0)
        + COALESCE((SELECT sum(pf.size_bytes) FROM project_files pf JOIN projects p ON p.id = pf.project_id WHERE p.workspace_id = w.id), 0))::bigint AS storage_bytes
FROM workspaces w
LEFT JOIN LATERAL (
  SELECT u.id, u.name, u.email FROM workspace_users wu JOIN users u ON u.id = wu.user_id
  WHERE wu.workspace_id = w.id AND wu.role = 'holder' ORDER BY u.created_at LIMIT 1
) owner ON true
WHERE w.deleted_at IS NULL
  AND (sqlc.narg(q)::text IS NULL OR w.name ILIKE '%' || sqlc.narg(q) || '%' OR owner.name ILIKE '%' || sqlc.narg(q) || '%' OR owner.email ILIKE '%' || sqlc.narg(q) || '%')
ORDER BY w.created_at DESC
LIMIT sqlc.arg(row_limit) OFFSET sqlc.arg(row_offset);

-- name: AdminGetWorkspace :one
SELECT id, name, disabled_at FROM workspaces WHERE id = $1 AND deleted_at IS NULL;

-- name: SetWorkspaceDisabled :exec
UPDATE workspaces
SET disabled_at = CASE WHEN sqlc.arg(disabled)::boolean THEN COALESCE(disabled_at, now()) ELSE NULL END,
    updated_at = now()
WHERE id = sqlc.arg(id) AND deleted_at IS NULL;

-- name: AdminRenameWorkspace :exec
UPDATE workspaces SET name = sqlc.arg(name), updated_at = now() WHERE id = sqlc.arg(id) AND deleted_at IS NULL;

-- name: AdminSoftDeleteWorkspace :exec
UPDATE workspaces SET deleted_at = now(), updated_at = now() WHERE id = $1 AND deleted_at IS NULL;

-- name: DemoteWorkspaceHolders :exec
UPDATE workspace_users SET role = 'admin' WHERE workspace_id = $1 AND role = 'holder';

-- name: UpsertWorkspaceHolder :exec
INSERT INTO workspace_users (workspace_id, user_id, role) VALUES ($1, $2, 'holder')
ON CONFLICT (workspace_id, user_id) DO UPDATE SET role = 'holder';

-- name: CountUserWorkspacesHeld :one
-- Workspaces the user owns, for the per-user workspace quota.
SELECT count(*)::int FROM workspace_users wu
JOIN workspaces w ON w.id = wu.workspace_id AND w.deleted_at IS NULL
WHERE wu.user_id = $1 AND wu.role = 'holder';

-- ---------- audit ----------

-- name: InsertAdminAudit :exec
INSERT INTO admin_audit_logs (actor_id, action, target_type, target_id, detail)
VALUES ($1, $2, $3, $4, $5);

-- name: AdminListAudit :many
SELECT a.id, a.action, a.target_type, a.target_id, a.detail, a.created_at,
       u.id AS actor_id, u.name AS actor_name, u.alias AS actor_alias
FROM admin_audit_logs a LEFT JOIN users u ON u.id = a.actor_id
ORDER BY a.created_at DESC
LIMIT sqlc.arg(row_limit) OFFSET sqlc.arg(row_offset);
