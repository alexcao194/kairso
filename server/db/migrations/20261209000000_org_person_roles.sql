-- +goose Up
-- A person's role on the org chart is a custom role they hold, no longer free text on the card.
-- Each distinct job title typed on a person card becomes a custom role of the workspace (or
-- reuses the role of that name, case ignored), held by that person; then the titles go.
-- A title is never turned into permissions: if the role of that name grants any, the person is
-- not given it and their title stays in the table (hidden) for an admin to assign by hand.
WITH titles AS (
    SELECT DISTINCT ON (workspace_id, lower(left(btrim(title), 64))) workspace_id, left(btrim(title), 64) AS name
    FROM org_nodes
    WHERE kind = 'person' AND btrim(title) <> ''
    ORDER BY workspace_id, lower(left(btrim(title), 64)), left(btrim(title), 64)
), fresh AS (
    SELECT t.workspace_id, t.name
    FROM titles t
    WHERE NOT EXISTS (SELECT 1 FROM custom_roles c WHERE c.workspace_id = t.workspace_id AND lower(c.name) = lower(t.name))
)
INSERT INTO custom_roles (workspace_id, name, position)
SELECT f.workspace_id, f.name,
       COALESCE((SELECT max(c.position) + 1 FROM custom_roles c WHERE c.workspace_id = f.workspace_id), 0)
         + (row_number() OVER (PARTITION BY f.workspace_id ORDER BY f.name))::int - 1
FROM fresh f;

INSERT INTO workspace_member_roles (role_id, workspace_id, user_id)
SELECT c.id, n.workspace_id, n.user_id
FROM org_nodes n
JOIN custom_roles c ON c.workspace_id = n.workspace_id AND lower(c.name) = lower(left(btrim(n.title), 64))
WHERE n.kind = 'person' AND btrim(n.title) <> '' AND cardinality(c.permissions) = 0
ON CONFLICT DO NOTHING;

UPDATE org_nodes n SET title = ''
WHERE n.kind = 'person' AND n.title <> ''
  AND (btrim(n.title) = '' OR EXISTS (
    SELECT 1 FROM workspace_member_roles m JOIN custom_roles c ON c.id = m.role_id
    WHERE m.workspace_id = n.workspace_id AND m.user_id = n.user_id AND lower(c.name) = lower(left(btrim(n.title), 64))
  ));

-- +goose Down
-- Nothing to undo: the roles and their holders stay; person cards simply have no title.
SELECT 1;
