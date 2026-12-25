package mcp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Compact results. A list tool answers with what a model needs to pick an entry; the full
// document stays one call away (get_task, get_meeting, get_floor, or verbose=true).

type page[T any] struct {
	Items   []T  `json:"items"`
	Page    int  `json:"page"`
	HasMore bool `json:"hasMore"`
}

// get decodes a GET response into T.
func get[T any](c *caller, path string, q url.Values) (T, error) {
	var out T
	raw, err := c.do(http.MethodGet, path, q, nil)
	if err != nil {
		return out, err
	}
	return out, json.Unmarshal(raw, &out)
}

// maxPages bounds how far a tool follows a paged list by itself.
const maxPages = 50

// all follows a paged list to its end.
func all[T any](c *caller, path string, q url.Values) ([]T, error) {
	out := []T{}
	query := url.Values{"limit": {"100"}}
	for k, v := range q {
		query[k] = v
	}
	for n := 1; n <= maxPages; n++ {
		query.Set("page", strconv.Itoa(n))
		env, err := get[page[T]](c, path, query)
		if err != nil {
			return nil, err
		}
		out = append(out, env.Items...)
		if !env.HasMore {
			break
		}
	}
	return out, nil
}

type apiUser struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Alias string `json:"alias"`
}

type apiTask struct {
	ID          string     `json:"id"`
	Code        string     `json:"code"`
	ProjectID   string     `json:"projectId"`
	ModuleID    string     `json:"moduleId"`
	ParentID    string     `json:"parentId"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Status      string     `json:"status"`
	Priority    int        `json:"priority"`
	Estimation  int        `json:"estimation"`
	ReturnCount int        `json:"returnCount"`
	Archived    bool       `json:"archived"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
	StartDate   *time.Time `json:"startDate"`
	EndDate     *time.Time `json:"endDate"`
	FirstDone   *time.Time `json:"firstCompletedAt"`
	Labels      []struct {
		Name string `json:"name"`
	} `json:"labels"`
	Workers []struct {
		User apiUser `json:"user"`
	} `json:"workers"`
}

type apiModule struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type taskList struct {
	page[apiTask]
	Stats struct {
		TotalCount      int `json:"totalCount"`
		TotalEstimation int `json:"totalEstimation"`
	} `json:"stats"`
}

var (
	defaultTaskFields = []string{"id", "code", "title", "status", "priority", "estimation", "module", "labels", "workers", "endDate"}
	taskFields        = append(slices.Clone(defaultTaskFields),
		"description", "startDate", "completedDate", "createdAt", "updatedAt", "projectId", "parentId", "returnCount", "archived")
)

// day is the calendar date in Vietnam; nil when there is none.
func day(t *time.Time) any {
	if t == nil || t.IsZero() {
		return nil
	}
	return t.In(vnZone).Format(time.DateOnly)
}

func orNil(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// field is one column of a task. modules maps module IDs to names.
func (t apiTask) field(name string, modules map[string]string) any {
	switch name {
	case "id":
		return t.ID
	case "code":
		return strings.TrimPrefix(t.Code, "#")
	case "title":
		return t.Title
	case "status":
		return t.Status
	case "priority":
		return t.Priority
	case "estimation":
		return t.Estimation
	case "module":
		return orNil(modules[t.ModuleID])
	case "labels":
		out := []string{}
		for _, l := range t.Labels {
			out = append(out, l.Name)
		}
		return out
	case "workers":
		return t.workerNames()
	case "endDate":
		return day(t.EndDate)
	case "description":
		return orNil(t.Description)
	case "startDate":
		return day(t.StartDate)
	case "completedDate":
		return day(t.FirstDone)
	case "createdAt":
		return day(&t.CreatedAt)
	case "updatedAt":
		return day(&t.UpdatedAt)
	case "projectId":
		return t.ProjectID
	case "parentId":
		return orNil(t.ParentID)
	case "returnCount":
		return t.ReturnCount
	case "archived":
		return t.Archived
	}
	return nil
}

func (t apiTask) workerNames() []string {
	out := []string{}
	for _, w := range t.Workers {
		out = append(out, w.User.Name)
	}
	return out
}

// brief is a task as one object, for the tools that return a single task.
func (t apiTask) brief(modules map[string]string) map[string]any {
	out := map[string]any{}
	for _, f := range defaultTaskFields {
		out[f] = t.field(f, modules)
	}
	return out
}

func moduleNames(c *caller, projectID string) (map[string]string, error) {
	list, err := all[apiModule](c, "/v1/projects/"+p(projectID)+"/modules", nil)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, m := range list {
		out[m.ID] = m.Name
	}
	return out, nil
}

// fieldProps are the arguments every task list takes to choose its columns.
func fieldProps(props map[string]any) map[string]any {
	props["fields"] = arrProp("Columns to return instead of the default ones ("+strings.Join(defaultTaskFields, ", ")+")",
		map[string]any{"type": "string", "enum": taskFields})
	props["verbose"] = bProp("true for the full task objects; large, prefer fields or get_task")
	return withPage(props)
}

// taskTable lists tasks as tab-separated text, a line per task: naming the columns once is less
// than half the size of repeating them in every task.
func taskTable(c *caller, a args, path string, q url.Values, extra ...string) (any, error) {
	if v, _ := a["verbose"].(bool); v {
		return c.do(http.MethodGet, path, q, nil)
	}
	fields := a.strs("fields")
	for _, f := range fields {
		if !slices.Contains(taskFields, f) {
			return nil, fmt.Errorf("unknown field %q, use: %s", f, strings.Join(taskFields, ", "))
		}
	}
	if len(fields) == 0 {
		fields = append(slices.Clone(defaultTaskFields), extra...)
	}
	list, err := get[taskList](c, path, q)
	if err != nil {
		return nil, err
	}
	modules := map[string]string{}
	if slices.Contains(fields, "module") {
		seen := map[string]bool{}
		for _, t := range list.Items {
			if t.ModuleID == "" || seen[t.ProjectID] {
				continue
			}
			seen[t.ProjectID] = true
			names, err := moduleNames(c, t.ProjectID)
			if err != nil {
				return nil, err
			}
			for id, n := range names {
				modules[id] = n
			}
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "total=%d totalEstimation=%d page=%d hasMore=%t\n", list.Stats.TotalCount, list.Stats.TotalEstimation, max(list.Page, 1), list.HasMore)
	b.WriteString(strings.Join(fields, "\t"))
	for _, t := range list.Items {
		b.WriteByte('\n')
		for i, f := range fields {
			if i > 0 {
				b.WriteByte('\t')
			}
			b.WriteString(cell(t.field(f, modules)))
		}
	}
	return b.String(), nil
}

var cellEscaper = strings.NewReplacer("\\", `\\`, "\t", `\t`, "\r", "", "\n", `\n`)

// cell is one value of a tab-separated row; empty when there is none.
func cell(v any) string {
	switch v := v.(type) {
	case nil:
		return ""
	case []string:
		return cellEscaper.Replace(strings.Join(v, ", "))
	case string:
		return cellEscaper.Replace(v)
	}
	return fmt.Sprint(v)
}

type apiMeeting struct {
	ID          string `json:"id"`
	ProjectID   string `json:"projectId"`
	Title       string `json:"title"`
	MeetingDate string `json:"meetingDate"`
	Items       []struct {
		ID      string            `json:"id"`
		Section string            `json:"section"`
		Tasks   []json.RawMessage `json:"tasks"`
	} `json:"items"`
}

type meetingBrief struct {
	ID                   string `json:"id"`
	Title                string `json:"title"`
	MeetingDate          string `json:"meetingDate"`
	ProjectID            string `json:"projectId,omitempty"`
	ItemCount            int    `json:"itemCount"`
	UnlinkedPlannedCount int    `json:"unlinkedPlannedCount"`
}

func (m apiMeeting) brief() meetingBrief {
	out := meetingBrief{ID: m.ID, Title: m.Title, MeetingDate: m.MeetingDate, ProjectID: m.ProjectID, ItemCount: len(m.Items)}
	for _, it := range m.Items {
		if it.Section == "planned" && len(it.Tasks) == 0 {
			out.UnlinkedPlannedCount++
		}
	}
	return out
}

func listMeetings(c *caller, a args) (any, error) {
	ws, err := a.need("workspaceId")
	if err != nil {
		return nil, err
	}
	q := url.Values{}
	for _, k := range []string{"q", "projectId", "dateFrom", "dateTo", "module"} {
		if v := a.str(k); v != "" {
			q.Set(k, v)
		}
	}
	if b, _ := a["hasUnlinkedItems"].(bool); b {
		q.Set("unlinked", "true")
	}
	// Without a project the API lists only the minutes that belong to none.
	if q.Get("projectId") == "" {
		q.Set("scope", "all")
	}
	env, err := get[page[apiMeeting]](c, "/v1/workspaces/"+p(ws)+"/meetings", a.pageQuery(q, 20))
	if err != nil {
		return nil, err
	}
	out := page[meetingBrief]{Items: []meetingBrief{}, Page: max(env.Page, 1), HasMore: env.HasMore}
	for _, m := range env.Items {
		out.Items = append(out.Items, m.brief())
	}
	return out, nil
}

// layoutChange is what the office tools answer instead of the whole floor (get_floor has that).
type layoutChange struct {
	FloorID      string      `json:"floorId"`
	UpdatedAt    string      `json:"updatedAt"`
	Added        []addedItem `json:"added"`
	AddedCount   int         `json:"addedCount,omitempty"`
	UpdatedCount int         `json:"updatedCount"`
	RemovedCount int         `json:"removedCount"`
	Note         string      `json:"note,omitempty"`
}

type addedItem struct {
	ID    string `json:"id"`
	Type  string `json:"type"`
	Label string `json:"label,omitempty"`
}

// maxAddedChars keeps the answer to a layout edit under 500 characters.
const maxAddedChars = 280

func newLayoutChange(raw json.RawMessage, floorID string) layoutChange {
	var f struct {
		UpdatedAt time.Time `json:"updatedAt"`
	}
	_ = json.Unmarshal(raw, &f)
	return layoutChange{FloorID: floorID, UpdatedAt: f.UpdatedAt.UTC().Format(time.RFC3339), Added: []addedItem{}}
}

// add lists the new items, as many as fit.
func (l *layoutChange) add(items []map[string]any) {
	size := 0
	for _, it := range items {
		s := args(it)
		x := addedItem{ID: s.str("id"), Type: s.str("type"), Label: s.str("label")}
		size += len(x.ID) + len(x.Type) + len([]rune(x.Label)) + 28
		if size > maxAddedChars {
			l.AddedCount, l.Note = len(items), "only the first new items are listed, get_floor has every id"
			return
		}
		l.Added = append(l.Added, x)
	}
}

// changed runs an office call and answers with a layoutChange counting one change.
func changed(run func(*caller, args) (any, error)) func(*caller, args) (any, error) {
	return func(c *caller, a args) (any, error) {
		out, err := run(c, a)
		if err != nil {
			return nil, err
		}
		raw, _ := out.(json.RawMessage)
		l := newLayoutChange(raw, a.str("floorId"))
		l.UpdatedCount = 1
		return l, nil
	}
}
