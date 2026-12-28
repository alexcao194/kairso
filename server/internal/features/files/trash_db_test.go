package files

import (
	"context"
	"os"
	"slices"
	"testing"
	"time"

	storage "github.com/alexcao194/kairso/pkg/minio"
	"github.com/jackc/pgx/v5/pgxpool"
)

type fakeStorage struct{ removed []string }

func (f *fakeStorage) PresignPutObject(context.Context, storage.PresignPutInput) (storage.PresignPutOutput, error) {
	return storage.PresignPutOutput{}, nil
}
func (f *fakeStorage) ObjectURL(n string) string { return "http://cdn/" + n }
func (f *fakeStorage) RemoveObject(_ context.Context, n string) error {
	f.removed = append(f.removed, n)
	return nil
}

func TestFreeName(t *testing.T) {
	for in, want := range map[string]string{"a.pdf": "a (3).pdf", "b": "b (2)", ".env": ".env (2)"} {
		if got := freeName(in, map[string]bool{"a.pdf": true, "a (2).pdf": true}); got != want {
			t.Errorf("freeName(%q) = %q, want %q", in, got, want)
		}
	}
}

// Runs against a real, migrated database:
// KAIRSO_TEST_DATABASE_URL=postgres://… go test ./internal/features/files/
func TestTrash(t *testing.T) {
	url := os.Getenv("KAIRSO_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("KAIRSO_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	one := func(sql string, args ...any) (id string) {
		t.Helper()
		if err := pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	no := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	tag := time.Now().Format("150405.000000")
	boss := one(`INSERT INTO users (name, alias, firebase_uid) VALUES ('Boss', $1, $1) RETURNING id`, "fb"+tag)
	staff := one(`INSERT INTO users (name, alias, firebase_uid) VALUES ('Staff', $1, $1) RETURNING id`, "fs"+tag)
	ws := one(`INSERT INTO workspaces (name, created_by_id) VALUES ('Files', $1) RETURNING id`, boss)
	other := one(`INSERT INTO workspaces (name, created_by_id) VALUES ('Other', $1) RETURNING id`, boss)
	for _, m := range [][3]string{{ws, boss, "holder"}, {ws, staff, "member"}, {other, boss, "holder"}} {
		_, err := pool.Exec(ctx, `INSERT INTO workspace_users (workspace_id, user_id, role) VALUES ($1, $2, $3::workspace_role)`, m[0], m[1], m[2])
		no(err)
	}
	store := &fakeStorage{}
	svc := NewService(NewRepository(pool), store)
	obj := func(n string) string { return "files/workspace/" + ws + "/" + n }
	file := func(folder, name, object string) string {
		t.Helper()
		f, err := svc.CreateFile(ctx, ws, boss, CreateFileRequest{FolderID: folder, Name: name, ObjectName: object, SizeBytes: 5})
		no(err)
		return f.ID
	}
	folder := func(parent, name string) string {
		t.Helper()
		f, err := svc.CreateFolder(ctx, ws, boss, CreateFolderRequest{ParentID: parent, Name: name})
		no(err)
		return f.ID
	}
	trash := func(want ...string) {
		t.Helper()
		items, err := svc.ListTrash(ctx, ws, boss)
		no(err)
		var names []string
		for _, it := range items {
			names = append(names, it.Name)
			if it.DeletedByName != "Boss" {
				t.Fatalf("deleted by %q", it.DeletedByName)
			}
		}
		slices.Sort(names)
		if !slices.Equal(names, want) {
			t.Fatalf("trash = %v, want %v", names, want)
		}
	}

	a := folder("", "A")
	b := folder(a, "B")
	early := file(b, "early.txt", obj("early"))
	deep := file(b, "deep.txt", obj("deep"))
	file(a, "top.txt", obj("top"))
	cp, err := svc.CopyFile(ctx, ws, boss, deep)
	no(err)
	if cp.Name != "deep (2).txt" || cp.FolderID == nil || *cp.FolderID != b {
		t.Fatalf("copy = %+v", cp)
	}
	if _, err := svc.CopyFile(ctx, ws, staff, deep); err != ErrForbidden {
		t.Fatalf("member copy: %v", err)
	}
	if _, err := svc.ListTrash(ctx, ws, staff); err != ErrForbidden {
		t.Fatalf("member trash: %v", err)
	}

	// A folder is one entry; what was deleted before it stays its own entry.
	no(svc.DeleteFile(ctx, ws, boss, early))
	no(svc.DeleteFolder(ctx, ws, boss, a))
	trash("A", "early.txt")
	tree, err := svc.GetTree(ctx, ws, boss)
	no(err)
	if len(tree.Folders)+len(tree.RootFiles) != 0 {
		t.Fatalf("tree not empty: %+v", tree)
	}

	// Another workspace can neither restore nor purge them.
	if err := svc.RestoreTrash(ctx, other, boss, TrashRequest{FolderIDs: []string{a}, FileIDs: []string{early}}); err != ErrNotFound {
		t.Fatalf("other workspace restore: %v", err)
	}
	no(svc.PurgeTrash(ctx, other, boss, TrashRequest{FolderIDs: []string{a}, FileIDs: []string{early}}))
	trash("A", "early.txt")

	no(svc.RestoreTrash(ctx, ws, boss, TrashRequest{FolderIDs: []string{a}}))
	trash("early.txt")
	tree, err = svc.GetTree(ctx, ws, boss)
	no(err)
	if len(tree.Folders) != 1 || len(tree.Folders[0].Files) != 1 || len(tree.Folders[0].Children) != 1 || len(tree.Folders[0].Children[0].Files) != 2 {
		t.Fatalf("restored tree = %+v", tree)
	}
	if n := tree.Folders[0].Files[0].CreatedByName; n != "Boss" {
		t.Fatalf("uploader = %q", n)
	}

	// A subfolder whose parent is gone comes back at the top level.
	no(svc.DeleteFolder(ctx, ws, boss, b))
	no(svc.DeleteFolder(ctx, ws, boss, a))
	trash("A", "B", "early.txt")
	no(svc.PurgeTrash(ctx, ws, boss, TrashRequest{FolderIDs: []string{a}}))
	trash("B", "early.txt")
	if !slices.Equal(store.removed, []string{obj("top")}) {
		t.Fatalf("removed = %v", store.removed)
	}
	no(svc.RestoreTrash(ctx, ws, boss, TrashRequest{FolderIDs: []string{b}, FileIDs: []string{early}}))
	trash()
	tree, err = svc.GetTree(ctx, ws, boss)
	no(err)
	if len(tree.Folders) != 1 || tree.Folders[0].Name != "B" || len(tree.Folders[0].Files) != 3 {
		t.Fatalf("tree = %+v", tree)
	}

	// The stored object stays while a copy uses it; objects outside the workspace are never removed.
	store.removed = nil
	foreign := file("", "foreign.txt", "files/workspace/"+other+"/x")
	for _, id := range []string{deep, foreign} {
		no(svc.DeleteFile(ctx, ws, boss, id))
	}
	no(svc.PurgeTrash(ctx, ws, boss, TrashRequest{FileIDs: []string{deep, foreign, early}}))
	if len(store.removed) != 0 {
		t.Fatalf("removed = %v", store.removed)
	}
	if _, err := svc.repo.GetFile(ctx, early); err != nil {
		t.Fatal("purge deleted a file that was not in the trash")
	}
	no(svc.DeleteFile(ctx, ws, boss, cp.ID))
	no(svc.PurgeTrash(ctx, ws, boss, TrashRequest{FileIDs: []string{cp.ID}}))
	if !slices.Equal(store.removed, []string{obj("deep")}) {
		t.Fatalf("removed = %v", store.removed)
	}
}
