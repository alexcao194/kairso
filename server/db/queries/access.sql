-- name: GetWorkspaceAccess :one
-- The caller's role in a workspace together with the workspace's permission matrix and the
-- permissions of the custom roles the caller holds.
SELECT wu.role, w.role_permissions,
    COALESCE((
        SELECT array_agg(DISTINCT p.perm)::text[]
        FROM workspace_member_roles mr
        JOIN custom_roles r ON r.id = mr.role_id
        CROSS JOIN LATERAL unnest(r.permissions) AS p(perm)
        WHERE mr.workspace_id = wu.workspace_id AND mr.user_id = wu.user_id
    ), '{}'::text[])::text[] AS extra_permissions
FROM workspace_users wu
JOIN workspaces w ON w.id = wu.workspace_id
WHERE wu.workspace_id = $1 AND wu.user_id = $2 AND w.deleted_at IS NULL AND w.disabled_at IS NULL
LIMIT 1;

-- name: GetWorkspaceRolePermissions :one
SELECT role_permissions FROM workspaces WHERE id = $1 AND deleted_at IS NULL;

-- name: UpdateWorkspaceRolePermissions :one
UPDATE workspaces SET role_permissions = $2
WHERE id = $1 AND deleted_at IS NULL
RETURNING role_permissions;

-- name: ListWorkspaceMemberRoles :many
SELECT wu.user_id, wu.role,
    COALESCE((
        SELECT array_agg(DISTINCT p.perm)::text[]
        FROM workspace_member_roles mr
        JOIN custom_roles r ON r.id = mr.role_id
        CROSS JOIN LATERAL unnest(r.permissions) AS p(perm)
        WHERE mr.workspace_id = wu.workspace_id AND mr.user_id = wu.user_id
    ), '{}'::text[])::text[] AS extra_permissions
FROM workspace_users wu WHERE wu.workspace_id = $1;
