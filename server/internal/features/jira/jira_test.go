package jira

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// A trimmed Jira Cloud "Export → CSV (all fields)": repeated Labels/Sprint/Comment/Attachment
// columns, account IDs, "Parent" holding the parent's issue ID.
const cloudCSV = "\ufeff" + `Summary,Issue key,Issue id,Issue Type,Status,Priority,Assignee,Assignee Id,Reporter,Reporter Id,Created,Updated,Resolved,Due date,Labels,Labels,Description,Custom field (Story point estimate),Custom field (Start date),Sprint,Sprint,Parent,Status Category,Comment,Comment,Attachment,Original estimate
Checkout epic,SHOP-1,10001,Epic,In Progress,Medium,,,Lan Nguyen,acc-lan,01/Nov/26 9:00 AM,02/Nov/26 10:00 AM,,,,,Epic body,,,,,,In Progress,,,,
Pay by card,SHOP-2,10002,Story,Done,High,Minh Tran,acc-minh,Lan Nguyen,acc-lan,03/Nov/26 9:15 AM,05/Nov/26 4:30 PM,05/Nov/26 4:30 PM,10/Nov/26,payments,web,"h2. Goal
*Bold* and _italic_ with {{code}}
* one
** two
[Docs|https://example.com/docs] and [~accountid:acc-lan]
!screen.png|thumbnail!",5,04/Nov/26,Sprint 1,Sprint 2,10001,Done,"04/Nov/26 10:00 AM;acc-lan;Looks good; ship it","05/Nov/26 11:00 AM;acc-minh;Done",05/Nov/26 9:00 AM;acc-minh;screen.png;https://acme.atlassian.net/rest/api/3/attachment/content/1,7200
Card form,SHOP-3,10003,Sub-task,Code Review,Low,Minh Tran,acc-minh,Minh Tran,acc-minh,04/Nov/26 8:00 AM,04/Nov/26 8:00 AM,,,,,,,,Sprint 2,,10002,In Progress,,,,
`

func TestParseCSVCloudExport(t *testing.T) {
	issues, err := ParseCSV([]byte(cloudCSV))
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 3 {
		t.Fatalf("got %d issues, want 3", len(issues))
	}
	epic, story, sub := issues[0], issues[1], issues[2]
	if !epic.IsEpic() || epic.Reporter == nil || epic.Reporter.Name != "Lan Nguyen" {
		t.Errorf("epic = %+v", epic)
	}
	if story.ParentKey != "SHOP-1" || sub.ParentKey != "SHOP-2" || !sub.Subtask {
		t.Errorf("parents: story %q, sub %q subtask=%v", story.ParentKey, sub.ParentKey, sub.Subtask)
	}
	if story.Assignee == nil || story.Assignee.Key != "acc-minh" || story.Assignee.Name != "Minh Tran" {
		t.Errorf("assignee = %+v", story.Assignee)
	}
	if got := strings.Join(story.Labels, ","); got != "payments,web" {
		t.Errorf("labels = %q", got)
	}
	if len(story.Sprints) != 2 || story.Sprints[1].Name != "Sprint 2" {
		t.Errorf("sprints = %+v", story.Sprints)
	}
	if story.StoryPoints != 5 || story.EstimateSec != 7200 || story.StatusCategory != "done" {
		t.Errorf("points %v estimate %d category %q", story.StoryPoints, story.EstimateSec, story.StatusCategory)
	}
	if story.Created == nil || story.Created.Format("2006-01-02 15:04") != "2026-11-03 09:15" {
		t.Errorf("created = %v", story.Created)
	}
	if story.Due == nil || story.Due.Format("2006-01-02") != "2026-11-10" {
		t.Errorf("due = %v", story.Due)
	}
	if len(story.Comments) != 2 {
		t.Fatalf("comments = %+v", story.Comments)
	}
	if c := story.Comments[0]; c.Author == nil || c.Author.Name != "Lan Nguyen" || c.Body != "Looks good; ship it" {
		t.Errorf("comment = %+v author %+v", c, c.Author)
	}
	if len(story.Attachments) != 1 || story.Attachments[0].Name != "screen.png" || !strings.HasPrefix(story.Attachments[0].URL, "https://acme") {
		t.Errorf("attachments = %+v", story.Attachments)
	}
	for _, want := range []string{"## Goal", "**Bold** and *italic* with `code`", "- one", "  - two", "[Docs](https://example.com/docs)", "@Lan Nguyen", "![screen.png](jira-attachment:screen.png)"} {
		if !strings.Contains(story.Description, want) {
			t.Errorf("description missing %q:\n%s", want, story.Description)
		}
	}
}

func TestParseCSVRejectsOtherFiles(t *testing.T) {
	if _, err := ParseCSV([]byte("Name,Email\nA,a@b.c\n")); err == nil {
		t.Fatal("want an error for a CSV without Summary")
	}
	if _, err := ParseCSV([]byte{0xff, 0xfe, 0x00}); err == nil {
		t.Fatal("want an error for non UTF-8 data")
	}
}

func TestWikiToMarkdown(t *testing.T) {
	cases := map[string]string{
		"{code:java}\nint *a* = 1;\n{code}": "```java\nint *a* = 1;\n```",
		"{noformat}x_y_z{noformat}":         "```\nx_y_z\n```",
		"snake_case_name stays":             "snake_case_name stays",
		"a well-known -strike- word":        "a well-known ~~strike~~ word",
		"||A||B||\n|1|2|":                   "| A | B |\n| --- | --- |\n| 1 | 2 |",
		"{quote}said{quote}":                "> said",
		"# first\n# second":                 "1. first\n1. second",
		"line\\\\next":                      "line  \nnext",
		"[https://x.io]":                    "<https://x.io>",
		"{color:red}red{color}":             "red",
	}
	for in, want := range cases {
		if got := wikiToMarkdown(in, nil); got != want {
			t.Errorf("wikiToMarkdown(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMarkdownToWiki(t *testing.T) {
	cases := map[string]string{
		"## Title":                            "h2. Title",
		"**bold** and *it* and `c`":           "*bold* and _it_ and {{c}}",
		"- a\n  - b\n1. c":                    "* a\n** b\n# c",
		"[Docs](https://e.com)":               "[Docs|https://e.com]",
		"```go\nx := 1\n```":                  "{code:go}\nx := 1\n{code}",
		"| A | B |\n| --- | --- |\n| 1 | 2 |": "||A||B||\n|1|2|",
		"> quoted":                            "bq. quoted",
		"hi @[Lan](uuid-1)":                   "hi @Lan",
		"**[link](https://e.com)**":           "*[link|https://e.com]*",
	}
	for in, want := range cases {
		if got := markdownToWiki(in); got != want {
			t.Errorf("markdownToWiki(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestResolveAttachmentRefs(t *testing.T) {
	md := "see ![shot.png](jira-attachment:shot.png) and ![x](jira-attachment:gone.png)"
	got := resolveAttachmentRefs(md, map[string]string{"shot.png": "https://cdn/s.png"}, true)
	if got != "see ![shot.png](https://cdn/s.png) and `gone.png`" {
		t.Errorf("copied: %q", got)
	}
	got = resolveAttachmentRefs(md, map[string]string{"shot.png": "https://jira/a/1"}, false)
	if !strings.HasPrefix(got, "see [shot.png](https://jira/a/1)") {
		t.Errorf("linked: %q", got)
	}
}

func TestSuggestions(t *testing.T) {
	for name, want := range map[[2]string]string{
		{"To Do", "new"}:                 statusTodo,
		{"Backlog", "new"}:               statusBacklog,
		{"In Progress", "indeterminate"}: statusInProgress,
		{"Code Review", "indeterminate"}: statusReview,
		{"Done", "done"}:                 statusDone,
		{"Won't Do", "done"}:             statusCanceled,
		{"Đang làm", ""}:                 statusInProgress,
		{"Shipped", "done"}:              statusDone,
		{"QA passed", "done"}:            statusDone,
	} {
		if got := suggestStatus(name[0], name[1]); got != want {
			t.Errorf("suggestStatus(%q, %q) = %q, want %q", name[0], name[1], got, want)
		}
	}
	for name, want := range map[string]int{"Highest": 4, "Blocker": 4, "High": 3, "Medium": 2, "Low": 1, "Lowest": 1, "": 2} {
		if got := suggestPriority(name); got != want {
			t.Errorf("suggestPriority(%q) = %d, want %d", name, got, want)
		}
	}
	members := []Member{{ID: "u1", Name: "Nguyễn Lan", Email: "lan@acme.vn"}, {ID: "u2", Name: "Minh Tran"}}
	if got := suggestMember(&Person{Key: "x", Name: "Someone", Email: "LAN@acme.vn"}, members); got != "u1" {
		t.Errorf("by email = %q", got)
	}
	if got := suggestMember(&Person{Key: "y", Name: "minh  tran"}, members); got != "u2" {
		t.Errorf("by name = %q", got)
	}
	if got := suggestMember(&Person{Key: "z", Name: "Nguyen Lan"}, members); got != "u1" {
		t.Errorf("by folded name = %q", got)
	}
}

func TestSummarize(t *testing.T) {
	issues, err := ParseCSV([]byte(cloudCSV))
	if err != nil {
		t.Fatal(err)
	}
	s := summarize(issues, []Member{{ID: "u2", Name: "Minh Tran"}}, map[string]string{"SHOP-3": ""})
	if s.Issues != 3 || s.Epics != 1 || s.Subtasks != 1 || s.Sprints != 2 || s.Comments != 2 || s.Attachments != 1 || s.Linked != 1 {
		t.Errorf("summary counts = %+v", s)
	}
	if s.ModuleBy != ModuleByEpic {
		t.Errorf("moduleBy = %q", s.ModuleBy)
	}
	var minh *JiraPersonCount
	for i := range s.People {
		if s.People[i].Key == "acc-minh" {
			minh = &s.People[i]
		}
	}
	if minh == nil || minh.Suggested != "u2" || minh.Issues != 2 {
		t.Errorf("minh = %+v", minh)
	}
	// The summary is stored as JSON.
	if _, err := json.Marshal(s); err != nil {
		t.Fatal(err)
	}
}

func TestDecodeSprints(t *testing.T) {
	cloud := decodeSprints(json.RawMessage(`[{"id":1,"name":"S1","state":"closed","startDate":"2026-11-01T09:00:00.000Z","endDate":"2026-11-14T09:00:00.000Z"}]`))
	if len(cloud) != 1 || cloud[0].Name != "S1" || cloud[0].State != "closed" || cloud[0].Start == nil {
		t.Errorf("cloud = %+v", cloud)
	}
	legacy := decodeSprints(json.RawMessage(`["com.atlassian.greenhopper.service.sprint.Sprint@1f[id=3,rapidViewId=1,state=ACTIVE,name=Sprint 3,goal=<null>,startDate=2026-11-01T09:00:00.000+07:00,endDate=2026-11-14T09:00:00.000+07:00]"]`))
	if len(legacy) != 1 || legacy[0].Name != "Sprint 3" || legacy[0].State != "active" || legacy[0].End == nil {
		t.Errorf("legacy = %+v", legacy)
	}
}

func TestNormalizeBaseURL(t *testing.T) {
	for in, want := range map[string]string{
		"acme.atlassian.net": "https://acme.atlassian.net",
		"https://acme.atlassian.net/jira/software/projects/SHOP/boards/1": "https://acme.atlassian.net",
		"https://jira.acme.vn/jira/browse/SHOP-1":                         "https://jira.acme.vn/jira",
		"http://jira.local:8080/secure/Dashboard.jspa":                    "http://jira.local:8080",
	} {
		if got, err := NormalizeBaseURL(in); err != nil || got != want {
			t.Errorf("NormalizeBaseURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := NormalizeBaseURL("ftp://x"); err == nil {
		t.Error("want an error for ftp")
	}
	if q, _ := BuildJQL("shop"); q != `project = "SHOP" ORDER BY created ASC` {
		t.Errorf("BuildJQL = %q", q)
	}
	if q, _ := BuildJQL("project = SHOP AND sprint in openSprints()"); !strings.Contains(q, "openSprints") {
		t.Errorf("BuildJQL kept JQL as %q", q)
	}
}

func TestEndOfDay(t *testing.T) {
	d := time.Date(2026, 11, 10, 0, 0, 0, 0, vnLoc())
	if got := endOfDay(&d); got.Hour() != 23 || got.Day() != 10 {
		t.Errorf("endOfDay = %v", got)
	}
	withTime := time.Date(2026, 11, 10, 15, 30, 0, 0, vnLoc())
	if got := endOfDay(&withTime); got.Hour() != 15 {
		t.Errorf("endOfDay kept time = %v", got)
	}
}
