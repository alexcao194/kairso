package files

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"

	"github.com/alexcao194/kairso/internal/database"
	"github.com/alexcao194/kairso/pkg/pgutil"
	"github.com/jackc/pgx/v5/pgtype"
)

// CopyFile makes a copy next to the file. Both share the stored object until one gets a new version.
func (s *Service) CopyFile(ctx context.Context, workspaceID, callerID, fileID string) (*FileResponse, error) {
	if err := s.requireManager(ctx, workspaceID, callerID); err != nil {
		return nil, err
	}
	file, err := s.repo.GetFile(ctx, fileID)
	if err != nil {
		return nil, ErrNotFound
	}
	if pgutil.UUIDToString(file.WorkspaceID) != workspaceID {
		return nil, ErrForbidden
	}
	rows, err := s.repo.ListFiles(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	taken := map[string]bool{}
	for _, f := range rows {
		if f.FolderID == file.FolderID {
			taken[strings.ToLower(f.Name)] = true
		}
	}
	row, err := s.repo.CreateFile(ctx, CreateFileParams{
		WorkspaceID: workspaceID, FolderID: uuidPtr(file.FolderID), Name: freeName(file.Name, taken),
		ObjectName: file.ObjectName, ContentType: file.ContentType, SizeBytes: file.SizeBytes, CreatedBy: &callerID,
	})
	if err != nil {
		return nil, err
	}
	if _, err := s.repo.CreateVersion(ctx, CreateVersionParams{
		FileID: pgutil.UUIDToString(row.ID), ObjectName: file.ObjectName,
		ContentType: file.ContentType, SizeBytes: file.SizeBytes, CreatedBy: &callerID,
	}); err != nil {
		return nil, err
	}
	resp := fileResponse(row, s.url(row.ObjectName))
	return &resp, nil
}

// maxNameLength is the length of files.name, in characters.
const maxNameLength = 255

// freeName numbers a name until it is not taken (lowercase names): "a.pdf" gives "a (2).pdf".
func freeName(name string, taken map[string]bool) string {
	ext := filepath.Ext(name)
	if ext == name {
		ext = "" // a dot file has no extension
	}
	base := []rune(strings.TrimSuffix(name, ext))
	for n := 2; ; n++ {
		tail := fmt.Sprintf(" (%d)%s", n, ext)
		b := base
		if room := max(0, maxNameLength-len([]rune(tail))); len(b) > room {
			b = b[:room]
		}
		if c := string(b) + tail; !taken[strings.ToLower(c)] {
			return c
		}
	}
}

func (s *Service) ListTrash(ctx context.Context, workspaceID, callerID string) ([]TrashItemResponse, error) {
	if err := s.requireManager(ctx, workspaceID, callerID); err != nil {
		return nil, err
	}
	rows, err := s.repo.ListTrash(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	out := make([]TrashItemResponse, 0, len(rows))
	for _, r := range rows {
		out = append(out, TrashItemResponse{
			ID: pgutil.UUIDToString(r.ID), Kind: r.Kind, Name: r.Name, ContentType: r.ContentType,
			SizeBytes: r.SizeBytes, FileCount: r.FileCount, Location: r.Location,
			DeletedByName: r.DeletedByName, DeletedAt: r.DeletedAt.Time,
		})
	}
	return out, nil
}

func (s *Service) RestoreTrash(ctx context.Context, workspaceID, callerID string, req TrashRequest) error {
	if err := s.requireManager(ctx, workspaceID, callerID); err != nil {
		return err
	}
	n, err := s.repo.Restore(ctx, workspaceID, req.FileIDs, req.FolderIDs)
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Service) PurgeTrash(ctx context.Context, workspaceID, callerID string, req TrashRequest) error {
	if err := s.requireManager(ctx, workspaceID, callerID); err != nil {
		return err
	}
	objects, err := s.repo.Purge(ctx, workspaceID, req.FileIDs, req.FolderIDs)
	if err != nil {
		return err
	}
	if s.storage == nil {
		return nil
	}
	// Object names come from clients: only this workspace's own uploads are removed.
	own := "files/workspace/" + workspaceID + "/"
	for _, name := range objects {
		if !strings.HasPrefix(name, own) || strings.Contains(name, "..") {
			continue
		}
		if err := s.storage.RemoveObject(ctx, name); err != nil {
			slog.WarnContext(ctx, "purged file left in storage", "object", name, "error", err)
		}
	}
	return nil
}

func (r *repository) DeleteFolderTree(ctx context.Context, folderID, callerID string) error {
	id, err := pgutil.ParseUUID(folderID)
	if err != nil {
		return err
	}
	by, err := pgutil.ParseUUID(callerID)
	if err != nil {
		return err
	}
	return r.queries.SoftDeleteFileFolderTree(ctx, database.SoftDeleteFileFolderTreeParams{ID: id, DeletedBy: by})
}

func (r *repository) ListTrash(ctx context.Context, workspaceID string) ([]database.ListFileTrashRow, error) {
	wid, err := pgutil.ParseUUID(workspaceID)
	if err != nil {
		return nil, err
	}
	return r.queries.ListFileTrash(ctx, wid)
}

// parseIDs reads the IDs of a request; a malformed one is the caller's mistake.
func parseIDs(ids []string) ([]pgtype.UUID, error) {
	out := make([]pgtype.UUID, 0, len(ids))
	for _, s := range ids {
		id, err := pgutil.ParseUUID(s)
		if err != nil {
			return nil, ErrNotFound
		}
		out = append(out, id)
	}
	return out, nil
}

func (r *repository) Restore(ctx context.Context, workspaceID string, fileIDs, folderIDs []string) (int64, error) {
	wid, files, folders, err := trashIDs(workspaceID, fileIDs, folderIDs)
	if err != nil {
		return 0, err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	q := database.New(tx)
	// Folders first, so a file restored with its folder goes back into it.
	nd, err := q.RestoreFileFolders(ctx, database.RestoreFileFoldersParams{WorkspaceID: wid, Ids: folders})
	if err != nil {
		return 0, err
	}
	nf, err := q.RestoreFiles(ctx, database.RestoreFilesParams{WorkspaceID: wid, Ids: files})
	if err != nil {
		return 0, err
	}
	return nd + nf, tx.Commit(ctx)
}

func (r *repository) Purge(ctx context.Context, workspaceID string, fileIDs, folderIDs []string) ([]string, error) {
	wid, files, folders, err := trashIDs(workspaceID, fileIDs, folderIDs)
	if err != nil {
		return nil, err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	q := database.New(tx)
	roots, err := q.ListTrashedFolderIDs(ctx, database.ListTrashedFolderIDsParams{WorkspaceID: wid, Ids: folders})
	if err != nil {
		return nil, err
	}
	if err := q.DetachOtherTrashedFiles(ctx, roots); err != nil {
		return nil, err
	}
	if err := q.DetachOtherTrashedFolders(ctx, roots); err != nil {
		return nil, err
	}
	names, err := q.ListTrashedObjects(ctx, database.ListTrashedObjectsParams{WorkspaceID: wid, Ids: files, Roots: roots})
	if err != nil {
		return nil, err
	}
	if err := q.PurgeFiles(ctx, database.PurgeFilesParams{WorkspaceID: wid, Ids: files, Roots: roots}); err != nil {
		return nil, err
	}
	if err := q.PurgeFileFolders(ctx, database.PurgeFileFoldersParams{WorkspaceID: wid, Roots: roots}); err != nil {
		return nil, err
	}
	used, err := q.ListObjectsInUse(ctx, names)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	inUse := map[string]bool{}
	for _, n := range used {
		inUse[n] = true
	}
	free := make([]string, 0, len(names))
	for _, n := range names {
		if !inUse[n] {
			free = append(free, n)
		}
	}
	return free, nil
}

func trashIDs(workspaceID string, fileIDs, folderIDs []string) (wid pgtype.UUID, files, folders []pgtype.UUID, err error) {
	if wid, err = pgutil.ParseUUID(workspaceID); err != nil {
		return
	}
	if files, err = parseIDs(fileIDs); err != nil {
		return
	}
	folders, err = parseIDs(folderIDs)
	return
}

func (r *repository) ListUploaders(ctx context.Context, workspaceID string) (map[string]string, error) {
	wid, err := pgutil.ParseUUID(workspaceID)
	if err != nil {
		return nil, err
	}
	rows, err := r.queries.ListFileUploaders(ctx, wid)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(rows))
	for _, u := range rows {
		out[pgutil.UUIDToString(u.ID)] = u.Name
	}
	return out, nil
}
