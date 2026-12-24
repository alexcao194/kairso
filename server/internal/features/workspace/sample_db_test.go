package workspace

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Runs against a real database. It needs a migrated one:
// KAIRSO_TEST_DATABASE_URL=postgres://… go test ./internal/features/workspace/
func TestCreateWorkspaceSampleData(t *testing.T) {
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
	svc := NewService(NewRepository(pool))

	count := func(sql, id string) (n int) {
		t.Helper()
		if err := pool.QueryRow(ctx, sql, id).Scan(&n); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return n
	}
	const (
		projects = `SELECT COUNT(*) FROM projects WHERE workspace_id = $1`
		notes    = `SELECT COUNT(*) FROM workspace_notes WHERE workspace_id = $1`
		tasks    = `SELECT COUNT(*) FROM tasks t JOIN projects p ON p.id = t.project_id WHERE p.workspace_id = $1`
		mine     = `SELECT COUNT(*) FROM tasks t JOIN projects p ON p.id = t.project_id JOIN task_workers w ON w.task_id = t.id AND w.user_id = t.created_by_id WHERE p.workspace_id = $1`
		sprints  = `SELECT COUNT(*) FROM module_sprints s JOIN modules m ON m.id = s.module_id JOIN projects p ON p.id = m.project_id
			WHERE p.workspace_id = $1 AND s.start_date = (m.start_date AT TIME ZONE 'Asia/Ho_Chi_Minh')::date`
	)

	for locale, name := range map[string]string{"vi": sampleProjectName.vi, "en": sampleProjectName.en} {
		var userID string
		suffix := locale + time.Now().Format("150405.000000")
		if err := pool.QueryRow(ctx, `INSERT INTO users (name, alias, firebase_uid, locale) VALUES ('Lan', 'ws'||$1, 'fb-ws'||$1, $2) RETURNING id`, suffix, locale).Scan(&userID); err != nil {
			t.Fatal(err)
		}

		empty, err := svc.CreateWorkspace(ctx, userID, CreateWorkspaceRequest{Name: "Empty"})
		if err != nil {
			t.Fatal(err)
		}
		if p, n := count(projects, empty.ID), count(notes, empty.ID); p != 0 || n != 0 {
			t.Errorf("%s: empty workspace has %d projects, %d notes", locale, p, n)
		}

		ws, err := svc.CreateWorkspace(ctx, userID, CreateWorkspaceRequest{Name: "Sample", WithSampleData: true})
		if err != nil {
			t.Fatal(err)
		}
		if n := count(notes, ws.ID); n != 1 {
			t.Errorf("%s: notes = %d", locale, n)
		}
		if a, b := count(tasks, ws.ID), count(mine, ws.ID); a != len(sampleTasks) || b != a {
			t.Errorf("%s: tasks = %d, assigned to the creator = %d, want %d", locale, a, b, len(sampleTasks))
		}
		if n := count(sprints, ws.ID); n != len(sampleModules) {
			t.Errorf("%s: sprints starting with their module = %d, want %d", locale, n, len(sampleModules))
		}
		var project, role string
		var counter int
		if err := pool.QueryRow(ctx, `SELECT p.name, p.task_sequence_counter, pu.role FROM projects p JOIN project_users pu ON pu.project_id = p.id AND pu.user_id = $2 WHERE p.workspace_id = $1`, ws.ID, userID).Scan(&project, &counter, &role); err != nil {
			t.Fatal(err)
		}
		if project != name || counter != len(sampleTasks) || role != "holder" {
			t.Errorf("%s: project %q, counter %d, role %s", locale, project, counter, role)
		}
	}
}
