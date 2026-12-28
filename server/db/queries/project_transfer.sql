-- Moving a project to another workspace. Everything keyed by project_id follows on its own; these
-- move the rows that also carry a workspace_id.

-- name: ProjectTransferSummary :one
SELECT
    (SELECT count(*) FROM modules m WHERE m.project_id = sqlc.arg(project_id) AND m.deleted_at IS NULL)::int AS module_count,
    (SELECT count(*) FROM tasks t WHERE t.project_id = sqlc.arg(project_id) AND t.deleted_at IS NULL)::int AS task_count,
    (SELECT count(*) FROM meeting_minutes mm WHERE mm.project_id = sqlc.arg(project_id))::int AS meeting_count,
    (SELECT count(DISTINCT q.number) FROM quotes q WHERE q.project_id = sqlc.arg(project_id))::int AS quote_count,
    (SELECT count(DISTINCT q.number) FROM quotes q WHERE q.project_id = sqlc.arg(project_id)
        AND EXISTS (SELECT 1 FROM quotes o WHERE o.workspace_id = sqlc.arg(target_id) AND o.number = q.number))::int AS renumbered_quote_count;

-- name: ListProjectMembersOutsideWorkspace :many
SELECT pu.project_id, pu.user_id, u.alias, u.name, COALESCE(u.avatar, '')::text AS avatar, pu.role
FROM project_users pu
JOIN users u ON u.id = pu.user_id
WHERE pu.project_id = sqlc.arg(project_id)
  AND NOT EXISTS (SELECT 1 FROM workspace_users wu WHERE wu.workspace_id = sqlc.arg(target_id) AND wu.user_id = pu.user_id)
ORDER BY u.name;

-- name: ListProjectFolderTree :many
-- The project's folders with everything below them, the trash included.
WITH RECURSIVE tree AS (
    SELECT f.id FROM file_folders f
    WHERE f.project_id = sqlc.arg(project_id)
       OR f.module_id IN (SELECT m.id FROM modules m WHERE m.project_id = sqlc.arg(project_id))
    UNION
    SELECT c.id FROM file_folders c JOIN tree t ON c.parent_id = t.id
)
SELECT tree.id FROM tree;

-- name: CountFilesInFolders :one
SELECT count(*)::int FROM files WHERE folder_id = ANY(sqlc.arg(folders)::uuid[]) AND deleted_at IS NULL;

-- name: SetProjectWorkspace :one
UPDATE projects SET workspace_id = sqlc.arg(target_id)
WHERE id = sqlc.arg(project_id) AND deleted_at IS NULL
RETURNING id, created_at, updated_at, deleted_at, name, workspace_id, avatar, task_sequence_counter, feedback_sequence_counter;

-- name: MoveFoldersToWorkspace :exec
-- A folder whose parent stays behind goes to the top level.
UPDATE file_folders SET workspace_id = sqlc.arg(target_id),
    parent_id = CASE WHEN parent_id = ANY(sqlc.arg(folders)::uuid[]) THEN parent_id END
WHERE id = ANY(sqlc.arg(folders)::uuid[]);

-- name: MoveFilesToWorkspace :exec
UPDATE files SET workspace_id = sqlc.arg(target_id) WHERE folder_id = ANY(sqlc.arg(folders)::uuid[]);

-- name: MoveMeetingsToWorkspace :exec
UPDATE meeting_minutes SET workspace_id = sqlc.arg(target_id) WHERE project_id = sqlc.arg(project_id);

-- name: MoveGitConnectionToWorkspace :exec
UPDATE git_connections SET workspace_id = sqlc.arg(target_id) WHERE project_id = sqlc.arg(project_id);

-- name: MoveNotificationsToWorkspace :exec
UPDATE notifications SET workspace_id = sqlc.arg(target_id),
    data = CASE WHEN data ? 'workspaceId' THEN jsonb_set(data, '{workspaceId}', to_jsonb((sqlc.arg(target_id)::uuid)::text)) ELSE data END
WHERE workspace_id = sqlc.arg(source_id) AND data->>'projectId' = (sqlc.arg(project_id)::uuid)::text;

-- name: CopyQuoteCustomers :exec
-- Customers belong to the workspace: copy the ones on the project's quotes that the target lacks.
INSERT INTO customers (workspace_id, name, tax_code, address, contact_name, email, phone, note)
SELECT DISTINCT ON (lower(c.name), c.tax_code) sqlc.arg(target_id)::uuid, c.name, c.tax_code, c.address, c.contact_name, c.email, c.phone, c.note
FROM customers c
WHERE c.id IN (SELECT q.customer_id FROM quotes q WHERE q.project_id = sqlc.arg(project_id))
  AND NOT EXISTS (
    SELECT 1 FROM customers e
    WHERE e.workspace_id = sqlc.arg(target_id)::uuid AND lower(e.name) = lower(c.name) AND e.tax_code = c.tax_code
  )
ORDER BY lower(c.name), c.tax_code, c.updated_at DESC;

-- name: ListTakenQuoteNumbers :many
SELECT DISTINCT q.number FROM quotes q
WHERE q.project_id = sqlc.arg(project_id)
  AND EXISTS (SELECT 1 FROM quotes o WHERE o.workspace_id = sqlc.arg(target_id) AND o.number = q.number)
ORDER BY q.number;

-- name: QuoteNumberExists :one
SELECT EXISTS (
    SELECT 1 FROM quotes q
    WHERE q.number = sqlc.arg(number) AND (q.workspace_id = sqlc.arg(target_id) OR q.project_id = sqlc.arg(project_id))
);

-- name: RenumberProjectQuote :exec
UPDATE quotes SET number = sqlc.arg(new_number)
WHERE project_id = sqlc.arg(project_id) AND number = sqlc.arg(old_number);

-- name: MoveQuotesToWorkspace :exec
UPDATE quotes q SET workspace_id = sqlc.arg(target_id)::uuid,
    customer_id = (
        SELECT e.id FROM customers c
        JOIN customers e ON e.workspace_id = sqlc.arg(target_id)::uuid AND lower(e.name) = lower(c.name) AND e.tax_code = c.tax_code
        WHERE c.id = q.customer_id
        ORDER BY e.created_at LIMIT 1
    )
WHERE q.project_id = sqlc.arg(project_id);

-- name: RaiseQuoteCounters :exec
-- New quotes are numbered after the ones that moved in.
INSERT INTO quote_counters (workspace_id, year, last_number)
SELECT sqlc.arg(target_id)::uuid, x.m[1]::int, max(x.m[2]::int)
FROM (
    SELECT regexp_match(q.number, '-(20[0-9]{2})-([0-9]{1,8})$') AS m
    FROM quotes q WHERE q.project_id = sqlc.arg(project_id)
) x
WHERE x.m IS NOT NULL
GROUP BY x.m[1]::int
ON CONFLICT (workspace_id, year) DO UPDATE SET last_number = GREATEST(quote_counters.last_number, EXCLUDED.last_number);

-- name: DeleteProjectMembersOutsideWorkspace :exec
DELETE FROM project_users pu
WHERE pu.project_id = sqlc.arg(project_id)
  AND NOT EXISTS (SELECT 1 FROM workspace_users wu WHERE wu.workspace_id = sqlc.arg(target_id) AND wu.user_id = pu.user_id);

-- name: ListProjectMemberRoles :many
SELECT user_id, role FROM project_users WHERE project_id = $1;

-- name: GetActiveWorkspaceName :one
SELECT name FROM workspaces WHERE id = $1 AND deleted_at IS NULL AND disabled_at IS NULL;

-- name: ListTransferTargets :many
-- Other workspaces the caller runs, when they also run the source.
SELECT w.id, w.name, COALESCE(w.avatar, '')::text AS avatar
FROM workspaces w
JOIN workspace_users wu ON wu.workspace_id = w.id AND wu.user_id = sqlc.arg(user_id) AND wu.role IN ('holder', 'admin')
WHERE w.id <> sqlc.arg(source_id) AND w.deleted_at IS NULL AND w.disabled_at IS NULL
  AND EXISTS (SELECT 1 FROM workspace_users s WHERE s.workspace_id = sqlc.arg(source_id) AND s.user_id = sqlc.arg(user_id) AND s.role IN ('holder', 'admin'))
ORDER BY lower(w.name);
