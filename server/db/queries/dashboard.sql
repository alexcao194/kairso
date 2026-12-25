-- name: ListDashboardTasks :many
-- Tasks that matter to the months from since on: open ones, and those created, finished or due
-- since then. Archived tasks count only once finished.
SELECT t.id, t.project_id, t.module_id, t.sequence_no, t.title, t.status, t.priority, t.created_at,
       t.end_date, t.first_completed_at, t.estimation, t.return_count,
       COALESCE((SELECT array_agg(tw.user_id ORDER BY tw.weight DESC, tw.user_id) FROM task_workers tw WHERE tw.task_id = t.id), '{}')::uuid[] AS workers,
       COALESCE((SELECT array_agg(tf.user_id) FROM task_fault_holders tf WHERE tf.task_id = t.id), '{}')::uuid[] AS faults
FROM tasks t
JOIN projects p ON p.id = t.project_id AND p.deleted_at IS NULL
WHERE p.workspace_id = sqlc.arg(workspace_id) AND t.deleted_at IS NULL
  AND (sqlc.narg(project_id)::uuid IS NULL OR t.project_id = sqlc.narg(project_id)::uuid)
  AND (sqlc.narg(module_id)::uuid IS NULL OR t.module_id = sqlc.narg(module_id)::uuid)
  AND (sqlc.narg(member_id)::uuid IS NULL
       OR EXISTS (SELECT 1 FROM task_workers tw WHERE tw.task_id = t.id AND tw.user_id = sqlc.narg(member_id)::uuid)
       OR EXISTS (SELECT 1 FROM task_fault_holders tf WHERE tf.task_id = t.id AND tf.user_id = sqlc.narg(member_id)::uuid))
  AND (t.archived = false OR t.status IN ('review'::task_status, 'done'::task_status))
  AND (t.status NOT IN ('review'::task_status, 'done'::task_status, 'canceled'::task_status)
       OR t.created_at >= sqlc.arg(since)::timestamptz
       OR t.first_completed_at >= sqlc.arg(since)::timestamptz
       OR t.end_date >= sqlc.arg(since)::timestamptz);

-- name: ListDashboardProgress :many
-- All-time task counts by project and module.
SELECT p.id AS project_id, p.name AS project_name, m.id AS module_id, COALESCE(m.name, '') AS module_name,
       COUNT(t.id) FILTER (WHERE t.status <> 'canceled'::task_status) AS total,
       COUNT(t.id) FILTER (WHERE t.status = 'done'::task_status) AS done
FROM projects p
LEFT JOIN tasks t ON t.project_id = p.id AND t.deleted_at IS NULL
LEFT JOIN modules m ON m.id = t.module_id AND m.deleted_at IS NULL
WHERE p.workspace_id = sqlc.arg(workspace_id) AND p.deleted_at IS NULL
  AND (sqlc.narg(project_id)::uuid IS NULL OR p.id = sqlc.narg(project_id)::uuid)
GROUP BY p.id, p.name, m.id, m.name;

-- name: CountDashboardFeedback :one
SELECT COUNT(*) FILTER (WHERE f.created_at >= sqlc.arg(from_time)::timestamptz AND f.created_at < sqlc.arg(to_time)::timestamptz) AS received,
       COUNT(*) FILTER (WHERE f.created_at >= sqlc.arg(from_time)::timestamptz AND f.created_at < sqlc.arg(to_time)::timestamptz AND f.status IN ('resolved', 'deployed')) AS resolved,
       COUNT(*) FILTER (WHERE f.status NOT IN ('resolved', 'deployed', 'canceled')) AS open
FROM project_feedbacks f
JOIN projects p ON p.id = f.project_id AND p.deleted_at IS NULL
WHERE p.workspace_id = sqlc.arg(workspace_id) AND f.deleted_at IS NULL
  AND (sqlc.narg(project_id)::uuid IS NULL OR p.id = sqlc.narg(project_id)::uuid);

-- name: CountDashboardMeetings :one
SELECT COUNT(*) FROM meeting_minutes
WHERE workspace_id = sqlc.arg(workspace_id)
  AND meeting_date >= sqlc.arg(from_date)::date AND meeting_date < sqlc.arg(to_date)::date
  AND (sqlc.narg(project_id)::uuid IS NULL OR project_id = sqlc.narg(project_id)::uuid);

-- name: GetDashboardProject :one
-- The caller's standing in a project of the workspace.
SELECT p.name,
       EXISTS (SELECT 1 FROM project_users pu WHERE pu.project_id = p.id AND pu.user_id = sqlc.arg(user_id)) AS is_member
FROM projects p
WHERE p.id = sqlc.arg(project_id) AND p.workspace_id = sqlc.arg(workspace_id) AND p.deleted_at IS NULL;
