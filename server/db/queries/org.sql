-- ---- Custom roles ----

-- name: ListCustomRoles :many
SELECT * FROM custom_roles WHERE workspace_id = $1 ORDER BY position, created_at;

-- name: GetCustomRole :one
SELECT * FROM custom_roles WHERE id = $1 AND workspace_id = $2;

-- name: CountCustomRoles :one
SELECT count(*) FROM custom_roles WHERE workspace_id = $1;

-- name: CreateCustomRole :one
INSERT INTO custom_roles (workspace_id, name, description, color, permissions, position)
VALUES ($1, $2, $3, $4, $5,
    (SELECT COALESCE(max(position), -1) + 1 FROM custom_roles WHERE workspace_id = $1))
RETURNING *;

-- name: UpdateCustomRole :one
UPDATE custom_roles
SET name = $3, description = $4, color = $5, permissions = $6, position = $7
WHERE id = $1 AND workspace_id = $2
RETURNING *;

-- name: DeleteCustomRole :execrows
DELETE FROM custom_roles WHERE id = $1 AND workspace_id = $2;

-- name: ListCustomRoleAssignments :many
-- Who holds which custom role; only current members.
SELECT mr.role_id, mr.user_id
FROM workspace_member_roles mr
JOIN workspace_users wu ON wu.workspace_id = mr.workspace_id AND wu.user_id = mr.user_id
WHERE mr.workspace_id = $1
ORDER BY mr.created_at;

-- name: ListMemberRoleIDs :many
SELECT role_id FROM workspace_member_roles WHERE workspace_id = $1 AND user_id = $2;

-- name: AddMemberRole :exec
INSERT INTO workspace_member_roles (role_id, workspace_id, user_id) VALUES ($1, $2, $3)
ON CONFLICT DO NOTHING;

-- name: RemoveMemberRole :exec
DELETE FROM workspace_member_roles WHERE role_id = $1 AND workspace_id = $2 AND user_id = $3;

-- name: IsWorkspaceMember :one
SELECT EXISTS (SELECT 1 FROM workspace_users WHERE workspace_id = $1 AND user_id = $2);

-- ---- Org chart ----

-- name: ListOrgNodes :many
SELECT * FROM org_nodes WHERE workspace_id = $1 ORDER BY position, created_at;

-- name: GetOrgNode :one
SELECT * FROM org_nodes WHERE id = $1 AND workspace_id = $2;

-- name: CreateOrgNode :one
INSERT INTO org_nodes (workspace_id, parent_id, kind, name, title, user_id, color, position, kpi_controller_id, kpi_approver_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING *;

-- name: UpdateOrgNode :one
UPDATE org_nodes
SET parent_id = $3, name = $4, title = $5, color = $6, position = $7, kpi_controller_id = $8, kpi_approver_id = $9
WHERE id = $1 AND workspace_id = $2
RETURNING *;

-- name: ShiftOrgSiblings :exec
-- Makes room at a position among the children of parent_id (NULL = roots), except node id.
UPDATE org_nodes
SET position = position + 1
WHERE workspace_id = sqlc.arg(workspace_id) AND id <> sqlc.arg(id)
    AND parent_id IS NOT DISTINCT FROM sqlc.narg(parent_id)::uuid AND position >= sqlc.arg(position);

-- name: ReparentOrgChildren :exec
-- Moves the children of a node to that node's parent (used before deleting it).
UPDATE org_nodes SET parent_id = sqlc.narg(new_parent_id)::uuid
WHERE workspace_id = sqlc.arg(workspace_id) AND parent_id = sqlc.arg(parent_id);

-- name: DeleteOrgNode :execrows
DELETE FROM org_nodes WHERE id = $1 AND workspace_id = $2;

-- name: NextOrgPosition :one
SELECT (COALESCE(max(position), -1) + 1)::int FROM org_nodes
WHERE workspace_id = sqlc.arg(workspace_id) AND parent_id IS NOT DISTINCT FROM sqlc.narg(parent_id)::uuid;

-- ---- Office map ----

-- name: ListOfficeBuildings :many
SELECT * FROM office_buildings WHERE workspace_id = $1 ORDER BY position, created_at;

-- name: GetOfficeBuilding :one
SELECT * FROM office_buildings WHERE id = $1 AND workspace_id = $2;

-- name: CreateOfficeBuilding :one
INSERT INTO office_buildings (workspace_id, name, position)
VALUES ($1, $2, (SELECT COALESCE(max(position), -1) + 1 FROM office_buildings WHERE workspace_id = $1))
RETURNING *;

-- name: UpdateOfficeBuilding :one
UPDATE office_buildings SET name = $3, position = $4
WHERE id = $1 AND workspace_id = $2
RETURNING *;

-- name: DeleteOfficeBuilding :execrows
DELETE FROM office_buildings WHERE id = $1 AND workspace_id = $2;

-- name: ListOfficeFloors :many
-- Floors without their layout (the layout is loaded per floor).
SELECT id, workspace_id, building_id, name, position, width, height, created_at, updated_at
FROM office_floors WHERE workspace_id = $1 ORDER BY position, created_at;

-- name: GetOfficeFloor :one
SELECT * FROM office_floors WHERE id = $1 AND workspace_id = $2;

-- name: CreateOfficeFloor :one
INSERT INTO office_floors (workspace_id, building_id, name, width, height, layout, position)
VALUES ($1, $2, $3, $4, $5, $6, (SELECT COALESCE(max(position), -1) + 1 FROM office_floors WHERE building_id = $2))
RETURNING *;

-- name: UpdateOfficeFloor :one
UPDATE office_floors SET name = $3, position = $4, width = $5, height = $6, layout = $7
WHERE id = $1 AND workspace_id = $2
RETURNING *;

-- name: DeleteOfficeFloor :execrows
DELETE FROM office_floors WHERE id = $1 AND workspace_id = $2;

-- name: ListOfficeSeats :many
SELECT s.* FROM office_seats s
JOIN workspace_users wu ON wu.workspace_id = s.workspace_id AND wu.user_id = s.user_id
WHERE s.workspace_id = $1;

-- name: ListFloorSeats :many
SELECT s.* FROM office_seats s
JOIN workspace_users wu ON wu.workspace_id = s.workspace_id AND wu.user_id = s.user_id
WHERE s.floor_id = $1;

-- name: GetSeatOnItem :one
-- Who sits on chair item_id of a floor.
SELECT user_id FROM office_seats WHERE floor_id = $1 AND item_id = $2;

-- name: UpsertOfficeSeat :one
INSERT INTO office_seats (workspace_id, user_id, floor_id, x, y, item_id, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, now())
ON CONFLICT (workspace_id, user_id) DO UPDATE
SET floor_id = EXCLUDED.floor_id, x = EXCLUDED.x, y = EXCLUDED.y, item_id = EXCLUDED.item_id, updated_at = now()
RETURNING *;

-- name: DeleteOfficeSeat :execrows
DELETE FROM office_seats WHERE workspace_id = $1 AND user_id = $2;

-- name: DetachOfficeSeatsFromItems :exec
-- Seats pointing at chairs that no longer exist in the floor's layout lose the link.
UPDATE office_seats SET item_id = NULL
WHERE floor_id = sqlc.arg(floor_id) AND item_id IS NOT NULL AND NOT (item_id = ANY(sqlc.arg(item_ids)::text[]));

-- name: MoveOfficeSeatsToItem :exec
-- The person on chair item_id follows it when the layout moves the chair.
UPDATE office_seats SET x = sqlc.arg(x), y = sqlc.arg(y)
WHERE floor_id = sqlc.arg(floor_id) AND item_id = sqlc.arg(item_id) AND (x <> sqlc.arg(x) OR y <> sqlc.arg(y));
