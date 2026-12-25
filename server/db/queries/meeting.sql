-- name: CreateMeetingMinutes :one
WITH inserted AS (
    INSERT INTO meeting_minutes (
        workspace_id, project_id, title, meeting_date, location, attendees,
        recorders, summary, items, section_notes, created_by_id
    )
    VALUES (
        sqlc.arg(workspace_id), sqlc.narg(project_id), sqlc.arg(title), sqlc.arg(meeting_date),
        sqlc.arg(location), sqlc.arg(attendees), sqlc.arg(recorders), sqlc.arg(summary),
        sqlc.arg(items), sqlc.arg(section_notes), sqlc.arg(created_by_id)
    )
    RETURNING *
)
SELECT i.id, i.created_at, i.updated_at, i.workspace_id, i.project_id, i.title, i.meeting_date,
       i.location, i.attendees, i.recorders, i.summary, i.items, i.section_notes, i.created_by_id,
       COALESCE(u.name, '') AS creator_name, COALESCE(u.alias, '') AS creator_alias, COALESCE(u.avatar, '') AS creator_avatar
FROM inserted i
LEFT JOIN users u ON u.id = i.created_by_id;

-- name: GetMeetingMinutes :one
SELECT m.id, m.created_at, m.updated_at, m.workspace_id, m.project_id, m.title, m.meeting_date,
       m.location, m.attendees, m.recorders, m.summary, m.items, m.section_notes, m.created_by_id,
       COALESCE(u.name, '') AS creator_name, COALESCE(u.alias, '') AS creator_alias, COALESCE(u.avatar, '') AS creator_avatar
FROM meeting_minutes m
LEFT JOIN users u ON u.id = m.created_by_id
WHERE m.id = $1;

-- name: ListMeetingMinutes :many
SELECT m.id, m.created_at, m.updated_at, m.workspace_id, m.project_id, m.title, m.meeting_date,
       m.location, m.attendees, m.recorders, m.summary, m.items, m.section_notes, m.created_by_id,
       COALESCE(u.name, '') AS creator_name, COALESCE(u.alias, '') AS creator_alias, COALESCE(u.avatar, '') AS creator_avatar
FROM meeting_minutes m
LEFT JOIN users u ON u.id = m.created_by_id
WHERE m.workspace_id = sqlc.arg(workspace_id)
  AND (sqlc.arg(any_project)::boolean OR m.project_id IS NOT DISTINCT FROM sqlc.narg(project_id)::uuid)
  AND (sqlc.narg(q)::text IS NULL
       OR unaccent(lower(m.title)) LIKE '%' || unaccent(lower(sqlc.narg(q)::text)) || '%'
       OR unaccent(lower(m.items::text)) LIKE '%' || unaccent(lower(sqlc.narg(q)::text)) || '%')
  AND (sqlc.narg(date_from)::date IS NULL OR m.meeting_date >= sqlc.narg(date_from)::date)
  AND (sqlc.narg(date_to)::date IS NULL OR m.meeting_date <= sqlc.narg(date_to)::date)
  AND (sqlc.narg(module)::text IS NULL OR EXISTS (
      SELECT 1 FROM jsonb_array_elements(m.items) it
      WHERE unaccent(lower(it->>'module')) LIKE '%' || unaccent(lower(sqlc.narg(module)::text)) || '%'))
  AND (NOT sqlc.arg(unlinked_only)::boolean OR EXISTS (
      SELECT 1 FROM jsonb_array_elements(m.items) it
      WHERE it->>'section' = 'planned' AND COALESCE(it->'tasks', 'null') IN ('null', '[]')))
ORDER BY m.meeting_date DESC, m.created_at DESC
LIMIT sqlc.arg(row_limit) OFFSET sqlc.arg(row_offset);

-- name: UpdateMeetingMinutes :one
WITH updated AS (
    UPDATE meeting_minutes
    SET
        project_id = CASE WHEN sqlc.arg(set_project)::boolean THEN sqlc.narg(project_id)::uuid ELSE meeting_minutes.project_id END,
        title = COALESCE(sqlc.narg(title)::text, meeting_minutes.title),
        meeting_date = COALESCE(sqlc.narg(meeting_date)::date, meeting_minutes.meeting_date),
        location = COALESCE(sqlc.narg(location)::text, meeting_minutes.location),
        attendees = COALESCE(sqlc.narg(attendees)::jsonb, meeting_minutes.attendees),
        recorders = COALESCE(sqlc.narg(recorders)::jsonb, meeting_minutes.recorders),
        summary = COALESCE(sqlc.narg(summary)::text, meeting_minutes.summary),
        items = COALESCE(sqlc.narg(items)::jsonb, meeting_minutes.items),
        section_notes = COALESCE(sqlc.narg(section_notes)::jsonb, meeting_minutes.section_notes)
    WHERE meeting_minutes.id = sqlc.arg(id)
    RETURNING *
)
SELECT m.id, m.created_at, m.updated_at, m.workspace_id, m.project_id, m.title, m.meeting_date,
       m.location, m.attendees, m.recorders, m.summary, m.items, m.section_notes, m.created_by_id,
       COALESCE(u.name, '') AS creator_name, COALESCE(u.alias, '') AS creator_alias, COALESCE(u.avatar, '') AS creator_avatar
FROM updated m
LEFT JOIN users u ON u.id = m.created_by_id;

-- name: DeleteMeetingMinutes :exec
DELETE FROM meeting_minutes WHERE id = $1;

-- name: ProjectBelongsToWorkspace :one
SELECT EXISTS (SELECT 1 FROM projects WHERE id = sqlc.arg(project_id) AND workspace_id = sqlc.arg(workspace_id));

-- name: ListTaskEndDates :many
-- Due dates of the tasks linked to meeting items (printed in the minutes).
SELECT id, end_date FROM tasks WHERE id = ANY(sqlc.arg(ids)::uuid[]) AND deleted_at IS NULL;

-- name: FindMeetingByItem :one
-- The minutes holding an item, among the workspaces the caller belongs to.
SELECT m.id FROM meeting_minutes m
JOIN workspace_users wu ON wu.workspace_id = m.workspace_id AND wu.user_id = sqlc.arg(user_id)
WHERE m.items @> jsonb_build_array(jsonb_build_object('id', sqlc.arg(item_id)::text))
ORDER BY m.created_at DESC
LIMIT 1;

-- name: LockMeetingItems :one
SELECT items FROM meeting_minutes WHERE id = $1 FOR UPDATE;

-- name: ListTaskRefs :many
-- Tasks of one workspace, for linking them to meeting items.
SELECT t.id, t.sequence_no, p.name AS project_name
FROM tasks t
JOIN projects p ON p.id = t.project_id AND p.deleted_at IS NULL
WHERE t.id = ANY(sqlc.arg(ids)::uuid[]) AND t.deleted_at IS NULL AND p.workspace_id = sqlc.arg(workspace_id);
