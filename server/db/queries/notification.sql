-- name: ListNotifications :many
SELECT id, created_at, updated_at, workspace_id, user_id, title, body, data, read_at
FROM notifications
WHERE (notifications.workspace_id = $1 OR (
    -- An invitation is stored under the inviting workspace, which the invitee cannot open yet:
    -- show it in whatever workspace they are in until they join.
    data->>'type' = 'workspace_invitation'
    AND NOT EXISTS (SELECT 1 FROM workspace_users wu WHERE wu.workspace_id = notifications.workspace_id AND wu.user_id = notifications.user_id)
  )) AND notifications.user_id = $2
ORDER BY created_at DESC
LIMIT $3 OFFSET $4;

-- name: ReadAllNotifications :exec
UPDATE notifications
SET read_at = COALESCE(read_at, NOW())
WHERE (notifications.workspace_id = $1 OR (
    -- An invitation is stored under the inviting workspace, which the invitee cannot open yet:
    -- show it in whatever workspace they are in until they join.
    data->>'type' = 'workspace_invitation'
    AND NOT EXISTS (SELECT 1 FROM workspace_users wu WHERE wu.workspace_id = notifications.workspace_id AND wu.user_id = notifications.user_id)
  )) AND notifications.user_id = $2;

-- name: ReadNotificationsByIDs :exec
UPDATE notifications
SET read_at = COALESCE(read_at, NOW())
WHERE (notifications.workspace_id = $1 OR (
    -- An invitation is stored under the inviting workspace, which the invitee cannot open yet:
    -- show it in whatever workspace they are in until they join.
    data->>'type' = 'workspace_invitation'
    AND NOT EXISTS (SELECT 1 FROM workspace_users wu WHERE wu.workspace_id = notifications.workspace_id AND wu.user_id = notifications.user_id)
  )) AND notifications.user_id = $2 AND id = ANY($3::uuid[]);

-- name: CreateNotification :one
INSERT INTO notifications (workspace_id, user_id, title, body, data)
VALUES ($1, $2, $3, $4, $5::jsonb)
RETURNING id, created_at, updated_at, workspace_id, user_id, title, body, data, read_at;

-- name: CountUnreadNotifications :one
SELECT COUNT(*) FROM notifications
WHERE (notifications.workspace_id = $1 OR (
    -- An invitation is stored under the inviting workspace, which the invitee cannot open yet:
    -- show it in whatever workspace they are in until they join.
    data->>'type' = 'workspace_invitation'
    AND NOT EXISTS (SELECT 1 FROM workspace_users wu WHERE wu.workspace_id = notifications.workspace_id AND wu.user_id = notifications.user_id)
  )) AND notifications.user_id = $2 AND read_at IS NULL;
