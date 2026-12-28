package project

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/alexcao194/kairso/internal/api/rest/middleware"
	"github.com/alexcao194/kairso/internal/config"
	"github.com/alexcao194/kairso/pkg/jwt"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Who may call each project endpoint, through the real routes. Needs a migrated database:
// KAIRSO_TEST_DATABASE_URL=postgres://… go test ./internal/features/project/
func TestProjectAuthorization(t *testing.T) {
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

	// colleague, wsAdmin and wsHolder are in the workspace but not in the project; outsider is in
	// neither, and owns workspace B.
	names := []string{"member", "projectAdmin", "projectHolder", "colleague", "wsAdmin", "wsHolder", "outsider"}
	tag := time.Now().Format("150405.000000")
	users, tokens, ids := map[string]string{}, map[string]string{}, []string{}
	tokenSvc := jwt.NewJWTService("test")
	for _, name := range names {
		id := one(`INSERT INTO users (name, alias, firebase_uid) VALUES ($1, $2, $2) RETURNING id`, name, name+tag)
		token, _, err := tokenSvc.GenerateToken(&config.AppConfig{AccessTokenDuration: time.Hour}, id)
		if err != nil {
			t.Fatal(err)
		}
		users[name], tokens[name], ids = id, token, append(ids, id)
	}
	workspace := func(name, owner string) string {
		return one(`INSERT INTO workspaces (name, created_by_id) VALUES ($1, $2) RETURNING id`, name+tag, users[owner])
	}
	a, b := workspace("A", "wsHolder"), workspace("B", "outsider")
	t.Cleanup(func() {
		run(`DELETE FROM workspaces WHERE id = ANY($1::uuid[])`, []string{a, b})
		run(`DELETE FROM entity_update_histories WHERE changed_by_id = ANY($1::uuid[])`, ids)
		run(`DELETE FROM users WHERE id = ANY($1::uuid[])`, ids)
	})
	join := func(ws, user, role string) {
		run(`INSERT INTO workspace_users (workspace_id, user_id, role) VALUES ($1, $2, $3::text::workspace_role)`, ws, users[user], role)
	}
	for _, name := range names[:4] {
		join(a, name, "member")
	}
	join(a, "wsAdmin", "admin")
	join(a, "wsHolder", "holder")
	join(b, "outsider", "holder")
	newProject := func(ws string) string {
		p := one(`INSERT INTO projects (workspace_id, name) VALUES ($1, 'P') RETURNING id`, ws)
		if ws == a {
			for user, role := range map[string]string{"member": "member", "projectAdmin": "admin", "projectHolder": "holder"} {
				run(`INSERT INTO project_users (project_id, user_id, role) VALUES ($1, $2, $3::text::project_role)`, p, users[user], role)
			}
		}
		return p
	}
	p, inB := newProject(a), newProject(b)
	run(`INSERT INTO project_users (project_id, user_id, role) VALUES ($1, $2, 'holder')`, inB, users["outsider"])

	mux := http.NewServeMux()
	NewHandler(NewService(NewRepository(pool))).RegisterRoutes(mux, middleware.NewAuthMiddleware(tokenSvc))
	call := func(user, method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+tokens[user])
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	expect := func(user, method, path, body string, want int) {
		t.Helper()
		if rec := call(user, method, path, body); rec.Code != want {
			t.Errorf("%s %s %s: got %d, want %d: %s", user, method, path, rec.Code, want, strings.TrimSpace(rec.Body.String()))
		}
	}

	// want gives the status for each user; anyone not listed must get 403, the outsider 404.
	inProject := []string{"member", "projectAdmin", "projectHolder"}
	editors := []string{"projectAdmin", "projectHolder", "wsAdmin", "wsHolder"}
	deleters := []string{"projectHolder", "wsAdmin", "wsHolder"}
	check := func(method string, path func() string, body string, ok int, allowed []string) {
		t.Helper()
		for _, user := range names {
			want := http.StatusForbidden
			if user == "outsider" {
				want = http.StatusNotFound
			}
			for _, name := range allowed {
				if name == user {
					want = ok
				}
			}
			expect(user, method, path(), body, want)
		}
	}
	fixed := func(path string) func() string { return func() string { return path } }

	const link, note, file = `{"title":"t","url":"https://x"}`, `{"title":"t","content":"c"}`, `{"title":"t","fileUrl":"u","fileName":"f"}`
	insert := map[string]string{
		"links": `INSERT INTO project_links (project_id, title, url, created_by_id) VALUES ($1, 't', 'u', $2) RETURNING id`,
		"notes": `INSERT INTO project_notes (project_id, title, content, created_by_id) VALUES ($1, 't', 'c', $2) RETURNING id`,
		"files": `INSERT INTO project_files (project_id, title, file_url, file_name, content_type, size_bytes, created_by_id) VALUES ($1, 't', 'u', 'f', '', 0, $2) RETURNING id`,
	}
	base := "/v1/workspaces/" + a + "/projects/" + p

	for _, root := range []string{base, "/v1/projects/" + p} {
		check("GET", fixed(root+"/history"), "", 200, inProject)
		check("PATCH", fixed(root), `{"name":"New"}`, 200, editors)
	}
	for _, root := range []string{"/v1/workspaces/" + a + "/projects/", "/v1/projects/"} {
		check("DELETE", func() string { return root + newProject(a) }, "", 204, deleters)
	}
	check("GET", fixed(base+"/members"), "", 200, inProject)
	check("GET", fixed(base+"/members?includeAvailable=true"), "", 200, inProject)
	for kind, body := range map[string]string{"links": link, "notes": note, "files": file} {
		check("GET", fixed(base+"/"+kind), "", 200, inProject)
		check("POST", fixed(base+"/"+kind), body, 201, inProject)
		item := func() string { return base + "/" + kind + "/" + one(insert[kind], p, users["member"]) }
		if kind != "files" {
			check("PATCH", item, body, 200, inProject)
		}
		check("DELETE", item, "", 204, inProject)
	}

	// A project reached through another workspace, or an item through another project, is not found
	// even by people who may use both.
	join(b, "projectHolder", "holder")
	other := newProject(a)
	wrong := "/v1/workspaces/" + b + "/projects/" + p
	expect("projectHolder", "PATCH", wrong, `{"name":"x"}`, 404)
	expect("projectHolder", "DELETE", wrong, "", 404)
	for _, kind := range []string{"history", "members", "links", "notes", "files"} {
		expect("projectHolder", "GET", wrong+"/"+kind, "", 404)
	}
	expect("wsHolder", "POST", wrong+"/members", `{"userId":"`+users["colleague"]+`","role":"member"}`, 404)
	expect("wsHolder", "PATCH", wrong+"/members/"+users["member"], `{"role":"admin"}`, 404)
	expect("wsHolder", "DELETE", wrong+"/members/"+users["member"], "", 404)
	for kind, body := range map[string]string{"links": link, "notes": note, "files": file} {
		foreign := one(insert[kind], inB, users["outsider"])
		sibling := one(insert[kind], other, users["member"])
		for _, id := range []string{foreign, sibling} {
			if kind != "files" {
				expect("member", "PATCH", base+"/"+kind+"/"+id, body, 404)
			}
			expect("member", "DELETE", base+"/"+kind+"/"+id, "", 404)
			if one(`SELECT count(*)::text FROM project_`+kind+` WHERE id = $1`, id) != "1" {
				t.Errorf("%s of another project was deleted", kind)
			}
		}
	}
	expect("member", "GET", "/v1/projects/not-an-id/history", "", 404)

	// Managing members still works for workspace admins who are not in the project.
	expect("wsAdmin", "POST", base+"/members", `{"userId":"`+users["colleague"]+`","role":"member"}`, 201)
	expect("wsAdmin", "PATCH", base+"/members/"+users["colleague"], `{"role":"admin"}`, 200)
	expect("wsAdmin", "DELETE", base+"/members/"+users["colleague"], "", 204)
	expect("projectHolder", "POST", base+"/members", `{"userId":"`+users["colleague"]+`","role":"member"}`, 403)
	expect("outsider", "DELETE", base+"/members/"+users["member"], "", 404)

	// Any member may create a project; nobody else.
	expect("member", "POST", "/v1/workspaces/"+a+"/projects", `{"name":"Mine"}`, 201)
	expect("outsider", "POST", "/v1/workspaces/"+a+"/projects", `{"name":"Theirs"}`, 403)

	// Overviews leave out what the caller cannot open and what is in another workspace.
	for user, want := range map[string]string{"member": p, "projectHolder": p, "colleague": "", "wsHolder": "", "outsider": ""} {
		rec := call(user, "GET", "/v1/workspaces/"+a+"/projects/overviews?projectIds="+p+","+inB, "")
		var resp ProjectOverviewsByIDsResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		got := []string{}
		for _, item := range resp.Items {
			got = append(got, item.Project.ID)
		}
		if strings.Join(got, ",") != want {
			t.Errorf("%s: overviews of %v, want %q", user, got, want)
		}
	}
}
