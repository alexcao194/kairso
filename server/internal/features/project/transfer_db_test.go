package project

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type sentNotifications struct{ events []ProjectNotificationEvent }

func (s *sentNotifications) PublishProjectNotification(_ context.Context, e ProjectNotificationEvent) error {
	s.events = append(s.events, e)
	return nil
}

// Runs against a real, migrated database:
// KAIRSO_TEST_DATABASE_URL=postgres://… go test ./internal/features/project/
func TestTransferProject(t *testing.T) {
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
	one := func(sql string, args ...any) (v string) {
		t.Helper()
		if err := pool.QueryRow(ctx, sql, args...).Scan(&v); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return v
	}
	run := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	tag := time.Now().Format("150405.000000")
	user := func(name string) string {
		return one(`INSERT INTO users (name, alias, firebase_uid) VALUES ($1, $2, $2) RETURNING id`, name, name+tag)
	}
	boss, stays, leaves := user("boss"), user("stays"), user("leaves")
	workspace := func(name string) string {
		return one(`INSERT INTO workspaces (name, created_by_id) VALUES ($1, $2) RETURNING id`, name, boss)
	}
	a, b := workspace("A"+tag), workspace("B"+tag)
	t.Cleanup(func() {
		run(`DELETE FROM workspaces WHERE id = ANY($1::uuid[])`, []string{a, b})
		run(`DELETE FROM entity_update_histories WHERE changed_by_id = $1`, boss)
		run(`DELETE FROM users WHERE id = ANY($1::uuid[])`, []string{boss, stays, leaves})
	})
	join := func(ws, u, role string) {
		run(`INSERT INTO workspace_users (workspace_id, user_id, role) VALUES ($1, $2, $3::text::workspace_role)`, ws, u, role)
	}
	join(a, boss, "admin")
	join(a, stays, "member")
	join(a, leaves, "holder")
	join(b, stays, "member")

	p := one(`INSERT INTO projects (workspace_id, name) VALUES ($1, 'P') RETURNING id`, a)
	other := one(`INSERT INTO projects (workspace_id, name) VALUES ($1, 'Other') RETURNING id`, a)
	inB := one(`INSERT INTO projects (workspace_id, name) VALUES ($1, 'In B') RETURNING id`, b)
	for u, role := range map[string]string{boss: "admin", stays: "member", leaves: "holder"} {
		run(`INSERT INTO project_users (project_id, user_id, role) VALUES ($1, $2, $3::text::project_role)`, p, u, role)
	}
	module := func(project string) string {
		return one(`INSERT INTO modules (name, project_id) VALUES ('M', $1) RETURNING id`, project)
	}
	m, mOther, mB := module(p), module(other), module(inB)
	run(`INSERT INTO tasks (project_id, module_id, created_by_id, title, priority, sequence_no) VALUES ($1, $2, $3, 'T', 1, 1)`, p, m, boss)

	parent := one(`INSERT INTO file_folders (workspace_id, name) VALUES ($1, 'Shared') RETURNING id`, a)
	root := one(`INSERT INTO file_folders (workspace_id, name, kind, project_id, parent_id) VALUES ($1, 'P', 'project', $2, $3) RETURNING id`, a, p, parent)
	sub := one(`INSERT INTO file_folders (workspace_id, name, parent_id) VALUES ($1, 'Sub', $2) RETURNING id`, a, root)
	file := func(folder any, deleted bool) string {
		return one(`INSERT INTO files (workspace_id, folder_id, name, object_name, deleted_at) VALUES ($1, $2::uuid, 'f', 'o', CASE WHEN $3 THEN now() END) RETURNING id`, a, folder, deleted)
	}
	fSub, fTrash, fShared := file(sub, false), file(root, true), file(parent, false)

	meeting := one(`INSERT INTO meeting_minutes (workspace_id, project_id, title, meeting_date) VALUES ($1, $2, 'MM', now()) RETURNING id`, a, p)
	run(`INSERT INTO git_connections (workspace_id, project_id, base_url, repo_path, secret) VALUES ($1, $2, 'x', 'y', 'z')`, a, p)
	run(`INSERT INTO notifications (workspace_id, user_id, title, data) VALUES ($1::uuid, $2, 'n', jsonb_build_object('projectId', $3::text, 'workspaceId', ($1::uuid)::text))`, a, stays, p)

	customer := func(ws, name string) string {
		return one(`INSERT INTO customers (workspace_id, name, tax_code) VALUES ($1, $2, '123') RETURNING id`, ws, name)
	}
	acme, only, unused := customer(a, "ACME"), customer(a, "Only A"), customer(a, "Unused")
	acmeB := customer(b, "acme")
	quote := func(ws, project, module string, customer any, number string, version int) string {
		return one(`INSERT INTO quotes (workspace_id, project_id, module_id, customer_id, number, title, currency, issue_date, version)
			VALUES ($1, $2, $3, $4::uuid, $5, 'q', 'VND', now(), $6) RETURNING id`, ws, project, module, customer, number, version)
	}
	q1 := quote(a, p, m, acme, "BG-2026-0001", 1)
	q1v2 := quote(a, p, m, acme, "BG-2026-0001", 2)
	q2 := quote(a, p, m, only, "BG-2026-0007", 1)
	stay := quote(a, other, mOther, unused, "BG-2026-0002", 1)
	quote(b, inB, mB, nil, "BG-2026-0001", 1)
	quote(b, inB, mB, nil, "BG-2026-0001-2", 1)
	run(`INSERT INTO quote_counters (workspace_id, year, last_number) VALUES ($1, 2026, 1)`, b)

	sent := &sentNotifications{}
	svc := NewService(NewRepository(pool), sent)

	// Not in B, then only a member there: refused either way, and nothing moves.
	for _, role := range []string{"", "member"} {
		if role != "" {
			join(b, boss, role)
		}
		if _, err := svc.TransferProject(ctx, a, p, b, boss); !errors.Is(err, ErrTransferForbidden) {
			t.Fatalf("role %q in the target: got %v", role, err)
		}
	}
	run(`UPDATE workspace_users SET role = 'admin' WHERE workspace_id = $1 AND user_id = $2`, b, boss)
	if _, err := svc.TransferProject(ctx, a, p, b, stays); !errors.Is(err, ErrTransferForbidden) {
		t.Fatalf("a member moved the project: %v", err)
	}
	if _, err := svc.TransferProject(ctx, a, p, a, boss); !errors.Is(err, ErrTransferSameWorkspace) {
		t.Fatalf("same workspace: %v", err)
	}
	if _, err := svc.TransferProject(ctx, a, inB, b, boss); !errors.Is(err, ErrTransferNotFound) {
		t.Fatalf("a project of another workspace: %v", err)
	}
	if got := one(`SELECT workspace_id FROM projects WHERE id = $1`, p); got != a {
		t.Fatal("a refused transfer moved the project")
	}

	targets, err := svc.ListTransferTargets(ctx, a, boss)
	if err != nil || len(targets) != 1 || targets[0].ID != b {
		t.Fatalf("targets: %+v, %v", targets, err)
	}
	if targets, _ := svc.ListTransferTargets(ctx, b, stays); len(targets) != 0 {
		t.Fatalf("a member may move to %+v", targets)
	}

	pre, err := svc.PreviewTransfer(ctx, a, p, b, boss)
	if err != nil {
		t.Fatal(err)
	}
	if pre.ModuleCount != 1 || pre.TaskCount != 1 || pre.FileCount != 1 || pre.MeetingCount != 1 || pre.QuoteCount != 2 || pre.RenumberedQuoteCount != 1 ||
		len(pre.LeavingMembers) != 1 || pre.LeavingMembers[0].UserID != leaves {
		t.Fatalf("preview: %+v", pre)
	}

	got, err := svc.TransferProject(ctx, a, p, b, boss)
	if err != nil {
		t.Fatal(err)
	}
	if got.WorkspaceID != b {
		t.Fatalf("project is in %s", got.WorkspaceID)
	}
	check := func(what, want, sql string, args ...any) {
		t.Helper()
		if v := one(sql, args...); v != want {
			t.Errorf("%s: got %s, want %s", what, v, want)
		}
	}
	for _, id := range []string{root, sub} {
		check("folder", b, `SELECT workspace_id FROM file_folders WHERE id = $1`, id)
	}
	check("project folder leaves its old parent", "true", `SELECT (parent_id IS NULL)::text FROM file_folders WHERE id = $1`, root)
	check("subfolder keeps its parent", root, `SELECT parent_id FROM file_folders WHERE id = $1`, sub)
	check("file", b, `SELECT workspace_id FROM files WHERE id = $1`, fSub)
	check("trashed file", b, `SELECT workspace_id FROM files WHERE id = $1`, fTrash)
	check("shared file", a, `SELECT workspace_id FROM files WHERE id = $1`, fShared)
	check("shared folder", a, `SELECT workspace_id FROM file_folders WHERE id = $1`, parent)
	check("meeting", b, `SELECT workspace_id FROM meeting_minutes WHERE id = $1`, meeting)
	check("git", b, `SELECT workspace_id FROM git_connections WHERE project_id = $1`, p)
	check("notification", b, `SELECT data->>'workspaceId' FROM notifications WHERE workspace_id = $1 AND user_id = $2`, b, stays)
	for _, id := range []string{q1, q1v2} {
		check("taken quote number", "BG-2026-0001-3", `SELECT number FROM quotes WHERE id = $1 AND workspace_id = $2`, id, b)
		check("existing customer", acmeB, `SELECT customer_id FROM quotes WHERE id = $1`, id)
	}
	check("free quote number", "BG-2026-0007", `SELECT number FROM quotes WHERE id = $1 AND workspace_id = $2`, q2, b)
	check("copied customer", b, `SELECT c.workspace_id FROM quotes q JOIN customers c ON c.id = q.customer_id WHERE q.id = $1`, q2)
	check("customers in A", "3", `SELECT count(*)::text FROM customers WHERE workspace_id = $1`, a)
	check("customers in B", "2", `SELECT count(*)::text FROM customers WHERE workspace_id = $1`, b)
	check("other quote", a, `SELECT workspace_id FROM quotes WHERE id = $1`, stay)
	check("quote counter", "7", `SELECT last_number::text FROM quote_counters WHERE workspace_id = $1 AND year = 2026`, b)
	check("members left", "2", `SELECT count(*)::text FROM project_users WHERE project_id = $1`, p)
	check("new holder", boss, `SELECT user_id FROM project_users WHERE project_id = $1 AND role = 'holder'`, p)
	check("history", "B"+tag, `SELECT new_value FROM entity_update_histories WHERE entity_id = $1 AND field = 'workspace'`, p)

	where := map[string]string{}
	for _, e := range sent.events {
		where[e.RecipientID] = e.WorkspaceID + e.ProjectID
	}
	if len(sent.events) != 2 || where[leaves] != a || where[stays] != b+p || slices.ContainsFunc(sent.events, func(e ProjectNotificationEvent) bool { return e.WorkspaceName != "B"+tag }) {
		t.Errorf("notifications: %+v", sent.events)
	}
}
