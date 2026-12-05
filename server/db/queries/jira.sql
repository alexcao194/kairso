-- ---- Import jobs ----

-- name: CreateJiraImport :one
INSERT INTO jira_imports (project_id, created_by, source, status, base_url, query, file_name)
VALUES (sqlc.arg(project_id), sqlc.arg(created_by), sqlc.arg(source), sqlc.arg(status), sqlc.arg(base_url), sqlc.arg(query), sqlc.arg(file_name))
RETURNING id, project_id, created_by, source, status, base_url, query, file_name, summary, result, progress, total, error, created_at, updated_at;

-- name: GetJiraImport :one
SELECT id, project_id, created_by, source, status, base_url, query, file_name, summary, result, progress, total, error, created_at, updated_at
FROM jira_imports
WHERE id = $1;

-- name: ListJiraImports :many
SELECT id, project_id, created_by, source, status, base_url, query, file_name, summary, result, progress, total, error, created_at, updated_at
FROM jira_imports
WHERE project_id = $1
ORDER BY created_at DESC
LIMIT 10;

-- name: GetJiraImportIssues :one
SELECT issues FROM jira_imports WHERE id = $1;

-- name: SetJiraImportFetched :exec
UPDATE jira_imports
SET status = 'ready', issues = sqlc.arg(issues), summary = sqlc.arg(summary), total = sqlc.arg(total),
    progress = 0, error = ''
WHERE id = sqlc.arg(id);

-- name: StartJiraImportRun :one
-- Moves a ready import to importing; false when it was not ready (already running, done or gone).
WITH updated AS (
    UPDATE jira_imports SET status = 'importing', progress = 0, error = ''
    WHERE id = sqlc.arg(id) AND status = 'ready'
    RETURNING id
)
SELECT EXISTS (SELECT 1 FROM updated)::boolean;

-- name: SetJiraImportProgress :exec
UPDATE jira_imports SET progress = sqlc.arg(progress), total = sqlc.arg(total) WHERE id = sqlc.arg(id);

-- name: FinishJiraImport :exec
UPDATE jira_imports
SET status = 'done', result = sqlc.arg(result), progress = total, issues = '[]'::jsonb, error = ''
WHERE id = sqlc.arg(id);

-- name: FailJiraImport :exec
-- A failed read drops the issues; a failed run keeps them so it can be retried.
UPDATE jira_imports
SET status = CASE WHEN status = 'importing' THEN 'ready' ELSE 'failed' END,
    error = sqlc.arg(error)
WHERE id = sqlc.arg(id);

-- name: FailInterruptedJiraImports :exec
UPDATE jira_imports
SET status = CASE WHEN status = 'importing' THEN 'ready' ELSE 'failed' END,
    error = sqlc.arg(error)
WHERE status IN ('fetching', 'importing');

-- name: DeleteJiraImport :exec
DELETE FROM jira_imports WHERE id = $1;

-- name: PurgeOldJiraImports :exec
-- Imports nobody finished are dropped after a week; finished ones keep their result.
DELETE FROM jira_imports
WHERE status IN ('ready', 'failed') AND updated_at < NOW() - INTERVAL '7 days';

-- ---- Import lookups ----

-- name: ListJiraAssignableMembers :many
SELECT u.id, u.name, COALESCE(u.email, '')::text AS email
FROM users u
JOIN projects p ON p.id = sqlc.arg(project_id)
WHERE u.deleted_at IS NULL
  AND (EXISTS (SELECT 1 FROM project_users pu WHERE pu.project_id = p.id AND pu.user_id = u.id)
       OR EXISTS (SELECT 1 FROM workspace_users wu WHERE wu.workspace_id = p.workspace_id AND wu.user_id = u.id))
ORDER BY u.name;

-- name: ListJiraLinkedIssues :many
SELECT l.issue_key, l.task_id
FROM jira_issue_links l
JOIN tasks t ON t.id = l.task_id AND t.deleted_at IS NULL
WHERE l.project_id = $1;

-- name: UpsertJiraIssueLink :exec
INSERT INTO jira_issue_links (project_id, issue_key, task_id)
VALUES (sqlc.arg(project_id), sqlc.arg(issue_key), sqlc.arg(task_id))
ON CONFLICT (project_id, issue_key) DO UPDATE SET task_id = EXCLUDED.task_id, created_at = NOW();

-- name: ListJiraProjectModules :many
SELECT id, name FROM modules WHERE project_id = $1 AND deleted_at IS NULL;

-- name: ListJiraProjectLabels :many
SELECT id, name FROM task_labels WHERE project_id = $1 AND deleted_at IS NULL;

-- name: ReserveProjectTaskSequence :one
-- Reserves n task numbers at once; returns the last one, so the reserved range ends there.
UPDATE projects
SET task_sequence_counter = task_sequence_counter + sqlc.arg(n)::int
WHERE id = sqlc.arg(id)
RETURNING task_sequence_counter;

-- name: InsertImportedModule :one
INSERT INTO modules (project_id, name, start_date, end_date, scrum_status, released_at)
VALUES (sqlc.arg(project_id), sqlc.arg(name), sqlc.narg(start_date), sqlc.narg(end_date),
        sqlc.arg(scrum_status)::module_scrum_status, sqlc.narg(released_at))
RETURNING id;

-- name: InsertImportedTask :one
INSERT INTO tasks (
    project_id, module_id, created_by_id, parent_id, title, description, status, priority,
    start_date, end_date, first_completed_at, estimation, archived, return_count, sequence_no, created_at, updated_at
) VALUES (
    sqlc.arg(project_id), sqlc.narg(module_id), sqlc.arg(created_by_id), sqlc.narg(parent_id),
    sqlc.arg(title), NULLIF(sqlc.arg(description)::text, ''), sqlc.arg(status)::task_status, sqlc.arg(priority),
    sqlc.narg(start_date), sqlc.narg(end_date), sqlc.narg(first_completed_at), sqlc.arg(estimation),
    false, 0, sqlc.arg(sequence_no), sqlc.arg(created_at), sqlc.arg(updated_at)
)
RETURNING id;

-- name: InsertImportedTaskComment :exec
INSERT INTO task_comments (task_id, author_id, content, created_at, updated_at)
VALUES (sqlc.arg(task_id), sqlc.arg(author_id), sqlc.arg(content), sqlc.arg(created_at), sqlc.arg(created_at));

-- name: InsertImportedTaskWorker :exec
INSERT INTO task_workers (task_id, user_id, weight)
VALUES (sqlc.arg(task_id), sqlc.arg(user_id), 1)
ON CONFLICT (task_id, user_id) DO NOTHING;

-- ---- Export ----

-- name: ListJiraExportTasks :many
SELECT t.id, t.sequence_no, t.title, COALESCE(t.description, '')::text AS description, t.status, t.priority,
       t.start_date, t.end_date, t.estimation, t.created_at, t.updated_at, t.first_completed_at,
       t.parent_id, t.module_id, t.archived,
       COALESCE(u.name, '')::text AS creator_name, COALESCE(u.email, '')::text AS creator_email
FROM tasks t
LEFT JOIN users u ON u.id = t.created_by_id
WHERE t.project_id = $1 AND t.deleted_at IS NULL
ORDER BY t.sequence_no;

-- name: ListJiraExportModules :many
SELECT id, name, start_date, end_date, scrum_status, released_at, created_at
FROM modules
WHERE project_id = $1 AND deleted_at IS NULL
ORDER BY created_at;

-- name: ListJiraExportSprints :many
SELECT s.id, s.module_id, s.name, s.start_date, s.end_date, s.status
FROM module_sprints s
JOIN modules m ON m.id = s.module_id AND m.deleted_at IS NULL
WHERE m.project_id = $1
ORDER BY s.start_date;

-- name: ListJiraExportWorkers :many
SELECT tw.task_id, u.name, COALESCE(u.email, '')::text AS email
FROM task_workers tw
JOIN tasks t ON t.id = tw.task_id AND t.deleted_at IS NULL
JOIN users u ON u.id = tw.user_id AND u.deleted_at IS NULL
WHERE t.project_id = $1
ORDER BY tw.weight DESC, u.name;

-- name: ListJiraExportLabels :many
SELECT tlt.task_id, l.name
FROM task_label_tasks tlt
JOIN task_labels l ON l.id = tlt.label_id AND l.deleted_at IS NULL
JOIN tasks t ON t.id = tlt.task_id AND t.deleted_at IS NULL
WHERE t.project_id = $1
ORDER BY l.name;

-- name: ListJiraExportComments :many
SELECT c.task_id, c.created_at, c.content, u.name, COALESCE(u.email, '')::text AS email
FROM task_comments c
JOIN tasks t ON t.id = c.task_id AND t.deleted_at IS NULL
JOIN users u ON u.id = c.author_id
WHERE t.project_id = $1
ORDER BY c.created_at;

-- name: ListJiraExportAttachments :many
SELECT a.entity_id AS task_id, a.created_at, a.file_name, a.file_url, u.name, COALESCE(u.email, '')::text AS email
FROM entity_attachments a
JOIN tasks t ON t.id = a.entity_id AND t.deleted_at IS NULL
JOIN users u ON u.id = a.uploader_id
WHERE a.entity_type = 'task' AND t.project_id = $1
ORDER BY a.created_at;

-- name: ListJiraExportIssueKeys :many
SELECT l.task_id, l.issue_key
FROM jira_issue_links l
WHERE l.project_id = $1;
