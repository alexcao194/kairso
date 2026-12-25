package mcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ---- searching ----

var taskSearchProps = map[string]any{
	"projectId":    sProp("Project ID"),
	"q":            sProp("Text to search in title, description or code"),
	"status":       enumProp("Only this status", statuses...),
	"statuses":     arrProp("Any of these statuses", enumProp("", statuses...)),
	"module":       sProp("Only this module (name or ID)"),
	"worker":       sProp("Only tasks of this member (alias, name or ID; me = yourself)"),
	"label":        sProp("Only tasks with this label (name or ID)"),
	"dueFrom":      sProp("Due on or after, YYYY-MM-DD"),
	"dueTo":        sProp("Due on or before, YYYY-MM-DD"),
	"updatedSince": sProp("Changed on or after, YYYY-MM-DD"),
	"sort":         enumProp("Default: by status, then due date", "endDate", "updatedAt", "createdAt"),
	"order":        enumProp("Default asc", "asc", "desc"),
	"archived":     bProp("true to list archived tasks instead"),
	"summary":      bProp("true for totals only: count, totalEstimation, byModule, byWorker"),
}

// first returns the first of the given arguments that is set. Later names are old spellings.
func (a args) first(keys ...string) string {
	for _, k := range keys {
		if v := a.str(k); v != "" {
			return v
		}
	}
	return ""
}

func searchTasks(c *caller, a args) (any, error) {
	pid, err := a.need("projectId")
	if err != nil {
		return nil, err
	}
	pr, err := c.project(pid, "", true)
	if err != nil {
		return nil, err
	}
	q := url.Values{}
	for _, k := range []string{"q", "status"} {
		if v := a.str(k); v != "" {
			q.Set(k, v)
		}
	}
	if l := a.strs("statuses"); len(l) > 0 {
		q.Set("statuses", strings.Join(l, ","))
	}
	if v := a.first("module", "moduleId"); v != "" {
		list, err := c.modules(pr)
		if err != nil {
			return nil, err
		}
		m, err := pick("module", v, list, true)
		if err != nil {
			return nil, err
		}
		q.Set("moduleId", m.ID)
	}
	if v := a.first("worker", "workerId"); v != "" {
		id, err := c.user(v, pr.Parent, true)
		if err != nil {
			return nil, err
		}
		q.Set("workerId", id)
	}
	if v := a.str("label"); v != "" {
		list, err := c.labels(pr.ID)
		if err != nil {
			return nil, err
		}
		l, err := pick("label", v, list, true)
		if err != nil {
			return nil, err
		}
		q.Set("labelId", l.ID)
	}
	for k, param := range map[string]string{"dueFrom": "endDateFrom", "dueTo": "endDateTo", "updatedSince": "updatedSince"} {
		d, err := taskDate(a.str(k), k == "dueTo")
		if err != nil {
			return nil, err
		}
		if s, ok := d.(string); ok {
			q.Set(param, s)
		}
	}
	if b, ok := a["archived"].(bool); ok {
		q.Set("archived", strconv.FormatBool(b))
	}
	if order := a.str("order"); a.str("sort") != "" {
		if order == "" {
			order = "asc"
		}
		q.Set("sort", a.str("sort")+":"+order)
	} else if order != "" {
		return nil, errors.New("order needs sort")
	}
	path := "/v1/projects/" + p(pr.ID) + "/tasks"
	if s, _ := a["summary"].(bool); s {
		return summarize(c, pr, path, q)
	}
	return taskTable(c, a, path, a.pageQuery(q, 50))
}

type groupTotal struct {
	Module     string `json:"module,omitempty"`
	Worker     string `json:"worker,omitempty"`
	Count      int    `json:"count"`
	Estimation int    `json:"estimation"`
}

func summarize(c *caller, pr named, path string, q url.Values) (any, error) {
	tasks, err := all[apiTask](c, path, q)
	if err != nil {
		return nil, err
	}
	modules, err := moduleNames(c, pr.ID)
	if err != nil {
		return nil, err
	}
	byModule, byWorker := map[string]*groupTotal{}, map[string]*groupTotal{}
	add := func(m map[string]*groupTotal, key string, g groupTotal, est int) {
		if m[key] == nil {
			m[key] = &g
		}
		m[key].Count++
		m[key].Estimation += est
	}
	total := 0
	for _, t := range tasks {
		total += t.Estimation
		name := modules[t.ModuleID]
		if name == "" {
			name = "(no module)"
		}
		add(byModule, t.ModuleID, groupTotal{Module: name}, t.Estimation)
		if len(t.Workers) == 0 {
			add(byWorker, "", groupTotal{Worker: "(unassigned)"}, t.Estimation)
		}
		for _, w := range t.Workers {
			add(byWorker, w.User.ID, groupTotal{Worker: w.User.Name}, t.Estimation)
		}
	}
	sorted := func(m map[string]*groupTotal) []groupTotal {
		out := make([]groupTotal, 0, len(m))
		for _, g := range m {
			out = append(out, *g)
		}
		slices.SortFunc(out, func(x, y groupTotal) int {
			if x.Count != y.Count {
				return y.Count - x.Count
			}
			return strings.Compare(x.Module+x.Worker, y.Module+y.Worker)
		})
		return out
	}
	return map[string]any{"count": len(tasks), "totalEstimation": total, "byModule": sorted(byModule), "byWorker": sorted(byWorker)}, nil
}

// ---- creating ----

func newTaskProps(extra map[string]any) map[string]any {
	return merge(map[string]any{
		"projectId":     sProp("Project ID; may be left out with meetingItemId, for the meeting's project"),
		"title":         sProp("Task title"),
		"description":   sProp("Markdown description; left out with meetingItemId, it is written from the item"),
		"status":        enumProp("Initial status, default todo", statuses...),
		"priority":      iProp("1 (low) .. 4 (urgent), default 2"),
		"module":        sProp("Module (name or ID)"),
		"parentId":      sProp("Parent task (ID or code), to create a subtask"),
		"startDate":     sProp("YYYY-MM-DD"),
		"endDate":       sProp("Deadline, YYYY-MM-DD (end of that day)"),
		"estimation":    iProp("Estimate in hours (see estimate_reference)"),
		"assignees":     arrProp("Members to assign: alias, name or ID", map[string]any{"type": "string"}),
		"labels":        arrProp("Names of existing labels of the project", map[string]any{"type": "string"}),
		"meetingItemId": sProp("Meeting item (get_meeting) this task is for; the new task is linked to it"),
	}, extra)
}

type meetingItemDoc struct {
	MeetingTitle string `json:"meetingTitle"`
	MeetingDate  string `json:"meetingDate"`
	ProjectID    string `json:"projectId"`
	Item         struct {
		Content string `json:"content"`
		Note    string `json:"note"`
	} `json:"item"`
}

// describe writes a task description from a meeting item.
func (m meetingItemDoc) describe() string {
	parts := []string{m.Item.Content}
	if m.Item.Note != "" {
		parts = append(parts, "Ghi chú: "+m.Item.Note)
	}
	return strings.Join(append(parts, fmt.Sprintf("Theo biên bản họp: %s (%s)", m.MeetingTitle, m.MeetingDate)), "\n\n")
}

// newTask is a task ready to be created: every name in it has been looked up.
type newTask struct {
	project         named
	body            map[string]any
	workers, labels []string
	itemID          string
}

func prepareTask(c *caller, a args) (newTask, error) {
	var t newTask
	title, err := a.need("title")
	if err != nil {
		return t, err
	}
	t.body = map[string]any{"title": title, "status": "todo", "priority": 2}
	if v := a.str("status"); v != "" {
		if !slices.Contains(statuses, v) {
			return t, fmt.Errorf("unknown status %q, use: %s", v, strings.Join(statuses, ", "))
		}
		t.body["status"] = v
	}
	if v := a.str("description"); v != "" {
		t.body["description"] = v
	}
	ref := a.str("projectId")
	if t.itemID = a.str("meetingItemId"); t.itemID != "" {
		item, err := get[meetingItemDoc](c, "/v1/meeting-items/"+p(t.itemID), nil)
		if err != nil {
			return t, fmt.Errorf("meetingItemId: %w", err)
		}
		if ref == "" {
			ref = item.ProjectID
		}
		if t.body["description"] == nil {
			t.body["description"] = item.describe()
		}
	}
	if ref == "" {
		return t, errors.New(`missing required argument "projectId"`)
	}
	if t.project, err = c.project(ref, "", false); err != nil {
		return t, err
	}
	if v := a.first("module", "moduleId"); v != "" {
		list, err := c.modules(t.project)
		if err != nil {
			return t, err
		}
		m, err := pick("module", v, list, false)
		if err != nil {
			return t, err
		}
		t.body["moduleId"] = m.ID
	}
	if v := a.str("parentId"); v != "" {
		if t.body["parentId"], err = c.taskID(v); err != nil {
			return t, err
		}
	}
	for _, k := range []string{"priority", "estimation"} {
		if n, ok := a.num(k); ok {
			t.body[k] = n
		}
	}
	for _, k := range []string{"startDate", "endDate"} {
		d, err := taskDate(a.str(k), k == "endDate")
		if err != nil {
			return t, err
		}
		if d != nil {
			t.body[k] = d
		}
	}
	for _, v := range append(a.strs("assignees"), a.strs("assigneeIds")...) {
		id, err := c.user(v, t.project.Parent, false)
		if err != nil {
			return t, err
		}
		t.workers = append(t.workers, id)
	}
	if names := a.strs("labels"); len(names) > 0 {
		list, err := c.labels(t.project.ID)
		if err != nil {
			return t, err
		}
		for _, v := range names {
			l, err := pick("label", v, list, false)
			if err != nil {
				return t, fmt.Errorf("%w (create_label makes a new one)", err)
			}
			t.labels = append(t.labels, l.ID)
		}
	}
	return t, nil
}

// create makes the task, then assigns, labels and links it. The task exists once it returns no
// error; problems are the steps after that which failed.
func (t newTask) create(c *caller) (made apiTask, problems []string, err error) {
	raw, err := c.do(http.MethodPost, "/v1/projects/"+p(t.project.ID)+"/tasks", nil, t.body)
	if err != nil {
		return made, nil, err
	}
	if err := json.Unmarshal(raw, &made); err != nil {
		return made, nil, err
	}
	step := func(what string, err error) {
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", what, err))
		}
	}
	base := "/v1/tasks/" + p(made.ID)
	for _, id := range t.workers {
		step("assign "+id, c.put(base+"/workers/"+p(id), map[string]any{"weight": 1}))
	}
	for _, id := range t.labels {
		step("label "+id, c.put(base+"/labels/"+p(id), nil))
	}
	if t.itemID != "" {
		step("link to meeting item", c.put("/v1/meeting-items/"+p(t.itemID)+"/tasks", map[string]any{"add": []string{made.ID}}))
	}
	return made, problems, nil
}

func createTask(c *caller, a args) (any, error) {
	t, err := prepareTask(c, a)
	if err != nil {
		return nil, err
	}
	made, problems, err := t.create(c)
	if err != nil {
		return nil, err
	}
	if full, err := get[apiTask](c, "/v1/tasks/"+p(made.ID), nil); err == nil {
		made = full
	}
	return briefTask(c, made, problems)
}

func briefTask(c *caller, t apiTask, problems []string) (any, error) {
	modules := map[string]string{}
	if t.ModuleID != "" {
		var err error
		if modules, err = moduleNames(c, t.ProjectID); err != nil {
			return nil, err
		}
	}
	out := t.brief(modules)
	if len(problems) > 0 {
		out["problems"] = problems
	}
	return out, nil
}

type createdTask struct {
	Code  string `json:"code"`
	ID    string `json:"id"`
	Title string `json:"title"`
}

const maxNewTasks = 50

func createTasks(c *caller, a args) (any, error) {
	list, _ := a["tasks"].([]any)
	if len(list) == 0 || len(list) > maxNewTasks {
		return nil, fmt.Errorf("tasks must hold 1 to %d tasks", maxNewTasks)
	}
	ready := make([]newTask, 0, len(list))
	var wrong []string
	for i, x := range list {
		m, ok := x.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("tasks[%d] must be an object", i)
		}
		item := args(m)
		if item.str("projectId") == "" && a.str("projectId") != "" {
			item["projectId"] = a.str("projectId")
		}
		t, err := prepareTask(c, item)
		if err != nil {
			wrong = append(wrong, fmt.Sprintf("tasks[%d]: %v", i, err))
			continue
		}
		ready = append(ready, t)
	}
	if len(wrong) > 0 {
		return nil, errors.New("nothing was created. " + strings.Join(wrong, "\n"))
	}
	created, problems := []createdTask{}, []string{}
	for i, t := range ready {
		made, notes, err := t.create(c)
		if err != nil {
			problems = append(problems, fmt.Sprintf("tasks[%d] was not created: %v", i, err))
			continue
		}
		code := strings.TrimPrefix(made.Code, "#")
		created = append(created, createdTask{Code: code, ID: made.ID, Title: made.Title})
		for _, n := range notes {
			problems = append(problems, code+": "+n)
		}
	}
	if len(problems) > 0 {
		return map[string]any{"created": created, "problems": problems}, nil
	}
	return created, nil
}

func linkMeetingItem(c *caller, a args) (any, error) {
	id, err := a.need("meetingItemId")
	if err != nil {
		return nil, err
	}
	key := "add"
	if b, _ := a["remove"].(bool); b {
		key = "remove"
	}
	raw, err := c.do(http.MethodPut, "/v1/meeting-items/"+p(id)+"/tasks", nil, map[string]any{key: a.strs("taskIds")})
	if err != nil {
		return nil, err
	}
	var out struct {
		MeetingID string `json:"meetingId"`
		Item      struct {
			Tasks []struct {
				Code string `json:"code"`
			} `json:"tasks"`
		} `json:"item"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	codes := []string{}
	for _, t := range out.Item.Tasks {
		codes = append(codes, strings.TrimPrefix(t.Code, "#"))
	}
	return map[string]any{"meetingId": out.MeetingID, "meetingItemId": id, "tasks": codes}, nil
}

// ---- estimating ----

type estimateRow struct {
	Code       string   `json:"code"`
	Title      string   `json:"title"`
	Module     string   `json:"module,omitempty"`
	Estimation int      `json:"estimation"`
	ActualDays *float64 `json:"actualDays"`
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

// actualDays is the time from the start date (or creation) to the first completion.
func (t apiTask) actualDays() *float64 {
	if t.FirstDone == nil {
		return nil
	}
	from := t.CreatedAt
	if t.StartDate != nil {
		from = *t.StartDate
	}
	d := round1(max(0, t.FirstDone.Sub(from).Hours()/24))
	return &d
}

// averages of the estimated tasks given: hours estimated, and days taken where known.
func averages(tasks []apiTask) map[string]any {
	var hours, days float64
	timed := 0
	for _, t := range tasks {
		hours += float64(t.Estimation)
		if d := t.actualDays(); d != nil {
			days += *d
			timed++
		}
	}
	out := map[string]any{"doneTasks": len(tasks), "averageEstimation": nil, "averageActualDays": nil}
	if len(tasks) > 0 {
		out["averageEstimation"] = round1(hours / float64(len(tasks)))
	}
	if timed > 0 {
		out["averageActualDays"] = round1(days / float64(timed))
	}
	return out
}

func estimateReference(c *caller, a args) (any, error) {
	ref, err := a.need("projectId")
	if err != nil {
		return nil, err
	}
	pr, err := c.project(ref, "", true)
	if err != nil {
		return nil, err
	}
	done, err := all[apiTask](c, "/v1/projects/"+p(pr.ID)+"/tasks", url.Values{"statuses": {"done"}, "sort": {"updatedAt:desc"}})
	if err != nil {
		return nil, err
	}
	done = slices.DeleteFunc(done, func(t apiTask) bool { return t.Estimation <= 0 })
	names, err := moduleNames(c, pr.ID)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"project": averages(done)}
	if v := a.str("module"); v != "" {
		list, err := c.modules(pr)
		if err != nil {
			return nil, err
		}
		m, err := pick("module", v, list, true)
		if err != nil {
			return nil, err
		}
		done = slices.DeleteFunc(done, func(t apiTask) bool { return t.ModuleID != m.ID })
		avg := averages(done)
		avg["name"] = m.Name
		out["module"] = avg
	}
	if v := a.str("q"); v != "" {
		done = mostSimilar(v, done)
	}
	limit := 5
	if n, ok := a.num("limit"); ok && n > 0 {
		limit = min(n, 50)
	}
	rows := []estimateRow{}
	for _, t := range done[:min(limit, len(done))] {
		rows = append(rows, estimateRow{strings.TrimPrefix(t.Code, "#"), t.Title, names[t.ModuleID], t.Estimation, t.actualDays()})
	}
	out["similar"] = rows
	return out, nil
}

// mostSimilar keeps the tasks sharing words with q, those sharing the rarest ones first.
func mostSimilar(q string, tasks []apiTask) []apiTask {
	seen := map[string]int{}
	titles := make([][]string, len(tasks))
	for i, t := range tasks {
		titles[i] = words(t.Title)
		slices.Sort(titles[i])
		titles[i] = slices.Compact(titles[i])
		for _, w := range titles[i] {
			seen[w]++
		}
	}
	want := words(q)
	type scored struct {
		t     apiTask
		score float64
	}
	var hits []scored
	for i, t := range tasks {
		s := 0.0
		for _, w := range titles[i] {
			if slices.Contains(want, w) {
				s += math.Log(1 + float64(len(tasks))/float64(seen[w]))
			}
		}
		if s > 0 {
			hits = append(hits, scored{t, s / math.Sqrt(float64(len(titles[i])))})
		}
	}
	slices.SortStableFunc(hits, func(x, y scored) int {
		switch {
		case x.score > y.score:
			return -1
		case x.score < y.score:
			return 1
		}
		return 0
	})
	out := make([]apiTask, len(hits))
	for i, h := range hits {
		out[i] = h.t
	}
	return out
}

// ---- finding ----

var findTypes = []string{"task", "meeting", "project", "member"}

type found struct {
	Type      string `json:"type"`
	ID        string `json:"id"`
	Title     string `json:"title"`
	Code      string `json:"code,omitempty"`
	Alias     string `json:"alias,omitempty"`
	Date      string `json:"date,omitempty"`
	ProjectID string `json:"projectId,omitempty"`
	rank      int
	at        time.Time
}

// rankOf tells how well a title answers q: 0 the same, 1 contains it, 2 has every word, 3 matched
// elsewhere (description, meeting items).
func rankOf(q string, titles ...string) int {
	best, want := 3, strings.TrimLeft(fold(q), "@#")
	for _, t := range titles {
		if t == "" {
			continue
		}
		f := strings.TrimLeft(fold(t), "#")
		have, every := words(t), true
		for _, w := range words(q) {
			if !slices.ContainsFunc(have, func(h string) bool { return strings.HasPrefix(h, w) }) {
				every = false
			}
		}
		switch {
		case f == want:
			return 0
		case strings.Contains(f, want):
			best = min(best, 1)
		case every:
			best = min(best, 2)
		}
	}
	return best
}

func find(c *caller, a args) (any, error) {
	q, err := a.need("q")
	if err != nil {
		return nil, err
	}
	if len(words(q)) == 0 {
		return nil, errors.New("q needs a letter or a digit")
	}
	types := a.strs("types")
	for _, t := range types {
		if !slices.Contains(findTypes, t) {
			return nil, fmt.Errorf("unknown type %q, use: %s", t, strings.Join(findTypes, ", "))
		}
	}
	if len(types) == 0 {
		types = findTypes
	}
	limit := 20
	if n, ok := a.num("limit"); ok && n > 0 {
		limit = min(n, 100)
	}
	spaces, err := c.workspaces()
	if err != nil {
		return nil, err
	}
	if v := a.str("workspaceId"); v != "" {
		w, err := pick("workspace", v, spaces, true)
		if err != nil {
			return nil, err
		}
		spaces = []named{w}
	}
	hits, err := findIn(c, spaces, types, q, q, limit)
	if err != nil {
		return nil, err
	}
	if len(hits) == 0 {
		// The words may be apart in the title: search the longest one, keep titles with them all.
		longest := slices.MaxFunc(words(q), func(x, y string) int { return len(x) - len(y) })
		if hits, err = findIn(c, spaces, types, longest, q, 100); err != nil {
			return nil, err
		}
		hits = slices.DeleteFunc(hits, func(f found) bool { return f.rank > 2 })
	}
	slices.SortStableFunc(hits, func(x, y found) int {
		if x.rank != y.rank {
			return x.rank - y.rank
		}
		return y.at.Compare(x.at)
	})
	return map[string]any{"items": hits[:min(limit, len(hits))]}, nil
}

// findIn asks the API for query and ranks what comes back against q.
func findIn(c *caller, spaces []named, types []string, query, q string, limit int) ([]found, error) {
	hits := []found{}
	params := url.Values{"q": {query}, "limit": {strconv.Itoa(limit)}}
	for _, w := range spaces {
		projects, err := c.projects(w.ID)
		if err != nil {
			return nil, err
		}
		if slices.Contains(types, "project") {
			for _, pr := range projects {
				if r := rankOf(q, pr.Name); r < 3 {
					hits = append(hits, found{Type: "project", ID: pr.ID, Title: pr.Name, rank: r})
				}
			}
		}
		if slices.Contains(types, "member") {
			members, err := c.members(w.ID)
			if err != nil {
				return nil, err
			}
			for _, m := range members {
				if r := rankOf(q, m.Name, m.Alias); r < 3 && !slices.ContainsFunc(hits, func(f found) bool { return f.ID == m.ID }) {
					hits = append(hits, found{Type: "member", ID: m.ID, Title: m.Name, Alias: m.Alias, rank: r})
				}
			}
		}
		if slices.Contains(types, "meeting") {
			scoped := url.Values{"q": params["q"], "limit": params["limit"], "scope": {"all"}}
			env, err := get[page[apiMeeting]](c, "/v1/workspaces/"+p(w.ID)+"/meetings", scoped)
			if err != nil {
				return nil, err
			}
			for _, m := range env.Items {
				at, _ := time.Parse(time.DateOnly, m.MeetingDate)
				hits = append(hits, found{Type: "meeting", ID: m.ID, Title: m.Title, Date: m.MeetingDate, ProjectID: m.ProjectID, rank: rankOf(q, m.Title), at: at})
			}
		}
		if slices.Contains(types, "task") {
			for _, pr := range projects {
				list, err := get[taskList](c, "/v1/projects/"+p(pr.ID)+"/tasks", params)
				if err != nil {
					// A project the key's owner may not open holds nothing to find.
					continue
				}
				for _, t := range list.Items {
					hits = append(hits, found{Type: "task", ID: t.ID, Title: t.Title, Code: strings.TrimPrefix(t.Code, "#"), ProjectID: pr.ID, rank: rankOf(q, t.Title, t.Code), at: t.UpdatedAt})
				}
			}
		}
	}
	return hits, nil
}
