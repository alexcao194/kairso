package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
)

const (
	wsID   = "11111111-1111-4111-8111-111111111111"
	projID = "22222222-2222-4222-8222-222222222222"
	modID  = "33333333-3333-4333-8333-333333333333"
	hoang  = "44444444-4444-4444-8444-444444444444"
	an1    = "55555555-5555-4555-8555-555555555555"
	an2    = "66666666-6666-4666-8666-666666666666"
	taskID = "77777777-7777-4777-8777-777777777777"
)

// fakeAPI answers the reads the tools make and records the writes.
func fakeAPI(writes *[]string) http.Handler {
	mux := http.NewServeMux()
	reply := func(pattern, body string) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet {
				var b any
				_ = json.NewDecoder(r.Body).Decode(&b)
				raw, _ := json.Marshal(b)
				*writes = append(*writes, r.Method+" "+r.URL.Path+" "+string(raw))
			}
			fmt.Fprint(w, body)
		})
	}
	list := func(items string) string { return `{"items":[` + items + `],"page":1,"hasMore":false}` }
	reply("GET /v1/workspaces", list(`{"id":"`+wsID+`","name":"Công ty","alias":"cty"}`))
	reply("GET /v1/workspaces/{w}/projects", list(`{"id":"`+projID+`","name":"Kairso"}`))
	reply("GET /v1/workspaces/{w}/members", list(
		`{"userId":"`+hoang+`","userName":"Nguyễn Sỹ Hoàng","userAlias":"hoangns","status":"accepted"},`+
			`{"userId":"`+an1+`","userName":"Đỗ An","userAlias":"an1","status":"accepted"},`+
			`{"userId":"`+an2+`","userName":"Đỗ An","userAlias":"an2","status":"accepted"}`))
	reply("GET /v1/projects/{p}/modules", list(`{"id":"`+modID+`","name":"Thiết kế"}`))
	reply("GET /v1/projects/{p}/labels", list(``))
	reply("GET /v1/meeting-items/item-1", `{"meetingTitle":"Họp tuần","meetingDate":"2026-12-20","projectId":"`+projID+`","item":{"content":"Sửa trang chủ","note":"Gấp"}}`)
	reply("PUT /v1/meeting-items/item-1/tasks", `{}`)
	one := `{"id":"` + taskID + `","code":"#KAIRSO-12","projectId":"` + projID + `","title":"Việc","status":"todo","priority":2}`
	reply("POST /v1/projects/{p}/tasks", one)
	reply("GET /v1/tasks/{t}", one)
	reply("PUT /v1/tasks/{t}/workers/{u}", `{}`)
	mux.HandleFunc("GET /v1/projects/{p}/tasks", func(w http.ResponseWriter, r *http.Request) {
		var rows []string
		for i := range 100 {
			rows = append(rows, fmt.Sprintf(`{"id":"%s","code":"#KAIRSO-%d","projectId":"%s","moduleId":"%s","title":"Sửa lỗi màn hình báo cáo số %d","description":"%s","status":"in_progress","priority":2,"estimation":4,"endDate":"2026-12-31T16:59:59Z","labels":[{"name":"Lỗi"}],"workers":[{"user":{"id":"%s","name":"Nguyễn Sỹ Hoàng","alias":"hoangns"}}]}`,
				taskID, i+1, projID, modID, i+1, strings.Repeat("dài ", 200), hoang))
		}
		fmt.Fprint(w, `{"items":[`+strings.Join(rows, ",")+`],"page":1,"hasMore":false,"stats":{"totalCount":100,"totalEstimation":400}}`)
	})
	return mux
}

func run(t *testing.T, name string, a args) (string, bool, []string) {
	t.Helper()
	var writes []string
	h := NewHandler(fakeAPI(&writes), nil)
	i := slices.IndexFunc(h.tools, func(x tool) bool { return x.name == name })
	if i < 0 {
		t.Fatalf("no tool %s", name)
	}
	raw, _ := json.Marshal(a)
	res := h.call(context.Background(), h.tools[i], raw)
	return res["content"].([]map[string]any)[0]["text"].(string), res["isError"].(bool), writes
}

func TestTaskDate(t *testing.T) {
	for _, c := range []struct {
		in   string
		end  bool
		want any
	}{
		{"2026-12-31", true, "2026-12-31T23:59:59+07:00"},
		{"2026-12-31", false, "2026-12-31T00:00:00+07:00"},
		{"2026-12-31T10:00:00Z", true, "2026-12-31T10:00:00Z"},
		{"", true, nil},
	} {
		if got, err := taskDate(c.in, c.end); err != nil || got != c.want {
			t.Errorf("taskDate(%q, %t) = %v, %v; want %v", c.in, c.end, got, err, c.want)
		}
	}
}

func TestSearchTasksIsSmall(t *testing.T) {
	out, failed, _ := run(t, "search_tasks", args{"projectId": "kairso", "module": "thiet ke", "worker": "hoangns", "limit": 100})
	if failed {
		t.Fatal(out)
	}
	if n := len([]rune(out)); n >= 15000 {
		t.Errorf("100 tasks take %d characters, want under 15000", n)
	}
	if strings.Contains(out, "dài") {
		t.Error("descriptions must not be listed by default")
	}
	want := taskID + "\tKAIRSO-1\tSửa lỗi màn hình báo cáo số 1\tin_progress\t2\t4\tThiết kế\tLỗi\tNguyễn Sỹ Hoàng\t2026-12-31"
	if !strings.Contains(out, want) {
		t.Errorf("missing row %q in %s", want, out[:400])
	}
}

func TestCreateTaskFromMeetingItem(t *testing.T) {
	out, failed, writes := run(t, "create_task", args{"title": "Việc", "meetingItemId": "item-1", "assignees": []string{"hoangns"}, "module": "Thiết kế"})
	if failed {
		t.Fatal(out)
	}
	if len(writes) != 3 {
		t.Fatalf("want create, assign, link; got %q", writes)
	}
	for _, s := range []string{`Sửa trang chủ\n\nGhi chú: Gấp\n\nTheo biên bản họp: Họp tuần (2026-12-20)`, modID} {
		if !strings.Contains(writes[0], s) {
			t.Errorf("task body lacks %q: %s", s, writes[0])
		}
	}
	if !strings.HasPrefix(writes[1], "PUT /v1/tasks/"+taskID+"/workers/"+hoang) || writes[2] != `PUT /v1/meeting-items/item-1/tasks {"add":["`+taskID+`"]}` {
		t.Errorf("got %q", writes[1:])
	}
}

func TestWrongNamesChangeNothing(t *testing.T) {
	for _, c := range []struct {
		assignee, want string
	}{
		{"Đỗ An", "more than one member matches"},
		{"hoang", "Nguyễn Sỹ Hoàng @hoangns"}, // part of a name is not enough to assign
		{"zzz", "no member matches"},
	} {
		out, failed, writes := run(t, "create_tasks", args{"projectId": projID, "tasks": []any{
			map[string]any{"title": "a"}, map[string]any{"title": "b", "assignees": []string{c.assignee}},
		}})
		if !failed || !strings.Contains(out, c.want) || !strings.Contains(out, "tasks[1]") {
			t.Errorf("%s: %s", c.assignee, out)
		}
		if len(writes) > 0 {
			t.Errorf("%s: wrote %q", c.assignee, writes)
		}
	}
}

func TestRankOf(t *testing.T) {
	for _, c := range []struct {
		q, title string
		want     int
	}{
		{"hop tuan", "Họp tuần", 0}, {"tuần", "Họp tuần", 1}, {"tuần họp", "Họp giao ban tuần", 2}, {"quý", "Họp tuần", 3},
	} {
		if got := rankOf(c.q, c.title); got != c.want {
			t.Errorf("rankOf(%q, %q) = %d, want %d", c.q, c.title, got, c.want)
		}
	}
}

func TestLayoutAnswerIsSmall(t *testing.T) {
	l := newLayoutChange(json.RawMessage(`{"updatedAt":"2026-12-25T00:00:00Z"}`), wsID)
	var items []map[string]any
	for range 200 {
		items = append(items, map[string]any{"id": newItemID(), "type": "table_round", "label": "Bàn họp lớn"})
	}
	l.add(items)
	raw, _ := json.Marshal(l)
	if n := len([]rune(string(raw))); n >= 500 {
		t.Errorf("answer takes %d characters, want under 500", n)
	}
	if l.AddedCount != 200 || len(l.Added) == 0 {
		t.Errorf("added %d of %d", len(l.Added), l.AddedCount)
	}
}

func TestPointsRoundTrip(t *testing.T) {
	it := map[string]any{"points": []any{
		map[string]any{"x": 100.0, "y": 100.0}, map[string]any{"x": 500.0, "y": 100.0}, map[string]any{"x": 500.0, "y": 300.0},
	}}
	if err := framePoints(it); err != nil {
		t.Fatal(err)
	}
	if it["x"] != 300.0 || it["y"] != 200.0 || it["w"] != 400.0 || it["h"] != 200.0 {
		t.Errorf("box is %v", it)
	}
	scalePoints(it, map[string]any{"w": 800.0})
	pts, _ := corners(it["points"])
	if pts[0] != [2]float64{-400, -100} || pts[2] != [2]float64{400, 100} {
		t.Errorf("points are %v", pts)
	}
	if framePoints(map[string]any{"points": []any{map[string]any{"x": 1.0}}}) == nil {
		t.Error("a corner without y must be refused")
	}
}
