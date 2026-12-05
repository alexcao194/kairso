package jira

import (
	"sort"
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// Task statuses of Kairso.
const (
	statusBacklog    = "backlog"
	statusTodo       = "todo"
	statusInProgress = "in_progress"
	statusReview     = "review"
	statusDone       = "done"
	statusCanceled   = "canceled"
)

var validStatuses = map[string]bool{
	statusBacklog: true, statusTodo: true, statusInProgress: true, statusReview: true, statusDone: true, statusCanceled: true,
}

// Ways to group the imported issues into modules.
const (
	ModuleByEpic    = "epic"
	ModuleBySprint  = "sprint"
	ModuleByVersion = "version"
	ModuleByNone    = "none"
)

func containsAny(s string, words ...string) bool {
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

// suggestStatus picks a Kairso status for a Jira status from its name, then its category.
func suggestStatus(name, category string) string {
	n := fold(name)
	switch {
	case containsAny(n, "cancel", "won't", "wont", "reject", "abandon", "invalid", "duplicate", "huy"):
		return statusCanceled
	case containsAny(n, "backlog", "icebox", "funnel"):
		return statusBacklog
	case containsAny(n, "review", "qa", "test", "verif", "approv", "kiem tra", "duyet"):
		if category != "done" {
			return statusReview
		}
	case containsAny(n, "done", "closed", "resolved", "complete", "released", "hoan thanh", "xong"):
		return statusDone
	case containsAny(n, "progress", "doing", "develop", "implement", "dang lam"):
		return statusInProgress
	case containsAny(n, "to do", "todo", "open", "new", "selected", "ready", "can lam"):
		return statusTodo
	}
	switch category {
	case "done":
		return statusDone
	case "indeterminate":
		return statusInProgress
	}
	return statusTodo
}

// suggestPriority maps Jira's priority names to Kairso's 1..4 (4 = urgent).
func suggestPriority(name string) int {
	n := fold(name)
	switch {
	case containsAny(n, "highest", "blocker", "critical", "urgent", "p0", "khan", "gap"):
		return 4
	case containsAny(n, "high", "major", "p1", "cao"):
		return 3
	case containsAny(n, "lowest", "trivial", "minor", "low", "p3", "p4", "thap"):
		return 1
	}
	return 2
}

// fold lowercases and strips Vietnamese diacritics, so "Đang làm" matches "dang lam".
func fold(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	out, _, err := transform.String(t, s)
	if err != nil {
		out = s
	}
	out = strings.ReplaceAll(strings.ReplaceAll(out, "đ", "d"), "Đ", "D")
	return strings.ToLower(strings.Join(strings.Fields(out), " "))
}

// Member is a person issues can be assigned to in the Kairso project.
type Member struct {
	ID    string
	Name  string
	Email string
}

// suggestMember matches a Jira person to a project member by email, then by name.
func suggestMember(p *Person, members []Member) string {
	if p.Email != "" {
		for _, m := range members {
			if m.Email != "" && strings.EqualFold(m.Email, p.Email) {
				return m.ID
			}
		}
	}
	name := fold(p.Name)
	if name == "" {
		return ""
	}
	match := ""
	for _, m := range members {
		if fold(m.Name) == name {
			if match != "" {
				return "" // two members share the name: let the user choose
			}
			match = m.ID
		}
	}
	return match
}

// Summary describes the issues read, for the mapping step.
type JiraImportSummary struct {
	Account     string              `json:"account,omitempty"`
	Issues      int                 `json:"issues"`
	Subtasks    int                 `json:"subtasks"`
	Epics       int                 `json:"epics"`
	Sprints     int                 `json:"sprints"`
	Versions    int                 `json:"versions"`
	Labels      int                 `json:"labels"`
	Components  int                 `json:"components"`
	Comments    int                 `json:"comments"`
	Attachments int                 `json:"attachments"`
	Linked      int                 `json:"linked"`
	ModuleBy    string              `json:"moduleBy"`
	Types       []JiraNameCount     `json:"types"`
	Statuses    []JiraStatusCount   `json:"statuses"`
	Priorities  []JiraPriorityCount `json:"priorities"`
	People      []JiraPersonCount   `json:"people"`
	Sample      []JiraSampleIssue   `json:"sample"`
}

type JiraNameCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type JiraStatusCount struct {
	Name      string `json:"name"`
	Category  string `json:"category,omitempty"`
	Count     int    `json:"count"`
	Suggested string `json:"suggested" enums:"backlog,todo,in_progress,review,done,canceled"`
}

type JiraPriorityCount struct {
	Name      string `json:"name"`
	Count     int    `json:"count"`
	Suggested int    `json:"suggested"`
}

type JiraPersonCount struct {
	Key       string `json:"key"`
	Name      string `json:"name"`
	Email     string `json:"email,omitempty"`
	Issues    int    `json:"issues"`
	Suggested string `json:"suggested,omitempty"`
}

type JiraSampleIssue struct {
	Key     string `json:"key"`
	Type    string `json:"type"`
	Summary string `json:"summary"`
	Status  string `json:"status"`
}

// summarize counts what the issues hold and suggests a mapping for each status, priority and person.
func summarize(issues []Issue, members []Member, linked map[string]string) JiraImportSummary {
	s := JiraImportSummary{Issues: len(issues)}
	types := map[string]int{}
	statuses := map[string]*JiraStatusCount{}
	priorities := map[string]*JiraPriorityCount{}
	sprints, versions, labels, components := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
	involved := map[string]int{}
	for _, is := range issues {
		types[is.Type]++
		if is.Subtask {
			s.Subtasks++
		}
		if is.IsEpic() {
			s.Epics++
		}
		if st := statuses[is.Status]; st != nil {
			st.Count++
		} else {
			statuses[is.Status] = &JiraStatusCount{Name: is.Status, Category: is.StatusCategory, Count: 1, Suggested: suggestStatus(is.Status, is.StatusCategory)}
		}
		if is.Priority != "" {
			if p := priorities[is.Priority]; p != nil {
				p.Count++
			} else {
				priorities[is.Priority] = &JiraPriorityCount{Name: is.Priority, Count: 1, Suggested: suggestPriority(is.Priority)}
			}
		}
		for _, sp := range is.Sprints {
			sprints[strings.ToLower(sp.Name)] = true
		}
		for _, v := range is.FixVersions {
			versions[strings.ToLower(v.Name)] = true
		}
		for _, l := range is.Labels {
			labels[strings.ToLower(l)] = true
		}
		for _, c := range is.Components {
			components[strings.ToLower(c)] = true
		}
		s.Comments += len(is.Comments)
		s.Attachments += len(is.Attachments)
		if _, ok := linked[is.Key]; ok {
			s.Linked++
		}
		seen := map[string]bool{}
		for _, p := range []*Person{is.Assignee, is.Reporter} {
			if p != nil && !seen[p.Key] {
				seen[p.Key] = true
				involved[p.Key]++
			}
		}
	}
	s.Sprints, s.Versions, s.Labels, s.Components = len(sprints), len(versions), len(labels), len(components)
	for name, n := range types {
		s.Types = append(s.Types, JiraNameCount{Name: name, Count: n})
	}
	sort.Slice(s.Types, func(i, j int) bool { return s.Types[i].Count > s.Types[j].Count })
	for _, st := range statuses {
		s.Statuses = append(s.Statuses, *st)
	}
	sort.Slice(s.Statuses, func(i, j int) bool {
		return categoryRank(s.Statuses[i].Category) < categoryRank(s.Statuses[j].Category) ||
			(categoryRank(s.Statuses[i].Category) == categoryRank(s.Statuses[j].Category) && s.Statuses[i].Count > s.Statuses[j].Count)
	})
	for _, p := range priorities {
		s.Priorities = append(s.Priorities, *p)
	}
	sort.Slice(s.Priorities, func(i, j int) bool {
		return s.Priorities[i].Suggested > s.Priorities[j].Suggested ||
			(s.Priorities[i].Suggested == s.Priorities[j].Suggested && s.Priorities[i].Name < s.Priorities[j].Name)
	})
	for _, p := range people(issues) {
		s.People = append(s.People, JiraPersonCount{Key: p.Key, Name: p.Name, Email: p.Email, Issues: involved[p.Key], Suggested: suggestMember(p, members)})
	}
	sort.SliceStable(s.People, func(i, j int) bool { return s.People[i].Issues > s.People[j].Issues })

	switch {
	case s.Epics > 0 || hasEpicLinks(issues):
		s.ModuleBy = ModuleByEpic
	case s.Sprints > 0:
		s.ModuleBy = ModuleBySprint
	case s.Versions > 0:
		s.ModuleBy = ModuleByVersion
	default:
		s.ModuleBy = ModuleByNone
	}
	for i, is := range issues {
		if i == 10 {
			break
		}
		s.Sample = append(s.Sample, JiraSampleIssue{Key: is.Key, Type: is.Type, Summary: is.Summary, Status: is.Status})
	}
	return s
}

func hasEpicLinks(issues []Issue) bool {
	for _, is := range issues {
		if is.EpicKey != "" {
			return true
		}
	}
	return false
}

func categoryRank(c string) int {
	switch c {
	case "new":
		return 0
	case "indeterminate":
		return 1
	case "done":
		return 2
	}
	return 3
}
