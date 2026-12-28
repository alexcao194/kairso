-- +goose Up
-- Deleted files and folders go to a trash they can be restored from. Deleting a folder deletes
-- everything in it: deleted_with is that folder, NULL for what was deleted by itself.
ALTER TABLE files ADD COLUMN deleted_with uuid;
ALTER TABLE files ADD COLUMN deleted_by uuid REFERENCES users(id);
ALTER TABLE file_folders ADD COLUMN deleted_with uuid;
ALTER TABLE file_folders ADD COLUMN deleted_by uuid REFERENCES users(id);
CREATE INDEX idx_files_trash ON files (workspace_id) WHERE deleted_at IS NOT NULL;
CREATE INDEX idx_file_folders_trash ON file_folders (workspace_id) WHERE deleted_at IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS idx_file_folders_trash;
DROP INDEX IF EXISTS idx_files_trash;
ALTER TABLE file_folders DROP COLUMN IF EXISTS deleted_by;
ALTER TABLE file_folders DROP COLUMN IF EXISTS deleted_with;
ALTER TABLE files DROP COLUMN IF EXISTS deleted_by;
ALTER TABLE files DROP COLUMN IF EXISTS deleted_with;
