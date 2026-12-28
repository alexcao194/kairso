package project_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/alexcao194/kairso/internal/api/rest/middleware"
	"github.com/alexcao194/kairso/internal/config"
	"github.com/alexcao194/kairso/internal/features/module"
	"github.com/alexcao194/kairso/internal/features/project"
	"github.com/alexcao194/kairso/internal/features/task"
	"github.com/alexcao194/kairso/internal/features/workspace"
	"github.com/alexcao194/kairso/pkg/jwt"
	"github.com/jackc/pgx/v5/pgxpool"
)

// scopeEnv is workspace A with projects P and Sibling, and workspace B with project Foreign, behind
// the real workspace, project, module and task routes.
//
//	member     in A and P
//	colleague  in A only
//	wsHolder   holder of A
//	both       in A and P, and in B
//	outsider   holder of B and of Foreign
type scopeEnv struct {
	t                   *testing.T
	pool                *pgxpool.Pool
	mux                 *http.ServeMux
	users, tokens       map[string]string
	a, b                string
	p, sibling, foreign string
}

func newScopeEnv(t *testing.T) *scopeEnv {
	url := os.Getenv("KAIRSO_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("KAIRSO_TEST_DATABASE_URL not set")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	e := &scopeEnv{t: t, pool: pool, mux: http.NewServeMux(), users: map[string]string{}, tokens: map[string]string{}}

	tag := time.Now().Format("150405.000000")
	tokenSvc := jwt.NewJWTService("test")
	ids := []string{}
	for _, name := range []string{"member", "colleague", "wsHolder", "both", "outsider"} {
		id := e.one(`INSERT INTO users (name, alias, firebase_uid) VALUES ($1, $2, $2) RETURNING id`, name, name+tag)
		token, _, err := tokenSvc.GenerateToken(&config.AppConfig{AccessTokenDuration: time.Hour}, id)
		if err != nil {
			t.Fatal(err)
		}
		e.users[name], e.tokens[name], ids = id, token, append(ids, id)
	}
	e.a = e.one(`INSERT INTO workspaces (name, created_by_id) VALUES ($1, $2) RETURNING id`, "A"+tag, e.users["wsHolder"])
	e.b = e.one(`INSERT INTO workspaces (name, created_by_id) VALUES ($1, $2) RETURNING id`, "B"+tag, e.users["outsider"])
	t.Cleanup(func() {
		e.run(`DELETE FROM workspaces WHERE id = ANY($1::uuid[])`, []string{e.a, e.b})
		e.run(`DELETE FROM entity_attachments WHERE uploader_id = ANY($1::uuid[])`, ids)
		e.run(`DELETE FROM entity_update_histories WHERE changed_by_id = ANY($1::uuid[])`, ids)
		e.run(`DELETE FROM users WHERE id = ANY($1::uuid[])`, ids)
	})
	e.joinWorkspace(e.a, "member", "member")
	e.joinWorkspace(e.a, "colleague", "member")
	e.joinWorkspace(e.a, "wsHolder", "holder")
	e.joinWorkspace(e.a, "both", "member")
	e.joinWorkspace(e.b, "both", "member")
	e.joinWorkspace(e.b, "outsider", "holder")
	newProject := func(ws string) string {
		return e.one(`INSERT INTO projects (workspace_id, name) VALUES ($1, 'P') RETURNING id`, ws)
	}
	e.p, e.sibling, e.foreign = newProject(e.a), newProject(e.a), newProject(e.b)
	e.joinProject(e.p, "member", "member")
	e.joinProject(e.p, "both", "member")
	e.joinProject(e.foreign, "outsider", "holder")

	auth := middleware.NewAuthMiddleware(tokenSvc)
	workspace.NewHandler(workspace.NewService(workspace.NewRepository(pool))).RegisterRoutes(e.mux, auth)
	project.NewHandler(project.NewService(project.NewRepository(pool))).RegisterRoutes(e.mux, auth)
	module.NewHandler(module.NewService(module.NewRepository(pool))).RegisterRoutes(e.mux, auth)
	task.NewHandler(task.NewService(task.NewRepository(pool))).RegisterRoutes(e.mux, auth)
	return e
}

func (e *scopeEnv) one(sql string, args ...any) (v string) {
	e.t.Helper()
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return v
}

func (e *scopeEnv) run(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.pool.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
}

func (e *scopeEnv) joinWorkspace(ws, user, role string) {
	e.t.Helper()
	e.run(`INSERT INTO workspace_users (workspace_id, user_id, role) VALUES ($1, $2, $3::text::workspace_role)`, ws, e.users[user], role)
}

func (e *scopeEnv) joinProject(p, user, role string) {
	e.t.Helper()
	e.run(`INSERT INTO project_users (project_id, user_id, role) VALUES ($1, $2, $3::text::project_role)`, p, e.users[user], role)
}

func (e *scopeEnv) newTask(p string) string {
	e.t.Helper()
	return e.one(`INSERT INTO tasks (project_id, created_by_id, title, priority, sequence_no)
		VALUES ($1, $2, 'T', 1, (SELECT count(*) + 1 FROM tasks WHERE project_id = $1)) RETURNING id`, p, e.users["wsHolder"])
}

func (e *scopeEnv) newModule(p string) string {
	e.t.Helper()
	return e.one(`INSERT INTO modules (project_id, name) VALUES ($1, 'M') RETURNING id`, p)
}

func (e *scopeEnv) newLabel(p string) string {
	e.t.Helper()
	return e.one(`INSERT INTO task_labels (project_id, created_by_id, name) VALUES ($1, $2, 'L' || gen_random_uuid()) RETURNING id`, p, e.users["wsHolder"])
}

// expect calls the route as user, checks the status and returns the body.
func (e *scopeEnv) expect(user, method, path, body string, want int) string {
	e.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+e.tokens[user])
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)
	if rec.Code != want {
		e.t.Errorf("%s %s %s: got %d, want %d: %s", user, method, path, rec.Code, want, strings.TrimSpace(rec.Body.String()))
	}
	return rec.Body.String()
}

func (e *scopeEnv) count(what, want, sql string, args ...any) {
	e.t.Helper()
	if got := e.one(sql, args...); got != want {
		e.t.Errorf("%s: got %s, want %s", what, got, want)
	}
}

func TestAttachmentDeleteStaysInItsEntity(t *testing.T) {
	e := newScopeEnv(t)
	for _, kind := range []string{"task", "module"} {
		create := e.newTask
		if kind == "module" {
			create = e.newModule
		}
		attach := func(entity string) string {
			return e.one(`INSERT INTO entity_attachments (entity_type, entity_id, uploader_id, file_name, file_url)
				VALUES ($1, $2, $3, 'f', 'u') RETURNING id`, kind, entity, e.users["wsHolder"])
		}
		left := func(id, want string) {
			t.Helper()
			e.count(kind+" attachment", want, `SELECT count(*)::text FROM entity_attachments WHERE id = $1`, id)
		}
		mine := create(e.p)
		base := "/v1/" + kind + "s/" + mine + "/attachments/"

		// Of another workspace, of a sibling project, of another task or module of the same project.
		for _, other := range []string{create(e.foreign), create(e.sibling), create(e.p)} {
			id := attach(other)
			e.expect("member", "DELETE", base+id, "", 404)
			left(id, "1")
		}
		own := attach(mine)
		e.expect("outsider", "DELETE", base+own, "", 403)
		left(own, "1")
		e.expect("member", "DELETE", base+own, "", 204)
		left(own, "0")
		e.expect("colleague", "DELETE", base+attach(mine), "", 204)
	}
}

func TestLabelAttachStaysInTheProject(t *testing.T) {
	e := newScopeEnv(t)
	id := e.newTask(e.p)
	base := "/v1/tasks/" + id + "/labels/"
	attached := func(label, want string) {
		t.Helper()
		e.count("label on task", want, `SELECT count(*)::text FROM task_label_tasks WHERE task_id = $1 AND label_id = $2`, id, label)
	}
	deleted := e.newLabel(e.p)
	e.run(`UPDATE task_labels SET deleted_at = now() WHERE id = $1`, deleted)
	for _, label := range []string{e.newLabel(e.foreign), e.newLabel(e.sibling), deleted} {
		e.expect("member", "PUT", base+label, "", 404)
		attached(label, "0")
	}
	own := e.newLabel(e.p)
	e.expect("outsider", "PUT", base+own, "", 403)
	attached(own, "0")
	e.expect("member", "PUT", base+own, "", 204)
	e.expect("member", "PUT", base+own, "", 204) // again: no change
	attached(own, "1")

	// A foreign label attached before the check can still be taken off.
	old := e.newLabel(e.foreign)
	e.run(`INSERT INTO task_label_tasks (task_id, label_id) VALUES ($1, $2)`, id, old)
	e.expect("member", "DELETE", base+old, "", 204)
	attached(old, "0")
}

func TestAssigneesBelongToTheWorkspace(t *testing.T) {
	e := newScopeEnv(t)
	for path, table := range map[string]string{"workers": "task_workers", "fault-holders": "task_fault_holders"} {
		id := e.newTask(e.p)
		base := "/v1/tasks/" + id + "/" + path + "/"
		assigned := func(user, want string) {
			t.Helper()
			e.count(user+" in "+table, want, `SELECT count(*)::text FROM `+table+` WHERE task_id = $1 AND user_id = $2`, id, e.users[user])
		}
		e.expect("member", "PUT", base+e.users["outsider"], `{"weight":1}`, 400)
		assigned("outsider", "0")
		e.expect("outsider", "PUT", base+e.users["member"], `{"weight":1}`, 403)
		assigned("member", "0")
		for _, user := range []string{"member", "colleague"} {
			e.expect("member", "PUT", base+e.users[user], `{"weight":1}`, 200)
			assigned(user, "1")
		}
		// Someone assigned before the check can still be taken off.
		e.run(`INSERT INTO `+table+` (task_id, user_id, weight) VALUES ($1, $2, 1)`, id, e.users["outsider"])
		e.expect("member", "DELETE", base+e.users["outsider"], "", 204)
		assigned("outsider", "0")
	}

	members := "/v1/workspaces/" + e.a + "/projects/" + e.p + "/members"
	inProject := func(user, want string) {
		t.Helper()
		e.count(user+" in project", want, `SELECT count(*)::text FROM project_users WHERE project_id = $1 AND user_id = $2`, e.p, e.users[user])
	}
	e.expect("wsHolder", "POST", members, `{"userId":"`+e.users["outsider"]+`","role":"member"}`, 400)
	inProject("outsider", "0")
	e.expect("member", "POST", members, `{"userId":"`+e.users["colleague"]+`","role":"member"}`, 403)
	inProject("colleague", "0")
	e.expect("wsHolder", "POST", members, `{"userId":"`+e.users["colleague"]+`","role":"member"}`, 201)
	inProject("colleague", "1")
}

func TestTaskRoutesCheckTheWorkspace(t *testing.T) {
	e := newScopeEnv(t)
	for _, kind := range []string{"tasks", "labels"} {
		n := 0
		body := func() string { // label names are unique in a project
			n++
			return fmt.Sprintf(`{"title":"T%[1]d","name":"L%[1]d","status":"todo","priority":1}`, n)
		}
		right := "/v1/workspaces/" + e.a + "/projects/" + e.p + "/" + kind
		short := "/v1/projects/" + e.p + "/" + kind
		for _, path := range []string{right, short} {
			for _, user := range []string{"member", "colleague"} {
				e.expect(user, "GET", path, "", 200)
				e.expect(user, "POST", path, body(), 201)
			}
			e.expect("outsider", "GET", path, "", 403)
			e.expect("outsider", "POST", path, body(), 403)
		}
		// Upper case is the same ID.
		e.expect("member", "GET", "/v1/workspaces/"+strings.ToUpper(e.a)+"/projects/"+e.p+"/"+kind, "", 200)

		// Through another workspace, even for someone who is in both.
		for _, ws := range []string{e.b, "not-an-id"} {
			wrong := "/v1/workspaces/" + ws + "/projects/" + e.p + "/" + kind
			e.expect("both", "GET", wrong, "", 404)
			e.expect("both", "POST", wrong, body(), 404)
		}
		table := map[string]string{"tasks": "tasks", "labels": "task_labels"}[kind]
		e.count(kind+" created", "4", `SELECT count(*)::text FROM `+table+` WHERE project_id = $1`, e.p)
	}
}

func TestRemovedWorkspaceMemberLosesProjects(t *testing.T) {
	e := newScopeEnv(t)
	e.run(`UPDATE project_users SET role = 'holder' WHERE project_id = $1 AND user_id = $2`, e.p, e.users["member"])
	tsk, mod, label := e.newTask(e.p), e.newModule(e.p), e.newLabel(e.p)
	e.run(`INSERT INTO task_workers (task_id, user_id, weight) VALUES ($1, $2, 1), ($1, $3, 1)`, tsk, e.users["member"], e.users["both"])
	e.run(`INSERT INTO task_comments (task_id, author_id, content) VALUES ($1, $2, 'c')`, tsk, e.users["wsHolder"])

	inA := "/v1/workspaces/" + e.a
	inP := inA + "/projects/" + e.p
	reads := []string{inP + "/tasks", inP + "/labels", "/v1/tasks/" + tsk, "/v1/modules/" + mod, "/v1/projects/" + e.p + "/modules"}
	lists := map[string]string{ // path → text that shows the project's data
		inA + "/projects": e.p,
		inA + "/projects/overviews?projectIds=" + e.p: e.p,
		inA + "/labels?projectIds=" + e.p:             label,
		inA + "/my-tasks":                             tsk,
		inA + "/threads":                              tsk,
	}
	counts := []string{inA + "/my-tasks/count", inA + "/threads/count"}
	check := func(user string, in bool) {
		t.Helper()
		ok, open, n := 403, 404, `"count":0`
		if in {
			ok, open, n = 200, 200, `"count":1`
		}
		for _, path := range reads {
			e.expect(user, "GET", path, "", ok)
		}
		e.expect(user, "PATCH", "/v1/labels/"+label, `{"name":"L"}`, ok)
		e.expect(user, "GET", inP+"/links", "", open)
		for path, text := range lists {
			if body := e.expect(user, "GET", path, "", 200); strings.Contains(body, text) != in {
				t.Errorf("%s GET %s: shows the project = %v, want %v", user, path, !in, in)
			}
		}
		for _, path := range counts {
			if body := e.expect(user, "GET", path, "", 200); !strings.Contains(body, n) {
				t.Errorf("%s GET %s: got %s, want %s", user, path, body, n)
			}
		}
	}
	check("member", true)
	check("both", true)

	// "member" is removed through the API; "both" stands for a row left by an earlier removal.
	e.expect("colleague", "DELETE", inA+"/members/"+e.users["member"], "", 403)
	check("member", true)
	e.expect("wsHolder", "DELETE", inA+"/members/"+e.users["member"], "", 204)
	e.run(`DELETE FROM workspace_users WHERE workspace_id = $1 AND user_id = $2`, e.a, e.users["both"])
	for _, user := range []string{"member", "both"} {
		check(user, false)
		e.expect(user, "PATCH", inP, `{"name":"x"}`, 404)
		e.expect(user, "DELETE", inP, "", 404)
		e.expect("wsHolder", "PUT", "/v1/tasks/"+tsk+"/workers/"+e.users[user], `{"weight":1}`, 400)
	}

	// The project's members are the ones who can still open it.
	e.joinProject(e.p, "colleague", "member")
	body := e.expect("colleague", "GET", inP+"/members?includeAvailable=true", "", 200)
	for user, want := range map[string]bool{"colleague": true, "member": false, "both": false} {
		if strings.Contains(body, e.users[user]) != want {
			t.Errorf("members show %s = %v, want %v", user, !want, want)
		}
	}
	if body := e.expect("colleague", "GET", inA+"/projects/overviews?projectIds="+e.p, "", 200); !strings.Contains(body, `"memberCount":1`) {
		t.Errorf("overview counts removed members: %s", body)
	}
}

func TestTaskRefsStayInTheProject(t *testing.T) {
	e := newScopeEnv(t)
	outsider, colleague := e.users["outsider"], e.users["colleague"]
	mine := e.newTask(e.p)
	create, update := "/v1/projects/"+e.p+"/tasks", "/v1/tasks/"+mine
	body := func(field, id string) string {
		return fmt.Sprintf(`{"title":"T","priority":1,"status":"todo",%q:%q}`, field, id)
	}
	patch := func(field, id string) string { return fmt.Sprintf(`{%q:%q}`, field, id) }
	for _, p := range []string{e.sibling, e.foreign} {
		for field, id := range map[string]string{"moduleId": e.newModule(p), "parentId": e.newTask(p)} {
			e.expect("member", "POST", create, body(field, id), 400)
			e.expect("member", "PATCH", update, patch(field, id), 400)
		}
	}
	e.expect("member", "POST", create, body("faultHolderId", outsider), 400)
	e.expect("member", "PATCH", update, patch("faultHolderId", outsider), 400)
	e.count("untouched task", "1", `SELECT count(*)::text FROM tasks WHERE id = $1 AND module_id IS NULL AND parent_id IS NULL AND fault_holder_id IS NULL`, mine)
	e.count("tasks", "1", `SELECT count(*)::text FROM tasks WHERE project_id = $1`, e.p)

	for field, id := range map[string]string{"moduleId": e.newModule(e.p), "parentId": e.newTask(e.p), "faultHolderId": colleague} {
		e.expect("member", "POST", create, body(field, id), 201)
		e.expect("member", "PATCH", update, patch(field, id), 200)
	}

	// References from before the check can be sent back unchanged, and cleared.
	stray := e.newModule(e.sibling)
	e.run(`UPDATE tasks SET module_id = $2 WHERE id = $1`, mine, stray)
	e.expect("member", "PATCH", update, patch("moduleId", stray), 200)
	e.expect("member", "PATCH", update, `{"moduleId":null}`, 200)
}

func TestWorkspaceItemsStayInTheWorkspace(t *testing.T) {
	e := newScopeEnv(t)
	insert := map[string]string{
		"links": `INSERT INTO workspace_links (workspace_id, title, url, created_by_id) VALUES ($1, 'x', 'https://x', $2) RETURNING id`,
		"notes": `INSERT INTO workspace_notes (workspace_id, title, content, created_by_id) VALUES ($1, 'x', 'x', $2) RETURNING id`,
		"files": `INSERT INTO workspace_files (workspace_id, title, file_url, file_name, content_type, size_bytes, created_by_id) VALUES ($1, 'x', 'u', 'f', 't', 1, $2) RETURNING id`,
	}
	for kind, sql := range insert {
		theirs, ours := e.one(sql, e.b, e.users["outsider"]), e.one(sql, e.a, e.users["wsHolder"])
		base := "/v1/workspaces/" + e.a + "/" + kind + "/"
		if kind == "notes" {
			e.expect("member", "PATCH", base+theirs, `{"title":"y"}`, 404)
			e.count("their note", "x", `SELECT title FROM workspace_notes WHERE id = $1`, theirs)
			e.expect("member", "PATCH", base+ours, `{"title":"y"}`, 200)
		}
		e.expect("member", "DELETE", base+theirs, "", 404)
		e.expect("member", "DELETE", base+"nope", "", 404)
		e.count("their "+kind, "1", `SELECT count(*)::text FROM workspace_`+kind+` WHERE id = $1`, theirs)
		e.expect("member", "DELETE", base+ours, "", 204)
		e.count("our "+kind, "0", `SELECT count(*)::text FROM workspace_`+kind+` WHERE id = $1`, ours)
	}
}
