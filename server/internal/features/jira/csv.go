package jira

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/alexcao194/kairso/pkg/vntime"
)

// csvTable gives the values of a CSV row by column name. Jira repeats a column once per value
// of multi-valued fields (Labels, Sprint, Comment, Attachment…), so a name maps to every index.
type csvTable struct {
	cols map[string][]int
}

func normalizeHeader(h string) string {
	h = strings.ToLower(strings.TrimSpace(h))
	if strings.HasPrefix(h, "custom field (") && strings.HasSuffix(h, ")") {
		h = strings.TrimSuffix(strings.TrimPrefix(h, "custom field ("), ")")
	}
	return h
}

func (t csvTable) has(names ...string) bool {
	for _, n := range names {
		if len(t.cols[n]) > 0 {
			return true
		}
	}
	return false
}

// one returns the first non-empty value among the named columns.
func (t csvTable) one(row []string, names ...string) string {
	for _, n := range names {
		for _, i := range t.cols[n] {
			if i < len(row) {
				if v := strings.TrimSpace(row[i]); v != "" {
					return v
				}
			}
		}
	}
	return ""
}

// all returns every non-empty value of the named columns, keeping order.
func (t csvTable) all(row []string, names ...string) []string {
	var out []string
	for _, n := range names {
		for _, i := range t.cols[n] {
			if i < len(row) {
				if v := strings.TrimSpace(row[i]); v != "" {
					out = append(out, row[i])
				}
			}
		}
	}
	return out
}

// ParseCSV reads a Jira CSV export ("Export → CSV (all fields)" or "current fields"), or a file
// made by this package's export.
func ParseCSV(data []byte) ([]Issue, error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if !utf8.Valid(data) {
		return nil, errors.New("Tệp không phải văn bản UTF-8. Hãy xuất lại CSV từ Jira")
	}
	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	if firstLine, _, _ := bytes.Cut(data, []byte("\n")); bytes.Count(firstLine, []byte(";")) > bytes.Count(firstLine, []byte(",")) {
		r.Comma = ';'
	}
	header, err := r.Read()
	if err != nil {
		return nil, errors.New("Không đọc được dòng tiêu đề của tệp CSV")
	}
	t := csvTable{cols: map[string][]int{}}
	for i, h := range header {
		n := normalizeHeader(h)
		t.cols[n] = append(t.cols[n], i)
	}
	if !t.has("summary") {
		return nil, errors.New("Tệp CSV không có cột Summary. Hãy dùng Export → CSV trong màn tìm issue của Jira")
	}

	var rows [][]string
	for {
		row, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			line, _ := r.FieldPos(0)
			return nil, fmt.Errorf("Lỗi đọc CSV ở dòng %d: %v", line, err)
		}
		rows = append(rows, row)
	}

	// Account IDs (comment authors, "Assignee Id") are named from the columns that pair them.
	names := map[string]string{}
	for _, row := range rows {
		for _, pair := range [][2]string{{"assignee id", "assignee"}, {"reporter id", "reporter"}, {"creator id", "creator"}} {
			if id, name := t.one(row, pair[0]), t.one(row, pair[1]); id != "" && name != "" {
				names[id] = name
			}
		}
	}
	nameOf := func(id string) string { return names[id] }
	person := func(idCol, nameCol string, row []string) *Person {
		id, name := t.one(row, idCol), t.one(row, nameCol)
		email := ""
		if strings.Contains(name, "@") {
			email, name = name, ""
		}
		if id == "" && email == "" && name == "" {
			return nil
		}
		return newPerson(id, name, email)
	}

	idToKey := map[string]string{}
	issues := make([]Issue, 0, len(rows))
	for n, row := range rows {
		summary := t.one(row, "summary")
		if summary == "" {
			continue
		}
		is := Issue{
			Key:         t.one(row, "issue key", "key"),
			ID:          t.one(row, "issue id", "id"),
			Type:        t.one(row, "issue type", "issuetype", "type"),
			Summary:     summary,
			Description: wikiToMarkdown(t.one(row, "description"), nameOf),
			Status:      t.one(row, "status"),
			Resolution:  t.one(row, "resolution"),
			Priority:    t.one(row, "priority"),
			Assignee:    person("assignee id", "assignee", row),
			Reporter:    person("reporter id", "reporter", row),
			Labels:      uniqueStrings(splitMulti(t.all(row, "labels", "label"))),
			Components:  uniqueStrings(splitMulti(t.all(row, "component/s", "components", "component"))),
			Created:     parseJiraTime(t.one(row, "created")),
			Updated:     parseJiraTime(t.one(row, "updated")),
			Resolved:    parseJiraTime(t.one(row, "resolved")),
			Due:         parseJiraTime(t.one(row, "due date", "due", "duedate")),
			Start:       parseJiraTime(t.one(row, "start date", "start")),
			EpicKey:     t.one(row, "epic link", "parent key"),
			EpicName:    t.one(row, "epic name"),
			ParentID:    t.one(row, "parent id", "parent"),
		}
		if is.Reporter == nil {
			is.Reporter = person("creator id", "creator", row)
		}
		if is.Key == "" {
			is.Key = fmt.Sprintf("ROW-%d", n+2) // the header is row 1
		}
		lt := strings.ToLower(is.Type)
		is.Subtask = lt == "sub-task" || lt == "subtask" || lt == "sub task" || lt == "nhiệm vụ con"
		switch strings.ToLower(t.one(row, "status category")) {
		case "to do", "new":
			is.StatusCategory = "new"
		case "in progress", "indeterminate":
			is.StatusCategory = "indeterminate"
		case "done", "complete":
			is.StatusCategory = "done"
		}
		if sp := t.one(row, "story points", "story point estimate"); sp != "" {
			is.StoryPoints, _ = strconv.ParseFloat(strings.ReplaceAll(sp, ",", "."), 64)
		}
		if est := t.one(row, "original estimate", "original estimate (seconds)"); est != "" {
			is.EstimateSec, _ = strconv.ParseInt(est, 10, 64)
		}
		for _, v := range uniqueStrings(splitMulti(t.all(row, "fix versions", "fix version/s", "fixversions"))) {
			is.FixVersions = append(is.FixVersions, Version{Name: v})
		}
		for _, v := range uniqueStrings(t.all(row, "sprint", "sprints")) {
			is.Sprints = append(is.Sprints, Sprint{Name: v})
		}
		for _, raw := range t.all(row, "comment", "comments", "comment body") {
			if c, ok := parseCSVComment(raw, nameOf); ok {
				is.Comments = append(is.Comments, c)
			}
		}
		for _, raw := range t.all(row, "attachment", "attachments") {
			if a, ok := parseCSVAttachment(raw, nameOf); ok {
				is.Attachments = append(is.Attachments, a)
			}
		}
		if is.ID != "" {
			idToKey[is.ID] = is.Key
		}
		issues = append(issues, is)
	}
	if len(issues) == 0 {
		return nil, errors.New("Tệp CSV không có issue nào")
	}
	// "Parent" holds the parent's issue ID in Jira Cloud exports, its key in some others.
	for i := range issues {
		p := issues[i].ParentID
		if p == "" {
			continue
		}
		if key, ok := idToKey[p]; ok {
			issues[i].ParentKey = key
		} else if strings.Contains(p, "-") {
			issues[i].ParentKey = p
		}
	}
	return issues, nil
}

// splitMulti splits cells that hold several values separated by ";" or line breaks (some Jira
// versions and hand-edited files put them in one column instead of repeating it).
func splitMulti(vals []string) []string {
	var out []string
	for _, v := range vals {
		for _, part := range strings.FieldsFunc(v, func(r rune) bool { return r == ';' || r == '\n' }) {
			out = append(out, strings.TrimSpace(part))
		}
	}
	return out
}

// parseCSVComment reads "date;author;body". Older exports have only "date;body".
func parseCSVComment(raw string, nameOf func(string) string) (Comment, bool) {
	parts := strings.SplitN(raw, ";", 3)
	if len(parts) == 3 {
		if ts := parseJiraTime(parts[0]); ts != nil {
			author := strings.TrimSpace(parts[1])
			var p *Person
			if strings.Contains(author, "@") {
				p = newPerson("", "", author)
			} else {
				p = newPerson(author, nameOf(author), "")
			}
			return Comment{Author: p, Created: ts, Body: wikiToMarkdown(parts[2], nameOf)}, strings.TrimSpace(parts[2]) != ""
		}
	}
	if len(parts) >= 2 {
		if ts := parseJiraTime(parts[0]); ts != nil {
			body := strings.SplitN(raw, ";", 2)[1]
			return Comment{Created: ts, Body: wikiToMarkdown(body, nameOf)}, strings.TrimSpace(body) != ""
		}
	}
	body := wikiToMarkdown(raw, nameOf)
	return Comment{Body: body}, body != ""
}

// parseCSVAttachment reads "date;author;file name;url".
func parseCSVAttachment(raw string, nameOf func(string) string) (Attachment, bool) {
	parts := strings.Split(raw, ";")
	if len(parts) < 4 {
		raw = strings.TrimSpace(raw)
		if strings.HasPrefix(raw, "http") {
			return Attachment{Name: raw[strings.LastIndex(raw, "/")+1:], URL: raw}, true
		}
		return Attachment{}, false
	}
	url := strings.TrimSpace(parts[len(parts)-1])
	name := strings.TrimSpace(strings.Join(parts[2:len(parts)-1], ";"))
	author := strings.TrimSpace(parts[1])
	return Attachment{
		Name:    name,
		URL:     url,
		Created: parseJiraTime(parts[0]),
		Author:  newPerson(author, nameOf(author), ""),
	}, name != "" && url != ""
}

// Layouts Jira writes dates in: the default "dd/MMM/yy h:mm a" and the ones sites often pick.
var jiraTimeLayouts = []string{
	"02/Jan/06 3:04 PM",
	"02/Jan/06 15:04",
	"02/Jan/06",
	"2/Jan/06 3:04 PM",
	"02/Jan/2006 3:04 PM",
	"02/Jan/2006 15:04",
	"02/Jan/2006",
	"2006-01-02T15:04:05.000-0700",
	"2006-01-02T15:04:05-0700",
	time.RFC3339Nano,
	time.RFC3339,
	"2006-01-02 15:04:05",
	"2006-01-02 15:04",
	"2006-01-02",
	"02/01/2006 15:04",
	"02/01/2006",
	"1/2/2006 3:04 PM",
	"1/2/2006",
	"02.01.2006 15:04",
	"02.01.2006",
	"Jan 2, 2006 3:04 PM",
	"Jan 2, 2006",
}

// parseJiraTime parses a Jira date. Times without a zone are taken as Vietnam time, like the rest
// of Kairso.
func parseJiraTime(s string) *time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	for _, layout := range jiraTimeLayouts {
		if t, err := time.ParseInLocation(layout, s, vntime.Location); err == nil {
			return &t
		}
	}
	return nil
}
