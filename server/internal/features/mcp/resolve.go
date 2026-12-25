package mcp

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/alexcao194/kairso/internal/features/task"
	"github.com/google/uuid"
)

// Every ID argument also takes what people call the thing: a name, a member's alias, a task code
// or a meeting title. Accents and case do not matter. A name that fits nothing, or more than one
// thing, is refused with the candidates, so the next call can be right.

// named is something an argument can point at.
type named struct {
	ID, Name, Alias string
	// In tells namesakes apart (the project of a module, the workspace of a project).
	In string
	// Parent is the project of a module, or the workspace of a project.
	Parent string
}

func (n named) String() string {
	s := n.Name
	if n.Alias != "" {
		s += " @" + n.Alias
	}
	if n.In != "" {
		s += " in " + n.In
	}
	return s + " [" + n.ID + "]"
}

func isID(s string) bool { return uuid.Validate(s) == nil }

// fold lowers a text and drops accents, for comparing names.
func fold(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		switch {
		case unicode.Is(unicode.Mn, r):
		case r == 'đ':
			b.WriteByte('d')
		default:
			b.WriteRune(r)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func words(s string) []string {
	return strings.FieldsFunc(fold(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

const maxSuggestions = 8

// pick finds the one thing input names. loose also takes part of a name, when only one fits.
func pick(kind, input string, list []named, loose bool) (named, error) {
	want := strings.TrimLeft(fold(input), "@#")
	var exact, partial []named
	for _, n := range list {
		if n.ID == input {
			return n, nil
		}
		name, alias := fold(n.Name), fold(n.Alias)
		switch {
		case name == want || alias == want:
			exact = append(exact, n)
		case want != "" && (strings.Contains(name, want) || alias != "" && strings.Contains(alias, want)):
			partial = append(partial, n)
		}
	}
	if isID(input) {
		// Not in the list the caller can see: let the API decide.
		return named{ID: input}, nil
	}
	if len(exact) == 1 {
		return exact[0], nil
	}
	if len(exact) == 0 && loose && len(partial) == 1 {
		return partial[0], nil
	}
	problem, options := "more than one "+kind+" matches", exact
	if len(exact) == 0 {
		if options = partial; len(partial) < 2 || !loose {
			problem = "no " + kind + " matches"
		}
		if len(options) == 0 {
			options = similar(want, list)
		}
	}
	msg := fmt.Sprintf("%s %q", problem, input)
	if len(options) > 0 {
		var names []string
		for _, n := range options[:min(len(options), maxSuggestions)] {
			names = append(names, n.String())
		}
		msg += ". Did you mean: " + strings.Join(names, "; ")
		if len(options) > maxSuggestions {
			msg += fmt.Sprintf("; and %d more", len(options)-maxSuggestions)
		}
	}
	return named{}, errors.New(msg)
}

// similar puts the entries sharing a word with want first; with none, it returns the whole list.
func similar(want string, list []named) []named {
	w := words(want)
	var out []named
	for _, n := range list {
		for _, x := range words(n.Name + " " + n.Alias) {
			if slices.Contains(w, x) {
				out = append(out, n)
				break
			}
		}
	}
	if len(out) == 0 {
		return list
	}
	return out
}

// cached keeps a list for the length of one tool call.
func cached(c *caller, key string, load func() ([]named, error)) ([]named, error) {
	if l, ok := c.lists[key]; ok {
		return l, nil
	}
	l, err := load()
	if err != nil {
		return nil, err
	}
	if c.lists == nil {
		c.lists = map[string][]named{}
	}
	c.lists[key] = l
	return l, nil
}

func (c *caller) workspaces() ([]named, error) {
	return cached(c, "workspaces", func() ([]named, error) {
		l, err := all[struct {
			ID    string `json:"id"`
			Name  string `json:"name"`
			Alias string `json:"alias"`
		}](c, "/v1/workspaces", nil)
		out := make([]named, 0, len(l))
		for _, w := range l {
			out = append(out, named{ID: w.ID, Name: w.Name, Alias: w.Alias})
		}
		return out, err
	})
}

// projects lists the projects of one workspace, or of all of them when ws is "".
func (c *caller) projects(ws string) ([]named, error) {
	spaces, err := c.workspaces()
	if err != nil {
		return nil, err
	}
	if ws != "" {
		w, err := pick("workspace", ws, spaces, false)
		if err != nil {
			return nil, err
		}
		spaces = []named{w}
	}
	var out []named
	for _, w := range spaces {
		l, err := cached(c, "projects/"+w.ID, func() ([]named, error) {
			l, err := all[struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			}](c, "/v1/workspaces/"+p(w.ID)+"/projects", nil)
			out := make([]named, 0, len(l))
			for _, x := range l {
				out = append(out, named{ID: x.ID, Name: x.Name, In: w.Name, Parent: w.ID})
			}
			return out, err
		})
		if err != nil {
			return nil, err
		}
		out = append(out, l...)
	}
	return out, nil
}

func (c *caller) modules(projects ...named) ([]named, error) {
	var out []named
	for _, pr := range projects {
		l, err := cached(c, "modules/"+pr.ID, func() ([]named, error) {
			names, err := all[apiModule](c, "/v1/projects/"+p(pr.ID)+"/modules", nil)
			out := make([]named, 0, len(names))
			for _, m := range names {
				out = append(out, named{ID: m.ID, Name: m.Name, In: pr.Name, Parent: pr.ID})
			}
			return out, err
		})
		if err != nil {
			return nil, err
		}
		out = append(out, l...)
	}
	return out, nil
}

func (c *caller) members(ws string) ([]named, error) {
	return cached(c, "members/"+ws, func() ([]named, error) {
		l, err := all[struct {
			UserID    string `json:"userId"`
			UserName  string `json:"userName"`
			UserAlias string `json:"userAlias"`
			Status    string `json:"status"`
		}](c, "/v1/workspaces/"+p(ws)+"/members", nil)
		out := make([]named, 0, len(l))
		for _, m := range l {
			if m.Status != "pending" {
				out = append(out, named{ID: m.UserID, Name: m.UserName, Alias: m.UserAlias})
			}
		}
		return out, err
	})
}

func (c *caller) labels(projectID string) ([]named, error) {
	return cached(c, "labels/"+projectID, func() ([]named, error) {
		l, err := all[apiModule](c, "/v1/projects/"+p(projectID)+"/labels", nil)
		out := make([]named, 0, len(l))
		for _, x := range l {
			out = append(out, named{ID: x.ID, Name: x.Name})
		}
		return out, err
	})
}

// project finds a project by ID or name, with its workspace in Parent.
func (c *caller) project(ref, ws string, loose bool) (named, error) {
	list, err := c.projects(ws)
	if err != nil {
		return named{}, err
	}
	return pick("project", ref, list, loose)
}

// user finds a member by ID, alias or name; "me" is the key's owner.
func (c *caller) user(ref, ws string, loose bool) (string, error) {
	if isID(ref) {
		return ref, nil
	}
	if fold(ref) == "me" {
		u, err := get[apiUser](c, "/v1/users/me", nil)
		return u.ID, err
	}
	if ws == "" {
		return "", fmt.Errorf("cannot look up member %q without a workspace: give the user ID (list_members)", ref)
	}
	list, err := c.members(ws)
	if err != nil {
		return "", err
	}
	n, err := pick("member", ref, list, loose)
	return n.ID, err
}

var taskCodeRe = regexp.MustCompile(`^#?([A-Z0-9]+)-(\d+)$`)

// taskID finds a task by ID or code (KAIRSO-12).
func (c *caller) taskID(ref string) (string, error) {
	if isID(ref) {
		return ref, nil
	}
	m := taskCodeRe.FindStringSubmatch(strings.ToUpper(ref))
	if m == nil {
		return "", fmt.Errorf("%q is neither a task ID nor a task code like ABC-12; use find to search by title", ref)
	}
	projects, err := c.projects("")
	if err != nil {
		return "", err
	}
	code := "#" + m[1] + "-" + m[2]
	var hits []apiTask
	for _, pr := range projects {
		if task.CodePrefix(pr.Name) != m[1] {
			continue
		}
		list, err := get[taskList](c, "/v1/projects/"+p(pr.ID)+"/tasks", url.Values{"q": {code}, "limit": {"100"}})
		if err != nil {
			return "", err
		}
		for _, t := range list.Items {
			if t.Code == code {
				hits = append(hits, t)
			}
		}
	}
	switch len(hits) {
	case 0:
		return "", fmt.Errorf("no task has the code %s", ref)
	case 1:
		return hits[0].ID, nil
	}
	return "", fmt.Errorf("%d tasks have the code %s: give the task ID (find)", len(hits), ref)
}

// projectOf is the project a call is about: its projectId, or the one its task is in.
func (c *caller) projectOf(a args) (named, bool, error) {
	id := a.str("projectId")
	if id == "" && a.str("taskId") != "" {
		t, err := get[apiTask](c, "/v1/tasks/"+p(a.str("taskId")), nil)
		if err != nil {
			return named{}, false, err
		}
		id = t.ProjectID
	}
	if id == "" {
		return named{}, false, nil
	}
	pr, err := c.project(id, "", false)
	return pr, err == nil, err
}

// workspaceOf is the workspace a call is about; "" when it cannot be told.
func (c *caller) workspaceOf(a args) (string, error) {
	if ws := a.str("workspaceId"); ws != "" {
		return ws, nil
	}
	if pr, ok, err := c.projectOf(a); err != nil || ok {
		return pr.Parent, err
	}
	spaces, err := c.workspaces()
	if err == nil && len(spaces) == 1 {
		return spaces[0].ID, nil
	}
	return "", err
}

// idHints is what a parameter takes besides an ID, added to its description.
var idHints = map[string]string{
	"workspaceId": "or name", "projectId": "or name", "moduleId": "or name", "labelId": "or name",
	"roleId": "or name", "roleIds": "or names", "buildingId": "or name", "floorId": "or name", "copyFromId": "or name",
	"customerId": "or name", "meetingId": "or title", "taskId": "or code", "taskIds": "or codes",
	"userId": "or alias or name", "memberId": "or alias or name",
	"kpiControllerId": "or alias or name", "kpiApproverId": "or alias or name",
}

// resolveOrder puts first what the others are looked up in.
var resolveOrder = []string{
	"workspaceId", "projectId", "taskId", "taskIds", "moduleId", "labelId", "userId", "memberId", "kpiControllerId",
	"kpiApproverId", "roleId", "roleIds", "buildingId", "floorId", "copyFromId", "customerId", "meetingId",
}

// resolveIDs replaces the names given in ID arguments with IDs. Only a read may go by part of a
// name: a change must say exactly what it changes.
func resolveIDs(c *caller, a args, loose bool) error {
	for _, k := range resolveOrder {
		if _, list := a[k].([]any); list {
			out := []any{}
			for _, v := range a.strs(k) {
				id, err := c.resolveID(a, k, v, loose)
				if err != nil {
					return fmt.Errorf("%s: %w", k, err)
				}
				out = append(out, id)
			}
			a[k] = out
			continue
		}
		v := a.str(k)
		if v == "" || isID(v) {
			continue
		}
		id, err := c.resolveID(a, k, v, loose)
		if err != nil {
			return fmt.Errorf("%s: %w", k, err)
		}
		a[k] = id
	}
	return nil
}

func (c *caller) resolveID(a args, key, ref string, loose bool) (string, error) {
	if isID(ref) {
		return ref, nil
	}
	var kind string
	var list []named
	var err error
	switch key {
	case "workspaceId":
		kind = "workspace"
		list, err = c.workspaces()
	case "projectId":
		kind = "project"
		list, err = c.projects(a.str("workspaceId"))
	case "taskId", "taskIds":
		return c.taskID(ref)
	case "moduleId":
		kind = "module"
		pr, ok, e := c.projectOf(a)
		if e != nil {
			return "", e
		}
		in := []named{pr}
		if !ok {
			if in, err = c.projects(a.str("workspaceId")); err != nil {
				return "", err
			}
		}
		list, err = c.modules(in...)
	case "labelId":
		kind = "label"
		pr, ok, e := c.projectOf(a)
		if e != nil || !ok {
			return "", errors.Join(e, errors.New("give the label ID (list_labels)"))
		}
		list, err = c.labels(pr.ID)
	default:
		ws, e := c.workspaceOf(a)
		if e != nil {
			return "", e
		}
		if strings.HasPrefix(key, "user") || strings.HasPrefix(key, "member") || strings.HasPrefix(key, "kpi") {
			return c.user(ref, ws, loose)
		}
		if key == "meetingId" {
			return c.meetingID(ref, a.str("workspaceId"), loose)
		}
		if ws == "" {
			return "", fmt.Errorf("cannot look up %q without workspaceId", ref)
		}
		kind, list, err = c.workspaceThings(ws, key)
	}
	if err != nil {
		return "", err
	}
	n, err := pick(kind, ref, list, loose)
	return n.ID, err
}

// workspaceThings lists the roles, buildings, floors or customers of a workspace.
func (c *caller) workspaceThings(ws, key string) (string, []named, error) {
	type thing struct {
		ID         string `json:"id"`
		Name       string `json:"name"`
		BuildingID string `json:"buildingId"`
	}
	toNamed := func(l []thing) []named {
		out := make([]named, 0, len(l))
		for _, x := range l {
			out = append(out, named{ID: x.ID, Name: x.Name})
		}
		return out
	}
	base := "/v1/workspaces/" + p(ws)
	switch key {
	case "roleId", "roleIds":
		l, err := get[[]thing](c, base+"/roles", nil)
		return "role", toNamed(l), err
	case "customerId":
		l, err := get[[]thing](c, base+"/customers", nil)
		return "customer", toNamed(l), err
	}
	office, err := get[struct {
		Buildings []thing `json:"buildings"`
		Floors    []thing `json:"floors"`
	}](c, base+"/office", nil)
	if key == "buildingId" {
		return "building", toNamed(office.Buildings), err
	}
	floors := toNamed(office.Floors)
	for i, f := range office.Floors {
		for _, b := range office.Buildings {
			if b.ID == f.BuildingID {
				floors[i].In = b.Name
			}
		}
	}
	return "floor", floors, err
}

func (c *caller) meetingID(ref, ws string, loose bool) (string, error) {
	spaces := []named{{ID: ws}}
	if ws == "" {
		var err error
		if spaces, err = c.workspaces(); err != nil {
			return "", err
		}
	}
	var list []named
	for _, w := range spaces {
		env, err := get[page[apiMeeting]](c, "/v1/workspaces/"+p(w.ID)+"/meetings", url.Values{"scope": {"all"}, "q": {ref}, "limit": {"100"}})
		if err != nil {
			return "", err
		}
		for _, m := range env.Items {
			list = append(list, named{ID: m.ID, Name: m.Title, In: m.MeetingDate})
		}
	}
	n, err := pick("meeting", ref, list, loose)
	return n.ID, err
}

// put is a call whose answer does not matter.
func (c *caller) put(path string, body any) error {
	_, err := c.do(http.MethodPut, path, nil, body)
	return err
}
