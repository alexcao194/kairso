package jira

import (
	"bytes"
	"context"
	"io"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// These tests run the import and export against a real database. They need a migrated, empty
// database: KAIRSO_TEST_DATABASE_URL=postgres://… go test ./internal/features/jira/
func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("KAIRSO_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("KAIRSO_TEST_DATABASE_URL not set")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

type seed struct {
	workspace, project, admin, minh, outsider string
}

func seedProject(t *testing.T, pool *pgxpool.Pool, name string) seed {
	t.Helper()
	ctx := context.Background()
	var s seed
	q := func(sql string, args ...any) string {
		var id string
		if err := pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return id
	}
	suffix := time.Now().Format("150405.000000")
	s.admin = q(`INSERT INTO users (name, alias, firebase_uid, email) VALUES ('Lan Nguyễn', 'lan'||$1, 'fb-lan'||$1, 'lan'||$1||'@acme.vn') RETURNING id`, suffix)
	s.minh = q(`INSERT INTO users (name, alias, firebase_uid, email) VALUES ('Minh Tran', 'minh'||$1, 'fb-minh'||$1, 'minh'||$1||'@acme.vn') RETURNING id`, suffix)
	s.outsider = q(`INSERT INTO users (name, alias, firebase_uid) VALUES ('Out', 'out'||$1, 'fb-out'||$1) RETURNING id`, suffix)
	s.workspace = q(`INSERT INTO workspaces (name, created_by_id) VALUES ('WS', $1) RETURNING id`, s.admin)
	s.project = q(`INSERT INTO projects (name, workspace_id) VALUES ($1, $2) RETURNING id`, name, s.workspace)
	if _, err := pool.Exec(ctx, `INSERT INTO workspace_users (workspace_id, user_id, role) VALUES ($1, $2, 'holder'), ($1, $3, 'member')`, s.workspace, s.admin, s.minh); err != nil {
		t.Fatal(err)
	}
	return s
}

func waitStatus(t *testing.T, svc *Service, s seed, id string, want string) *JiraImportResponse {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		imp, err := svc.GetImport(context.Background(), s.workspace, s.project, s.admin, id)
		if err != nil {
			t.Fatal(err)
		}
		if imp.Status == want {
			return imp
		}
		if imp.Status != StatusFetching && imp.Status != StatusImporting {
			t.Fatalf("status %s (want %s), error %q", imp.Status, want, imp.Error)
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("import %s never reached %s", id, want)
	return nil
}

func count(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

func TestCSVImportAndExportRoundTrip(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	s := seedProject(t, pool, "Shop Web")
	svc := NewService(NewRepository(pool), nil, true)

	// A member, not a manager, may export but not import.
	if _, err := svc.CreateCSVImport(ctx, s.workspace, s.project, s.minh, CreateJiraCSVImportRequest{Content: cloudCSV}); err != ErrForbidden {
		t.Fatalf("member import: %v", err)
	}
	if _, err := svc.ListImports(ctx, s.workspace, s.project, s.outsider); err != ErrForbidden {
		t.Fatalf("outsider list: %v", err)
	}

	imp, err := svc.CreateCSVImport(ctx, s.workspace, s.project, s.admin, CreateJiraCSVImportRequest{FileName: "shop.csv", Content: cloudCSV})
	if err != nil {
		t.Fatal(err)
	}
	if imp.Status != StatusReady || imp.Summary == nil || imp.Summary.Issues != 3 {
		t.Fatalf("read: %+v", imp)
	}
	// Minh is matched by name; the reporter Lan only folds to "lan nguyen" = "Lan Nguyễn".
	people := map[string]string{}
	for _, p := range imp.Summary.People {
		people[p.Key] = p.Suggested
	}
	if people["acc-minh"] != s.minh || people["acc-lan"] != s.admin {
		t.Fatalf("suggested people = %v", people)
	}

	if _, err := svc.RunImport(ctx, s.workspace, s.project, s.admin, imp.ID, RunJiraImportRequest{
		ModuleBy: ModuleByEpic, People: map[string]string{"acc-x": s.outsider},
	}); err == nil {
		t.Fatal("want an error for a person mapped outside the project")
	}
	if _, err := svc.RunImport(ctx, s.workspace, s.project, s.admin, imp.ID, RunJiraImportRequest{
		ModuleBy:     ModuleByEpic,
		Statuses:     map[string]string{"Code Review": statusReview},
		Comments:     true,
		Attachments:  true,
		SkipExisting: true,
	}); err != nil {
		t.Fatal(err)
	}
	done := waitStatus(t, svc, s, imp.ID, StatusDone)
	r := done.Result
	if r == nil || r.Created != 2 || r.Modules != 1 || r.Labels != 2 || r.Comments != 2 || r.FirstCode == "" {
		t.Fatalf("result = %+v", r)
	}

	// The story is in the epic's module, assigned to Minh, done with its Jira dates; the sub-task under it.
	var storyID, module, status, desc, creator string
	var created time.Time
	var estimation int
	if err := pool.QueryRow(ctx, `SELECT t.id, m.name, t.status, t.description, t.created_by_id, t.created_at, t.estimation
		FROM tasks t JOIN modules m ON m.id = t.module_id WHERE t.project_id = $1 AND t.title = 'Pay by card'`, s.project).
		Scan(&storyID, &module, &status, &desc, &creator, &created, &estimation); err != nil {
		t.Fatal(err)
	}
	if module != "Checkout epic" || status != "done" || creator != s.admin || estimation != 2 || created.Year() != 2026 {
		t.Errorf("story: module %q status %q creator %q estimation %d created %v", module, status, creator, estimation, created)
	}
	if !strings.Contains(desc, "**Bold**") || !strings.Contains(desc, "Tệp đính kèm trên Jira") || !strings.Contains(desc, "Jira: SHOP-2 · 5 story points") {
		t.Errorf("description:\n%s", desc)
	}
	if n := count(t, pool, `SELECT COUNT(*) FROM task_workers WHERE task_id = $1 AND user_id = $2`, storyID, s.minh); n != 1 {
		t.Errorf("story workers = %d", n)
	}
	if n := count(t, pool, `SELECT COUNT(*) FROM tasks WHERE parent_id = $1 AND status = 'review'`, storyID); n != 1 {
		t.Errorf("review sub-tasks of the story = %d", n)
	}
	if n := count(t, pool, `SELECT COUNT(*) FROM task_comments WHERE task_id = $1 AND author_id = $2 AND content = 'Looks good; ship it'`, storyID, s.admin); n != 1 {
		t.Errorf("Lan's comment = %d", n)
	}
	if n := count(t, pool, `SELECT COUNT(*) FROM task_label_tasks WHERE task_id = $1`, storyID); n != 2 {
		t.Errorf("story labels = %d", n)
	}
	if n := count(t, pool, `SELECT task_sequence_counter FROM projects WHERE id = $1`, s.project); n != 2 {
		t.Errorf("sequence counter = %d", n)
	}

	// Importing the same file again skips both issues.
	again, err := svc.CreateCSVImport(ctx, s.workspace, s.project, s.admin, CreateJiraCSVImportRequest{Content: cloudCSV})
	if err != nil {
		t.Fatal(err)
	}
	if again.Summary.Linked != 2 {
		t.Errorf("linked = %d", again.Summary.Linked)
	}
	if _, err := svc.RunImport(ctx, s.workspace, s.project, s.admin, again.ID, RunJiraImportRequest{ModuleBy: ModuleByEpic, SkipExisting: true}); err != nil {
		t.Fatal(err)
	}
	if r := waitStatus(t, svc, s, again.ID, StatusDone).Result; r.Created != 0 || r.Skipped != 2 || r.Modules != 0 {
		t.Errorf("second run = %+v", r)
	}
	if _, err := svc.RunImport(ctx, s.workspace, s.project, s.admin, again.ID, RunJiraImportRequest{ModuleBy: ModuleByEpic}); err != ErrConflict {
		t.Errorf("rerun of a done import: %v", err)
	}

	// Export, then read the export back.
	out, err := svc.Export(ctx, s.workspace, s.project, s.minh)
	if err != nil {
		t.Fatal(err)
	}
	back, err := ParseCSV(out.Data)
	if err != nil {
		t.Fatalf("parse export: %v\n%s", err, out.Data)
	}
	if len(back) != 3 {
		t.Fatalf("exported %d rows:\n%s", len(back), out.Data)
	}
	var epic, story, sub *Issue
	for i := range back {
		switch back[i].Summary {
		case "Checkout epic":
			epic = &back[i]
		case "Pay by card":
			story = &back[i]
		case "Card form":
			sub = &back[i]
		}
	}
	if epic == nil || !epic.IsEpic() || story == nil || sub == nil {
		t.Fatalf("export rows: %+v", back)
	}
	if story.ParentKey != epic.Key || sub.ParentKey != story.Key || !sub.Subtask {
		t.Errorf("hierarchy: story parent %q (epic %q), sub parent %q (story %q)", story.ParentKey, epic.Key, sub.ParentKey, story.Key)
	}
	if story.Status != "Done" || story.Priority != "High" || story.Assignee == nil || !strings.HasPrefix(story.Assignee.Email, "minh") {
		t.Errorf("story: status %q priority %q assignee %+v", story.Status, story.Priority, story.Assignee)
	}
	if len(story.Comments) != 2 || story.EstimateSec != 7200 || len(story.Labels) != 2 || story.Due == nil {
		t.Errorf("story: comments %d estimate %d labels %v due %v", len(story.Comments), story.EstimateSec, story.Labels, story.Due)
	}
}

type memStorage struct {
	mu    sync.Mutex
	files map[string][]byte
}

func (m *memStorage) PutObject(_ context.Context, name string, r io.Reader, _ int64, _ string) (string, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return "", err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.files[name] = data
	return "https://cdn.test/" + name, nil
}

func TestAPIImportCopiesAttachments(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	s := seedProject(t, pool, "Api")
	srv := fakeJira(t)
	defer srv.Close()
	store := &memStorage{files: map[string][]byte{}}
	svc := NewService(NewRepository(pool), store, true)

	if _, err := svc.CreateAPIImport(ctx, s.workspace, s.project, s.admin, CreateJiraAPIImportRequest{BaseURL: srv.URL, Email: "me@acme.vn", APIToken: "bad", Query: "SHOP"}); err == nil {
		t.Fatal("want a sign-in error")
	}
	imp, err := svc.CreateAPIImport(ctx, s.workspace, s.project, s.admin, CreateJiraAPIImportRequest{BaseURL: srv.URL, Email: "me@acme.vn", APIToken: "tok", Query: "SHOP"})
	if err != nil {
		t.Fatal(err)
	}
	ready := waitStatus(t, svc, s, imp.ID, StatusReady)
	if ready.Summary.Account != "Me" || ready.Summary.Issues != 2 {
		t.Fatalf("summary = %+v", ready.Summary)
	}
	// The fake's attachment URL is relative to the server; point it at the server.
	if _, err := pool.Exec(ctx, `UPDATE jira_imports SET issues = replace(issues::text, 'SERVER', $2)::jsonb WHERE id = $1`, imp.ID, srv.URL); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RunImport(ctx, s.workspace, s.project, s.admin, imp.ID, RunJiraImportRequest{ModuleBy: ModuleBySprint, Attachments: true}); err == nil {
		t.Fatal("want an error: attachments without the token")
	}
	if _, err := svc.RunImport(ctx, s.workspace, s.project, s.admin, imp.ID, RunJiraImportRequest{
		ModuleBy: ModuleBySprint, Comments: true, Attachments: true, Email: "me@acme.vn", APIToken: "tok",
	}); err != nil {
		t.Fatal(err)
	}
	r := waitStatus(t, svc, s, imp.ID, StatusDone).Result
	if r.Created != 2 || r.Attachments != 1 || r.Sprints != 1 || r.Modules != 1 || len(r.Warnings) != 0 {
		t.Fatalf("result = %+v", r)
	}
	var desc, url string
	if err := pool.QueryRow(ctx, `SELECT t.description, a.file_url FROM tasks t JOIN entity_attachments a ON a.entity_id = t.id WHERE t.project_id = $1`, s.project).Scan(&desc, &url); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(desc, "![a.png]("+url+")") || !strings.Contains(desc, "/browse/SHOP-2") {
		t.Errorf("description %q, file %q", desc, url)
	}
	var got []byte
	for _, v := range store.files {
		got = v
	}
	if !bytes.Equal(got, []byte("png")) {
		t.Errorf("stored file = %q", got)
	}
	var sprintName string
	if err := pool.QueryRow(ctx, `SELECT s.name FROM module_sprints s JOIN modules m ON m.id = s.module_id WHERE m.project_id = $1`, s.project).Scan(&sprintName); err != nil || sprintName != "Sprint 1" {
		t.Errorf("sprint %q, %v", sprintName, err)
	}
}
