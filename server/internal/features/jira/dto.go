package jira

import (
	"encoding/json"
	"time"

	"github.com/alexcao194/kairso/internal/database"
	"github.com/alexcao194/kairso/internal/i18n"
	"github.com/alexcao194/kairso/pkg/pgutil"
)

// Import statuses.
const (
	StatusFetching  = "fetching"  // reading the issues from Jira
	StatusReady     = "ready"     // read; waiting for the user's mapping
	StatusImporting = "importing" // creating the tasks
	StatusDone      = "done"
	StatusFailed    = "failed"
)

// Import sources.
const (
	SourceCSV = "csv"
	SourceAPI = "api"
)

// CreateCSVImportRequest carries a Jira CSV export as text.
type CreateJiraCSVImportRequest struct {
	FileName string `json:"fileName"`
	Content  string `json:"content"`
}

// CreateAPIImportRequest reads issues straight from Jira. Jira Cloud: the account email and an
// API token. Jira Server/Data Center: a personal access token, with email left empty.
type CreateJiraAPIImportRequest struct {
	BaseURL  string `json:"baseUrl"`
	Email    string `json:"email,omitempty"`
	APIToken string `json:"apiToken"`
	// A project key (e.g. "SHOP") or a JQL query.
	Query string `json:"query"`
}

// RunImportRequest is the user's mapping. Statuses and priorities missing from the maps take the
// suggested value; people missing from People are matched as suggested.
type RunJiraImportRequest struct {
	ModuleBy           string            `json:"moduleBy" enums:"epic,sprint,version,none"`
	Statuses           map[string]string `json:"statuses,omitempty"`
	Priorities         map[string]int    `json:"priorities,omitempty"`
	People             map[string]string `json:"people,omitempty"` // Jira person key → user ID; "" for nobody
	ComponentsAsLabels bool              `json:"componentsAsLabels"`
	Comments           bool              `json:"comments"`
	Attachments        bool              `json:"attachments"`
	// Issues imported into this project before are skipped. When false they are imported again.
	SkipExisting bool `json:"skipExisting"`
	// The API token again, for the API source when Attachments is set: it is not stored.
	Email    string `json:"email,omitempty"`
	APIToken string `json:"apiToken,omitempty"`
}

// ImportResult says what an import created.
type JiraImportResult struct {
	Created     int      `json:"created"`
	Skipped     int      `json:"skipped"`
	Modules     int      `json:"modules"`
	Sprints     int      `json:"sprints"`
	Labels      int      `json:"labels"`
	Comments    int      `json:"comments"`
	Attachments int      `json:"attachments"`
	FirstCode   string   `json:"firstCode,omitempty"` // e.g. #SHOP-12
	LastCode    string   `json:"lastCode,omitempty"`
	Warnings    []string `json:"warnings,omitempty"`
}

type JiraImportResponse struct {
	ID        string             `json:"id"`
	ProjectID string             `json:"projectId"`
	Source    string             `json:"source" enums:"csv,api"`
	Status    string             `json:"status" enums:"fetching,ready,importing,done,failed"`
	BaseURL   string             `json:"baseUrl,omitempty"`
	Query     string             `json:"query,omitempty"`
	FileName  string             `json:"fileName,omitempty"`
	Progress  int                `json:"progress"`
	Total     int                `json:"total"`
	Error     string             `json:"error,omitempty"`
	Summary   *JiraImportSummary `json:"summary,omitempty"`
	Result    *JiraImportResult  `json:"result,omitempty"`
	CreatedAt time.Time          `json:"createdAt" swaggertype:"string" format:"date-time"`
	UpdatedAt time.Time          `json:"updatedAt" swaggertype:"string" format:"date-time"`
}

// MemberOption is a project member the people of the import can be matched to.
type JiraMemberOption struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email,omitempty"`
}

type JiraImportListResponse struct {
	Items     []JiraImportResponse `json:"items"`
	Members   []JiraMemberOption   `json:"members"`
	CanImport bool                 `json:"canImport"`
}

// Errors and warnings are kept in Vietnamese and shown in lang.
func importResponseFromRow(row database.GetJiraImportRow, lang string) JiraImportResponse {
	resp := JiraImportResponse{
		ID:        pgutil.UUIDToString(row.ID),
		ProjectID: pgutil.UUIDToString(row.ProjectID),
		Source:    row.Source,
		Status:    row.Status,
		BaseURL:   row.BaseUrl,
		Query:     row.Query,
		FileName:  row.FileName,
		Progress:  int(row.Progress),
		Total:     int(row.Total),
		Error:     i18n.Translate(lang, row.Error),
		CreatedAt: row.CreatedAt.Time,
		UpdatedAt: row.UpdatedAt.Time,
	}
	var sum JiraImportSummary
	if json.Unmarshal(row.Summary, &sum) == nil && sum.Issues > 0 {
		resp.Summary = &sum
	}
	var res JiraImportResult
	if row.Status == StatusDone && json.Unmarshal(row.Result, &res) == nil {
		for i, w := range res.Warnings {
			res.Warnings[i] = i18n.Translate(lang, w)
		}
		resp.Result = &res
	}
	return resp
}

func memberOptions(members []Member) []JiraMemberOption {
	out := make([]JiraMemberOption, 0, len(members))
	for _, m := range members {
		out = append(out, JiraMemberOption{ID: m.ID, Name: m.Name, Email: m.Email})
	}
	return out
}

func membersFromRows(rows []database.ListJiraAssignableMembersRow) []Member {
	out := make([]Member, 0, len(rows))
	for _, r := range rows {
		out = append(out, Member{ID: pgutil.UUIDToString(r.ID), Name: r.Name, Email: r.Email})
	}
	return out
}
