-- name: ListKPIClosings :many
SELECT c.*, COALESCE(cb.name, '') AS closed_by_name, COALESCE(ab.name, '') AS adjusted_by_name
FROM kpi_closings c
LEFT JOIN users cb ON cb.id = c.closed_by
LEFT JOIN users ab ON ab.id = c.adjusted_by
WHERE c.workspace_id = sqlc.arg(workspace_id) AND c.month = sqlc.arg(month)::date
  AND (sqlc.narg(member_id)::uuid IS NULL OR c.member_id = sqlc.narg(member_id)::uuid);

-- name: CloseKPI :exec
-- Stores the real figures of a month; an adjustment already made is kept.
INSERT INTO kpi_closings (workspace_id, member_id, month, snapshot, closed_by)
VALUES (sqlc.arg(workspace_id), sqlc.arg(member_id), sqlc.arg(month), sqlc.arg(snapshot), sqlc.narg(closed_by))
ON CONFLICT (workspace_id, member_id, month) DO UPDATE
SET snapshot = EXCLUDED.snapshot, closed_by = EXCLUDED.closed_by, closed_at = now();

-- name: AdjustKPI :exec
UPDATE kpi_closings SET
    adjusted = sqlc.narg(adjusted)::jsonb,
    adjusted_at = CASE WHEN sqlc.narg(adjusted)::jsonb IS NULL THEN NULL ELSE now() END,
    adjusted_by = CASE WHEN sqlc.narg(adjusted)::jsonb IS NULL THEN NULL ELSE sqlc.arg(user_id)::uuid END
WHERE workspace_id = sqlc.arg(workspace_id) AND member_id = sqlc.arg(member_id) AND month = sqlc.arg(month);

-- name: ListWorkspacesToCloseKPI :many
-- Workspaces using KPI with a member whose KPI of the month is not closed since the month ended.
SELECT DISTINCT wu.workspace_id
FROM workspace_users wu
JOIN workspaces w ON w.id = wu.workspace_id AND w.deleted_at IS NULL AND w.kpi_enabled AND w.created_at < sqlc.arg(month_end)::timestamptz
JOIN users u ON u.id = wu.user_id AND u.deleted_at IS NULL AND u.created_at < sqlc.arg(month_end)::timestamptz
WHERE NOT EXISTS (
    SELECT 1 FROM kpi_closings c
    WHERE c.workspace_id = wu.workspace_id AND c.member_id = wu.user_id AND c.month = sqlc.arg(month)::date
      AND c.closed_at >= sqlc.arg(month_end)::timestamptz
);

-- name: AverageClosedKPI :many
-- Mean closed KPI per month (real figures), for trends.
SELECT month, AVG((snapshot->>'totalKpi')::float8)::float8 AS average, COUNT(*) AS members
FROM kpi_closings
WHERE workspace_id = sqlc.arg(workspace_id) AND month >= sqlc.arg(from_month)::date AND month < sqlc.arg(to_month)::date
  AND (sqlc.narg(member_id)::uuid IS NULL OR member_id = sqlc.narg(member_id)::uuid)
GROUP BY month
ORDER BY month;
