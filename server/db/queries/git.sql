-- name: GetGitConnection :one
SELECT * FROM git_connections WHERE id = $1;

-- name: GetGitConnectionByProject :one
SELECT * FROM git_connections WHERE project_id = $1;

-- name: ListGitConnections :many
SELECT c.*, p.name AS project_name
FROM git_connections c
JOIN projects p ON p.id = c.project_id AND p.deleted_at IS NULL
WHERE c.workspace_id = $1
ORDER BY p.name;

-- name: UpsertGitConnection :one
INSERT INTO git_connections (
    workspace_id, project_id, provider, base_url, repo_path, secret, enabled, merge_branch,
    rule_mr_opened_review, rule_mr_merged_done, rule_pipeline_failed_notify, created_by,
    rule_push_in_progress, rule_mr_closed_in_progress
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
ON CONFLICT (project_id) DO UPDATE SET
    provider = EXCLUDED.provider,
    base_url = EXCLUDED.base_url,
    repo_path = EXCLUDED.repo_path,
    enabled = EXCLUDED.enabled,
    merge_branch = EXCLUDED.merge_branch,
    rule_mr_opened_review = EXCLUDED.rule_mr_opened_review,
    rule_mr_merged_done = EXCLUDED.rule_mr_merged_done,
    rule_pipeline_failed_notify = EXCLUDED.rule_pipeline_failed_notify,
    rule_push_in_progress = EXCLUDED.rule_push_in_progress,
    rule_mr_closed_in_progress = EXCLUDED.rule_mr_closed_in_progress,
    last_error = CASE WHEN git_connections.repo_path <> EXCLUDED.repo_path OR git_connections.base_url <> EXCLUDED.base_url
                        OR git_connections.provider <> EXCLUDED.provider
                      THEN '' ELSE git_connections.last_error END
RETURNING *;

-- name: UpdateGitConnectionSecret :one
UPDATE git_connections SET secret = $2 WHERE project_id = $1 RETURNING *;

-- name: DeleteGitConnection :execrows
DELETE FROM git_connections WHERE project_id = $1;

-- name: TouchGitConnection :exec
UPDATE git_connections SET last_event_at = now(), last_error = $2 WHERE id = $1;

-- name: InsertGitDelivery :exec
INSERT INTO git_deliveries (connection_id, event_type, success, status_code, message)
VALUES ($1, $2, $3, $4, $5);

-- name: PruneGitDeliveries :exec
DELETE FROM git_deliveries
WHERE connection_id = $1 AND created_at < now() - interval '7 days';

-- name: ListGitDeliveries :many
SELECT id, event_type, success, status_code, message, created_at
FROM git_deliveries
WHERE connection_id = $1
ORDER BY created_at DESC
LIMIT 30;

-- name: GetProjectForGit :one
SELECT id, workspace_id, name FROM projects WHERE id = $1 AND deleted_at IS NULL;

-- name: FindTasksBySequence :many
SELECT id, sequence_no, status, title
FROM tasks
WHERE project_id = $1 AND sequence_no = ANY(sqlc.arg(sequence_nos)::int[]) AND deleted_at IS NULL;

-- name: ListBranchCommitTaskNumbers :many
-- Open tasks that have a commit pushed to the branch, so a merge request picks up the task codes
-- written in its commits even when its title, description and branch name carry none.
SELECT DISTINCT t.sequence_no
FROM task_git_links l
JOIN tasks t ON t.id = l.task_id
WHERE l.project_id = $1 AND l.kind = 'commit' AND l.ref = $2
  AND t.deleted_at IS NULL AND t.status NOT IN ('done', 'canceled');

-- name: FindProjectMemberByEmail :one
SELECT u.id
FROM users u
JOIN projects p ON p.id = sqlc.arg(project_id)
LEFT JOIN project_users pu ON pu.project_id = p.id AND pu.user_id = u.id
LEFT JOIN workspace_users wu ON wu.workspace_id = p.workspace_id AND wu.user_id = u.id
WHERE lower(u.email) = lower(sqlc.arg(email)::text) AND u.deleted_at IS NULL
  AND (pu.user_id IS NOT NULL OR wu.user_id IS NOT NULL)
LIMIT 1;

-- name: InsertGitEvent :one
INSERT INTO git_events (
    project_id, kind, action, ref, external_id, sha, title, url, commit_count,
    author_name, author_username, author_avatar, task_ids
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, sqlc.arg(task_ids)::uuid[])
RETURNING *;

-- name: ListGitEvents :many
SELECT * FROM git_events
WHERE project_id = sqlc.arg(project_id)
  AND (sqlc.arg(kind)::text = '' OR kind = sqlc.arg(kind)::text)
  AND (sqlc.arg(author)::text = '' OR author_username = sqlc.arg(author)::text)
  AND (sqlc.arg(ref)::text = '' OR ref = sqlc.arg(ref)::text)
ORDER BY created_at DESC
LIMIT sqlc.arg(row_limit) OFFSET sqlc.arg(row_offset);

-- name: GitEventSummary :one
SELECT
    (SELECT count(*) FROM (
        SELECT DISTINCT ON (e.external_id) e.action
        FROM git_events e
        WHERE e.project_id = sqlc.arg(project_id) AND e.kind = 'merge_request'
        ORDER BY e.external_id, e.created_at DESC
    ) mr WHERE mr.action NOT IN ('merged', 'closed'))::int AS open_mrs,
    (SELECT count(*) FROM git_events e
     WHERE e.project_id = sqlc.arg(project_id) AND e.kind = 'merge_request' AND e.action = 'merged'
       AND e.created_at > now() - interval '7 days')::int AS merged_week,
    (SELECT count(*) FROM (
        SELECT DISTINCT ON (e.ref) e.action
        FROM git_events e
        WHERE e.project_id = sqlc.arg(project_id) AND e.kind = 'pipeline' AND e.action IN ('success', 'failed')
        ORDER BY e.ref, e.created_at DESC
    ) pl WHERE pl.action = 'failed')::int AS failing_pipelines;

-- name: ListGitEventFilters :many
SELECT f.field::text AS field, f.value::text AS value
FROM (
    SELECT DISTINCT 'author' AS field, e.author_username AS value FROM git_events e
    WHERE e.project_id = sqlc.arg(project_id) AND e.author_username <> ''
    UNION
    SELECT DISTINCT 'ref' AS field, e.ref AS value FROM git_events e
    WHERE e.project_id = sqlc.arg(project_id) AND e.ref <> ''
) f
ORDER BY f.field, f.value
LIMIT 200;

-- name: UpsertTaskGitLink :one
INSERT INTO task_git_links (
    task_id, project_id, kind, external_id, title, url, ref, sha, state, author_name, author_username
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
ON CONFLICT (task_id, kind, external_id) DO UPDATE SET
    title = CASE WHEN EXCLUDED.title <> '' THEN EXCLUDED.title ELSE task_git_links.title END,
    url = CASE WHEN EXCLUDED.url <> '' THEN EXCLUDED.url ELSE task_git_links.url END,
    -- A commit keeps the first branch it was pushed to: GitHub/GitLab push the merged commits to the
    -- target branch before the merge request's "merged" event, which looks the tasks up by source branch.
    ref = CASE WHEN EXCLUDED.ref = '' OR (task_git_links.kind = 'commit' AND task_git_links.ref <> '')
               THEN task_git_links.ref ELSE EXCLUDED.ref END,
    sha = CASE WHEN EXCLUDED.sha <> '' THEN EXCLUDED.sha ELSE task_git_links.sha END,
    state = CASE WHEN EXCLUDED.state <> '' THEN EXCLUDED.state ELSE task_git_links.state END,
    pipeline_status = CASE WHEN EXCLUDED.sha <> '' AND EXCLUDED.sha <> task_git_links.sha THEN '' ELSE task_git_links.pipeline_status END
RETURNING *;

-- name: ListTaskGitLinks :many
SELECT * FROM task_git_links
WHERE task_id = $1
ORDER BY CASE kind WHEN 'merge_request' THEN 0 ELSE 1 END, updated_at DESC
LIMIT 100;

-- name: UpdateTaskGitLinkPipeline :many
UPDATE task_git_links
SET pipeline_status = sqlc.arg(status)::text
WHERE project_id = sqlc.arg(project_id)
  AND ((sqlc.arg(sha)::text <> '' AND sha = sqlc.arg(sha)::text)
       OR (sqlc.arg(mr_iid)::text <> '' AND kind = 'merge_request' AND external_id = sqlc.arg(mr_iid)::text))
RETURNING task_id;

-- name: GetTaskProjectForGit :one
SELECT project_id FROM tasks WHERE id = $1 AND deleted_at IS NULL;
