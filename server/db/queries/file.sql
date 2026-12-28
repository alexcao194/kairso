
-- name: GetWorkspaceFileSettings :one
SELECT * FROM workspace_file_settings WHERE workspace_id = $1 LIMIT 1;

-- name: UpsertWorkspaceFileSettings :one
INSERT INTO workspace_file_settings (workspace_id, max_file_size_mb, allowed_types)
VALUES ($1, $2, $3)
ON CONFLICT (workspace_id) DO UPDATE
    SET max_file_size_mb = EXCLUDED.max_file_size_mb,
        allowed_types = EXCLUDED.allowed_types,
        updated_at = NOW()
RETURNING *;

-- name: ListFileFoldersByWorkspace :many
SELECT * FROM file_folders
WHERE workspace_id = $1 AND deleted_at IS NULL
ORDER BY name;

-- name: GetFileFolderByID :one
SELECT * FROM file_folders WHERE id = $1 AND deleted_at IS NULL LIMIT 1;

-- name: CreateFileFolder :one
INSERT INTO file_folders (workspace_id, parent_id, name, kind, project_id, module_id, is_public, created_by)
VALUES (
    sqlc.arg(workspace_id),
    sqlc.narg(parent_id),
    sqlc.arg(name),
    sqlc.arg(kind),
    sqlc.narg(project_id),
    sqlc.narg(module_id),
    sqlc.arg(is_public),
    sqlc.narg(created_by)
)
RETURNING *;

-- name: UpdateFileFolderName :one
UPDATE file_folders SET name = $2 WHERE id = $1 AND deleted_at IS NULL RETURNING *;

-- name: UpdateFileFolderParent :one
UPDATE file_folders SET parent_id = sqlc.narg(parent_id)
WHERE id = sqlc.arg(id) AND deleted_at IS NULL RETURNING *;

-- name: UpdateFileFolderPublic :one
UPDATE file_folders SET is_public = $2 WHERE id = $1 AND deleted_at IS NULL RETURNING *;

-- name: SoftDeleteFileFolder :exec
UPDATE file_folders SET deleted_at = NOW() WHERE id = $1 AND deleted_at IS NULL;

-- name: ListFilesByWorkspace :many
SELECT * FROM files WHERE workspace_id = $1 AND deleted_at IS NULL ORDER BY name;

-- name: GetFileByID :one
SELECT * FROM files WHERE id = $1 AND deleted_at IS NULL LIMIT 1;

-- name: CreateFile :one
INSERT INTO files (workspace_id, folder_id, name, object_name, content_type, size_bytes, is_public, created_by)
VALUES (
    sqlc.arg(workspace_id),
    sqlc.narg(folder_id),
    sqlc.arg(name),
    sqlc.arg(object_name),
    sqlc.arg(content_type),
    sqlc.arg(size_bytes),
    sqlc.arg(is_public),
    sqlc.narg(created_by)
)
RETURNING *;

-- name: UpdateFileName :one
UPDATE files SET name = $2 WHERE id = $1 AND deleted_at IS NULL RETURNING *;

-- name: UpdateFileFolder :one
UPDATE files SET folder_id = sqlc.narg(folder_id)
WHERE id = sqlc.arg(id) AND deleted_at IS NULL RETURNING *;

-- name: UpdateFilePublic :one
UPDATE files SET is_public = $2 WHERE id = $1 AND deleted_at IS NULL RETURNING *;

-- name: UpdateFileObject :one
UPDATE files SET object_name = $2, content_type = $3, size_bytes = $4
WHERE id = $1 AND deleted_at IS NULL RETURNING *;

-- name: SoftDeleteFile :exec
UPDATE files SET deleted_at = NOW(), deleted_by = sqlc.narg(deleted_by), deleted_with = NULL
WHERE id = sqlc.arg(id) AND deleted_at IS NULL;

-- name: SoftDeleteFileFolderTree :exec
-- Deletes a folder with everything in it, as one entry of the trash.
WITH RECURSIVE tree AS (
    SELECT f.id FROM file_folders f WHERE f.id = sqlc.arg(id)::uuid AND f.deleted_at IS NULL
    UNION
    SELECT c.id FROM file_folders c JOIN tree t ON c.parent_id = t.id WHERE c.deleted_at IS NULL
), gone AS (
    UPDATE files SET deleted_at = NOW(), deleted_by = sqlc.narg(deleted_by), deleted_with = sqlc.arg(id)::uuid
    WHERE folder_id IN (SELECT tree.id FROM tree) AND deleted_at IS NULL
)
UPDATE file_folders SET deleted_at = NOW(), deleted_by = sqlc.narg(deleted_by),
    deleted_with = NULLIF(sqlc.arg(id)::uuid, file_folders.id)
WHERE file_folders.id IN (SELECT tree.id FROM tree);

-- name: ListFileTrash :many
SELECT f.id, 'file'::text AS kind, f.name, f.content_type, f.size_bytes, f.object_name, 0::bigint AS file_count,
    f.deleted_at, COALESCE(p.name, '')::text AS location, COALESCE(u.name, '')::text AS deleted_by_name
FROM files f
LEFT JOIN file_folders p ON p.id = f.folder_id
LEFT JOIN users u ON u.id = f.deleted_by
WHERE f.workspace_id = $1 AND f.deleted_at IS NOT NULL AND f.deleted_with IS NULL
UNION ALL
SELECT d.id, 'folder'::text, d.name, ''::varchar, COALESCE(s.size_bytes, 0)::bigint, ''::varchar, COALESCE(s.file_count, 0)::bigint,
    d.deleted_at, COALESCE(p.name, '')::text, COALESCE(u.name, '')::text
FROM file_folders d
LEFT JOIN file_folders p ON p.id = d.parent_id
LEFT JOIN users u ON u.id = d.deleted_by
LEFT JOIN LATERAL (
    SELECT SUM(x.size_bytes) AS size_bytes, COUNT(*) AS file_count FROM files x WHERE x.deleted_with = d.id
) s ON true
WHERE d.workspace_id = $1 AND d.deleted_at IS NOT NULL AND d.deleted_with IS NULL AND d.kind = 'custom'
ORDER BY deleted_at DESC;

-- name: RestoreFiles :execrows
-- A file whose folder is gone comes back at the top level.
UPDATE files f SET deleted_at = NULL, deleted_by = NULL,
    folder_id = (SELECT p.id FROM file_folders p WHERE p.id = f.folder_id AND p.deleted_at IS NULL)
WHERE f.workspace_id = sqlc.arg(workspace_id) AND f.id = ANY(sqlc.arg(ids)::uuid[])
    AND f.deleted_at IS NOT NULL AND f.deleted_with IS NULL;

-- name: RestoreFileFolders :execrows
-- Restores folders with what was deleted along with them.
WITH root AS (
    SELECT r.id FROM file_folders r
    WHERE r.workspace_id = sqlc.arg(workspace_id) AND r.id = ANY(sqlc.arg(ids)::uuid[])
        AND r.deleted_at IS NOT NULL AND r.deleted_with IS NULL AND r.kind = 'custom'
), back AS (
    UPDATE files SET deleted_at = NULL, deleted_by = NULL, deleted_with = NULL
    WHERE deleted_with IN (SELECT root.id FROM root)
)
UPDATE file_folders f SET deleted_at = NULL, deleted_by = NULL, deleted_with = NULL,
    parent_id = CASE WHEN f.deleted_with IS NOT NULL THEN f.parent_id
        ELSE (SELECT p.id FROM file_folders p WHERE p.id = f.parent_id AND p.deleted_at IS NULL) END
WHERE f.id IN (SELECT root.id FROM root) OR f.deleted_with IN (SELECT root.id FROM root);

-- name: ListTrashedFolderIDs :many
SELECT id FROM file_folders
WHERE workspace_id = sqlc.arg(workspace_id) AND id = ANY(sqlc.arg(ids)::uuid[])
    AND deleted_at IS NOT NULL AND deleted_with IS NULL AND kind = 'custom';

-- name: DetachOtherTrashedFiles :exec
-- What was deleted from these folders before they were stays in the trash when they are purged.
UPDATE files SET folder_id = NULL
WHERE folder_id IN (SELECT d.id FROM file_folders d WHERE d.id = ANY(sqlc.arg(roots)::uuid[]) OR d.deleted_with = ANY(sqlc.arg(roots)::uuid[]))
    AND (deleted_with IS NULL OR NOT deleted_with = ANY(sqlc.arg(roots)::uuid[]));

-- name: DetachOtherTrashedFolders :exec
UPDATE file_folders c SET parent_id = NULL
WHERE c.parent_id IN (SELECT d.id FROM file_folders d WHERE d.id = ANY(sqlc.arg(roots)::uuid[]) OR d.deleted_with = ANY(sqlc.arg(roots)::uuid[]))
    AND NOT c.id = ANY(sqlc.arg(roots)::uuid[])
    AND (c.deleted_with IS NULL OR NOT c.deleted_with = ANY(sqlc.arg(roots)::uuid[]));

-- name: ListTrashedObjects :many
-- Stored objects, current and older versions, of the trashed files to purge.
SELECT f.object_name FROM files f
WHERE f.workspace_id = sqlc.arg(workspace_id) AND f.deleted_at IS NOT NULL
    AND ((f.id = ANY(sqlc.arg(ids)::uuid[]) AND f.deleted_with IS NULL) OR f.deleted_with = ANY(sqlc.arg(roots)::uuid[]))
UNION
SELECT v.object_name FROM file_versions v JOIN files f ON f.id = v.file_id
WHERE f.workspace_id = sqlc.arg(workspace_id) AND f.deleted_at IS NOT NULL
    AND ((f.id = ANY(sqlc.arg(ids)::uuid[]) AND f.deleted_with IS NULL) OR f.deleted_with = ANY(sqlc.arg(roots)::uuid[]));

-- name: PurgeFiles :exec
DELETE FROM files f
WHERE f.workspace_id = sqlc.arg(workspace_id) AND f.deleted_at IS NOT NULL
    AND ((f.id = ANY(sqlc.arg(ids)::uuid[]) AND f.deleted_with IS NULL) OR f.deleted_with = ANY(sqlc.arg(roots)::uuid[]));

-- name: PurgeFileFolders :exec
DELETE FROM file_folders
WHERE workspace_id = sqlc.arg(workspace_id) AND deleted_at IS NOT NULL
    AND (id = ANY(sqlc.arg(roots)::uuid[]) OR deleted_with = ANY(sqlc.arg(roots)::uuid[]));

-- name: ListObjectsInUse :many
-- Copies of a file share its stored object.
SELECT object_name FROM files WHERE object_name = ANY(sqlc.arg(names)::text[])
UNION
SELECT object_name FROM file_versions WHERE object_name = ANY(sqlc.arg(names)::text[]);

-- name: ListFileUploaders :many
SELECT u.id, u.name FROM users u
WHERE u.id IN (
    SELECT f.created_by FROM files f WHERE f.workspace_id = $1
    UNION
    SELECT v.created_by FROM file_versions v JOIN files f ON f.id = v.file_id WHERE f.workspace_id = $1
);

-- name: CreateFileVersion :one
INSERT INTO file_versions (file_id, object_name, content_type, size_bytes, created_by)
VALUES ($1, $2, $3, $4, sqlc.narg(created_by))
RETURNING *;

-- name: ListFileVersionsByFile :many
SELECT * FROM file_versions WHERE file_id = $1 ORDER BY created_at DESC;

-- name: GetFileVersionByID :one
SELECT * FROM file_versions WHERE id = $1 LIMIT 1;

-- name: ListProjectsForFileSync :many
SELECT id, name FROM projects
WHERE workspace_id = $1 AND deleted_at IS NULL ORDER BY created_at;

-- name: ListModulesForFileSync :many
SELECT m.id, m.name, m.project_id
FROM modules m
JOIN projects p ON p.id = m.project_id
WHERE p.workspace_id = $1 AND m.deleted_at IS NULL AND p.deleted_at IS NULL
ORDER BY m.created_at;

-- name: GetProjectByFeedbackToken :one
SELECT p.id AS project_id, p.workspace_id, p.name AS project_name, s.enabled
FROM project_feedback_settings s
JOIN projects p ON p.id = s.project_id
WHERE s.token = $1 AND p.deleted_at IS NULL
LIMIT 1;
