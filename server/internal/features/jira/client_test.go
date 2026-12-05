package jira

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakeJira serves the endpoints the client uses, like Jira Cloud: token-paged search, the sprint
// and story point custom fields, an issue with more comments than search returns.
func fakeJira(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	auth := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if u, p, ok := r.BasicAuth(); !ok || u != "me@acme.vn" || p != "tok" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			h(w, r)
		}
	}
	mux.HandleFunc("GET /rest/api/2/myself", auth(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"accountId":"acc-me","displayName":"Me"}`)
	}))
	mux.HandleFunc("GET /rest/api/2/field", auth(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `[
			{"id":"customfield_10020","name":"Sprint","custom":true,"schema":{"type":"array","custom":"com.pyxis.greenhopper.jira:gh-sprint"}},
			{"id":"customfield_10016","name":"Story point estimate","custom":true,"schema":{"type":"number"}},
			{"id":"customfield_10015","name":"Start date","custom":true,"schema":{"type":"date"}}
		]`)
	}))
	mux.HandleFunc("POST /rest/api/2/search/approximate-count", auth(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"count":2}`)
	}))
	mux.HandleFunc("POST /rest/api/2/search/jql", auth(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			NextPageToken string   `json:"nextPageToken"`
			Fields        []string `json:"fields"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if !strings.Contains(strings.Join(body.Fields, ","), "customfield_10020") {
			t.Errorf("fields miss the sprint field: %v", body.Fields)
		}
		if body.NextPageToken == "" {
			_, _ = io.WriteString(w, `{"isLast":false,"nextPageToken":"p2","issues":[{"id":"1","key":"SHOP-1","fields":{
				"summary":"Epic","issuetype":{"name":"Epic"},"status":{"name":"To Do","statusCategory":{"key":"new"}}}}]}`)
			return
		}
		_, _ = io.WriteString(w, `{"isLast":true,"issues":[{"id":"2","key":"SHOP-2","fields":{
			"summary":"Story","description":"Hi [~accountid:acc-lan], see !a.png!",
			"issuetype":{"name":"Story"},"status":{"name":"In Progress","statusCategory":{"key":"indeterminate"}},
			"priority":{"name":"High"},"assignee":{"accountId":"acc-lan","displayName":"Lan","emailAddress":"lan@acme.vn"},
			"labels":["web"],"created":"2026-11-03T09:15:00.000+0700","duedate":"2026-11-10",
			"parent":{"id":"1","key":"SHOP-1","fields":{"issuetype":{"name":"Epic"}}},
			"customfield_10020":[{"name":"Sprint 1","state":"active","startDate":"2026-11-01T02:00:00.000Z","endDate":"2026-11-14T02:00:00.000Z"}],
			"customfield_10016":3,
			"comment":{"total":2,"comments":[{"author":{"accountId":"acc-lan","displayName":"Lan"},"body":"*first*","created":"2026-11-03T10:00:00.000+0700"}]},
			"attachment":[{"filename":"a.png","content":"SERVER/files/a.png","mimeType":"image/png","size":3}]
		}}]}`)
	}))
	mux.HandleFunc("GET /rest/api/2/issue/SHOP-2/comment", auth(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("startAt") != "1" {
			t.Errorf("comment page startAt = %s", r.URL.Query().Get("startAt"))
		}
		_, _ = io.WriteString(w, `{"total":2,"comments":[{"author":{"accountId":"acc-me","displayName":"Me"},"body":"second","created":"2026-11-04T10:00:00.000+0700"}]}`)
	}))
	mux.HandleFunc("GET /files/a.png", auth(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "png")
	}))
	return httptest.NewServer(mux)
}

func TestClientSearch(t *testing.T) {
	srv := fakeJira(t)
	defer srv.Close()
	c, err := newClient(Credentials{BaseURL: srv.URL, Email: "me@acme.vn", Token: "tok"}, true)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if name, err := c.Check(ctx); err != nil || name != "Me" {
		t.Fatalf("Check = %q, %v", name, err)
	}
	var pages int
	issues, err := c.Search(ctx, "project = SHOP", func(read, total int) { pages++ })
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 2 || pages != 2 {
		t.Fatalf("got %d issues in %d pages", len(issues), pages)
	}
	story := issues[1]
	if story.EpicKey != "SHOP-1" || story.ParentKey != "" {
		t.Errorf("epic %q parent %q", story.EpicKey, story.ParentKey)
	}
	if len(story.Sprints) != 1 || story.Sprints[0].State != "active" || story.StoryPoints != 3 {
		t.Errorf("sprints %+v points %v", story.Sprints, story.StoryPoints)
	}
	if story.Assignee == nil || story.Assignee.Email != "lan@acme.vn" {
		t.Errorf("assignee %+v", story.Assignee)
	}
	if len(story.Comments) != 2 || story.Comments[0].Body != "**first**" || story.Comments[1].Author.Name != "Me" {
		t.Errorf("comments %+v", story.Comments)
	}
	if !strings.Contains(story.Description, "@Lan") || !strings.Contains(story.Description, "jira-attachment:a.png") {
		t.Errorf("description %q", story.Description)
	}
	if story.Due == nil || story.Due.Format("2006-01-02") != "2026-11-10" {
		t.Errorf("due %v", story.Due)
	}

	body, _, _, err := c.Download(ctx, strings.Replace(story.Attachments[0].URL, "SERVER", srv.URL, 1))
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(body)
	body.Close()
	if string(data) != "png" {
		t.Errorf("download = %q", data)
	}
}

func TestClientErrors(t *testing.T) {
	srv := fakeJira(t)
	defer srv.Close()
	c, _ := newClient(Credentials{BaseURL: srv.URL, Email: "me@acme.vn", Token: "wrong"}, true)
	if _, err := c.Check(context.Background()); err == nil || !strings.Contains(err.Error(), "API token") {
		t.Errorf("bad token: %v", err)
	}
	// Without allowPrivate, a loopback Jira is refused before connecting.
	c, _ = newClient(Credentials{BaseURL: srv.URL, Email: "me@acme.vn", Token: "tok"}, false)
	if _, err := c.Check(context.Background()); err != errBlockedAddress {
		t.Errorf("private address: %v", err)
	}
}
