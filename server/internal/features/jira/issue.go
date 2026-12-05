// Package jira imports Jira issues into a Kairso project, from a Jira CSV export or straight
// from the Jira REST API, and exports a project as a CSV file Jira's CSV importer reads.
package jira

import (
	"strings"
	"time"
)

// Issue is one Jira issue, read from either source. Descriptions and comments are already
// converted from Jira wiki markup to Markdown.
type Issue struct {
	Key            string       `json:"key"`
	ID             string       `json:"id,omitempty"`
	Type           string       `json:"type"`
	Subtask        bool         `json:"subtask,omitempty"`
	Summary        string       `json:"summary"`
	Description    string       `json:"description,omitempty"`
	Status         string       `json:"status"`
	StatusCategory string       `json:"statusCategory,omitempty"` // new | indeterminate | done
	Resolution     string       `json:"resolution,omitempty"`
	Priority       string       `json:"priority,omitempty"`
	Assignee       *Person      `json:"assignee,omitempty"`
	Reporter       *Person      `json:"reporter,omitempty"`
	Labels         []string     `json:"labels,omitempty"`
	Components     []string     `json:"components,omitempty"`
	FixVersions    []Version    `json:"fixVersions,omitempty"`
	Sprints        []Sprint     `json:"sprints,omitempty"`
	Created        *time.Time   `json:"created,omitempty"`
	Updated        *time.Time   `json:"updated,omitempty"`
	Resolved       *time.Time   `json:"resolved,omitempty"`
	Due            *time.Time   `json:"due,omitempty"`
	Start          *time.Time   `json:"start,omitempty"`
	StoryPoints    float64      `json:"storyPoints,omitempty"`
	EstimateSec    int64        `json:"estimateSec,omitempty"`
	ParentKey      string       `json:"parentKey,omitempty"`
	ParentID       string       `json:"parentId,omitempty"`
	EpicKey        string       `json:"epicKey,omitempty"`
	EpicName       string       `json:"epicName,omitempty"`
	Comments       []Comment    `json:"comments,omitempty"`
	Attachments    []Attachment `json:"attachments,omitempty"`
}

// Person is a Jira user. Key identifies them across the import: the account ID or user name when
// Jira gives one, else the email, else the display name.
type Person struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Email string `json:"email,omitempty"`
}

type Sprint struct {
	Name  string     `json:"name"`
	State string     `json:"state,omitempty"` // future | active | closed
	Goal  string     `json:"goal,omitempty"`
	Start *time.Time `json:"start,omitempty"`
	End   *time.Time `json:"end,omitempty"`
}

type Version struct {
	Name     string     `json:"name"`
	Released bool       `json:"released,omitempty"`
	Date     *time.Time `json:"date,omitempty"`
}

type Comment struct {
	Author  *Person    `json:"author,omitempty"`
	Created *time.Time `json:"created,omitempty"`
	Body    string     `json:"body"`
}

type Attachment struct {
	Name     string     `json:"name"`
	URL      string     `json:"url"`
	MimeType string     `json:"mimeType,omitempty"`
	Size     int64      `json:"size,omitempty"`
	Created  *time.Time `json:"created,omitempty"`
	Author   *Person    `json:"author,omitempty"`
}

// IsEpic reports whether the issue is an epic, whatever the site calls the type.
func (i Issue) IsEpic() bool {
	t := strings.ToLower(strings.TrimSpace(i.Type))
	return t == "epic" || t == "sử thi"
}

// newPerson builds a Person, choosing the most stable identifier available as its key.
// Nil when nothing identifies anyone.
func newPerson(id, name, email string) *Person {
	id, name, email = strings.TrimSpace(id), strings.TrimSpace(name), strings.TrimSpace(email)
	key := id
	if key == "" {
		key = strings.ToLower(email)
	}
	if key == "" {
		key = strings.ToLower(name)
	}
	if key == "" {
		return nil
	}
	if name == "" {
		name = email
	}
	if name == "" {
		name = id
	}
	return &Person{Key: key, Name: name, Email: email}
}

// people lists every person the issues mention (assignees, reporters, comment authors), once each.
func people(issues []Issue) []*Person {
	seen := map[string]*Person{}
	var out []*Person
	add := func(p *Person) {
		if p == nil {
			return
		}
		if prev, ok := seen[p.Key]; ok {
			// The CSV gives an account ID in one column and the name in another; keep whatever is richer.
			if prev.Email == "" && p.Email != "" {
				prev.Email = p.Email
			}
			if (prev.Name == "" || prev.Name == prev.Key) && p.Name != "" {
				prev.Name = p.Name
			}
			return
		}
		cp := *p
		seen[p.Key] = &cp
		out = append(out, &cp)
	}
	for _, is := range issues {
		add(is.Assignee)
		add(is.Reporter)
		for _, c := range is.Comments {
			add(c.Author)
		}
	}
	return out
}

func uniqueStrings(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		k := strings.ToLower(s)
		if s == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, s)
	}
	return out
}
