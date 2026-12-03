package gitint

import (
	"time"

	"github.com/alexcao194/kairso/internal/database"
	"github.com/alexcao194/kairso/pkg/pgutil"
)

// Kinds of git activity. GitHub pull requests are stored as merge_request and GitHub Actions
// workflow runs as pipeline, so the feed and the rules treat both hosts alike.
const (
	KindPush         = "push"
	KindMergeRequest = "merge_request"
	KindPipeline     = "pipeline"
	KindCommit       = "commit"
)

// ConnectionRequest connects a project to a GitLab or GitHub repository. Give either RepoURL (a
// clone URL, HTTPS or SSH) or BaseURL + RepoPath. Provider may be left empty when RepoURL is on
// github.com or a GitLab server; GitHub Enterprise needs provider "github".
type ConnectionRequest struct {
	Provider string `json:"provider,omitempty" enums:"gitlab,github"`
	RepoURL  string `json:"repoUrl,omitempty"`
	BaseURL  string `json:"baseUrl,omitempty"`
	RepoPath string `json:"repoPath,omitempty"`
	Enabled  *bool  `json:"enabled,omitempty"`
	// MergeBranch is the target branch for the "merged → done" rule; empty means the default branch.
	MergeBranch              string `json:"mergeBranch"`
	RuleMROpenedReview       *bool  `json:"ruleMrOpenedReview,omitempty"`
	RuleMRMergedDone         *bool  `json:"ruleMrMergedDone,omitempty"`
	RulePipelineFailedNotify *bool  `json:"rulePipelineFailedNotify,omitempty"`
	RulePushInProgress       *bool  `json:"rulePushInProgress,omitempty"`
	RuleMRClosedInProgress   *bool  `json:"ruleMrClosedInProgress,omitempty"`
}

// ConnectionResponse is a project's Git connection. Secret is only sent to project managers.
type ConnectionResponse struct {
	Connected                bool       `json:"connected"`
	CanManage                bool       `json:"canManage"`
	ID                       string     `json:"id,omitempty"`
	ProjectID                string     `json:"projectId"`
	Provider                 string     `json:"provider,omitempty" enums:"gitlab,github"`
	BaseURL                  string     `json:"baseUrl,omitempty"`
	RepoPath                 string     `json:"repoPath,omitempty"`
	RepoURL                  string     `json:"repoUrl,omitempty"`
	Secret                   string     `json:"secret,omitempty"`
	Enabled                  bool       `json:"enabled"`
	MergeBranch              string     `json:"mergeBranch"`
	RuleMROpenedReview       bool       `json:"ruleMrOpenedReview"`
	RuleMRMergedDone         bool       `json:"ruleMrMergedDone"`
	RulePipelineFailedNotify bool       `json:"rulePipelineFailedNotify"`
	RulePushInProgress       bool       `json:"rulePushInProgress"`
	RuleMRClosedInProgress   bool       `json:"ruleMrClosedInProgress"`
	TaskCodePrefix           string     `json:"taskCodePrefix"`
	LastEventAt              *time.Time `json:"lastEventAt,omitempty" swaggertype:"string" format:"date-time"`
	LastError                string     `json:"lastError,omitempty"`
}

// ConnectionSummary is one row of the workspace's integrations page.
type ConnectionSummary struct {
	ID          string     `json:"id"`
	ProjectID   string     `json:"projectId"`
	ProjectName string     `json:"projectName"`
	Provider    string     `json:"provider" enums:"gitlab,github"`
	BaseURL     string     `json:"baseUrl"`
	RepoPath    string     `json:"repoPath"`
	RepoURL     string     `json:"repoUrl"`
	Enabled     bool       `json:"enabled"`
	LastEventAt *time.Time `json:"lastEventAt,omitempty" swaggertype:"string" format:"date-time"`
	LastError   string     `json:"lastError,omitempty"`
	CreatedAt   time.Time  `json:"createdAt" swaggertype:"string" format:"date-time"`
}

type DeliveryResponse struct {
	ID         string    `json:"id"`
	EventType  string    `json:"eventType"`
	Success    bool      `json:"success"`
	StatusCode int       `json:"statusCode"`
	Message    string    `json:"message,omitempty"`
	CreatedAt  time.Time `json:"createdAt" swaggertype:"string" format:"date-time"`
}

// GitEventResponse is one entry of a project's code activity feed.
type GitEventResponse struct {
	ID             string    `json:"id"`
	Kind           string    `json:"kind"`
	Action         string    `json:"action"`
	Ref            string    `json:"ref,omitempty"`
	ExternalID     string    `json:"externalId,omitempty"`
	Sha            string    `json:"sha,omitempty"`
	Title          string    `json:"title,omitempty"`
	URL            string    `json:"url,omitempty"`
	CommitCount    int       `json:"commitCount"`
	AuthorName     string    `json:"authorName,omitempty"`
	AuthorUsername string    `json:"authorUsername,omitempty"`
	AuthorAvatar   string    `json:"authorAvatar,omitempty"`
	TaskIDs        []string  `json:"taskIds"`
	CreatedAt      time.Time `json:"createdAt" swaggertype:"string" format:"date-time"`
}

type GitEventSummaryResponse struct {
	OpenMergeRequests int      `json:"openMergeRequests"`
	MergedThisWeek    int      `json:"mergedThisWeek"`
	FailingPipelines  int      `json:"failingPipelines"`
	Authors           []string `json:"authors"`
	Refs              []string `json:"refs"`
}

type ListGitEventsParams struct {
	Kind   string
	Author string
	Ref    string
}

// TaskGitLinkResponse is a commit or merge/pull request that mentions a task.
type TaskGitLinkResponse struct {
	ID             string    `json:"id"`
	Kind           string    `json:"kind"`
	ExternalID     string    `json:"externalId"`
	Title          string    `json:"title,omitempty"`
	URL            string    `json:"url,omitempty"`
	Ref            string    `json:"ref,omitempty"`
	Sha            string    `json:"sha,omitempty"`
	State          string    `json:"state,omitempty"`
	PipelineStatus string    `json:"pipelineStatus,omitempty"`
	AuthorName     string    `json:"authorName,omitempty"`
	AuthorUsername string    `json:"authorUsername,omitempty"`
	CreatedAt      time.Time `json:"createdAt" swaggertype:"string" format:"date-time"`
	UpdatedAt      time.Time `json:"updatedAt" swaggertype:"string" format:"date-time"`
}

// WebhookResult is what the webhook endpoint answers the git host.
type WebhookResult struct {
	Message string `json:"message"`
}

// ---- mapping ----

func repoWebURL(baseURL, repoPath string) string {
	return baseURL + "/" + repoPath
}

func connectionResponse(c database.GitConnection, prefix string, canManage bool) ConnectionResponse {
	resp := ConnectionResponse{
		Connected:                true,
		CanManage:                canManage,
		ID:                       pgutil.UUIDToString(c.ID),
		ProjectID:                pgutil.UUIDToString(c.ProjectID),
		Provider:                 c.Provider,
		BaseURL:                  c.BaseUrl,
		RepoPath:                 c.RepoPath,
		RepoURL:                  repoWebURL(c.BaseUrl, c.RepoPath),
		Enabled:                  c.Enabled,
		MergeBranch:              c.MergeBranch,
		RuleMROpenedReview:       c.RuleMrOpenedReview,
		RuleMRMergedDone:         c.RuleMrMergedDone,
		RulePipelineFailedNotify: c.RulePipelineFailedNotify,
		RulePushInProgress:       c.RulePushInProgress,
		RuleMRClosedInProgress:   c.RuleMrClosedInProgress,
		TaskCodePrefix:           prefix,
		LastEventAt:              pgutil.TimePtr(c.LastEventAt),
		LastError:                c.LastError,
	}
	if canManage {
		resp.Secret = c.Secret
	}
	return resp
}

func connectionSummary(c database.ListGitConnectionsRow) ConnectionSummary {
	return ConnectionSummary{
		ID:          pgutil.UUIDToString(c.ID),
		ProjectID:   pgutil.UUIDToString(c.ProjectID),
		ProjectName: c.ProjectName,
		Provider:    c.Provider,
		BaseURL:     c.BaseUrl,
		RepoPath:    c.RepoPath,
		RepoURL:     repoWebURL(c.BaseUrl, c.RepoPath),
		Enabled:     c.Enabled,
		LastEventAt: pgutil.TimePtr(c.LastEventAt),
		LastError:   c.LastError,
		CreatedAt:   c.CreatedAt.Time,
	}
}

func deliveryResponse(d database.ListGitDeliveriesRow) DeliveryResponse {
	return DeliveryResponse{
		ID:         pgutil.UUIDToString(d.ID),
		EventType:  d.EventType,
		Success:    d.Success,
		StatusCode: int(d.StatusCode),
		Message:    d.Message,
		CreatedAt:  d.CreatedAt.Time,
	}
}

func gitEventResponse(e database.GitEvent) GitEventResponse {
	ids := make([]string, 0, len(e.TaskIds))
	for _, id := range e.TaskIds {
		ids = append(ids, pgutil.UUIDToString(id))
	}
	return GitEventResponse{
		ID:             pgutil.UUIDToString(e.ID),
		Kind:           e.Kind,
		Action:         e.Action,
		Ref:            e.Ref,
		ExternalID:     e.ExternalID,
		Sha:            e.Sha,
		Title:          e.Title,
		URL:            e.Url,
		CommitCount:    int(e.CommitCount),
		AuthorName:     e.AuthorName,
		AuthorUsername: e.AuthorUsername,
		AuthorAvatar:   e.AuthorAvatar,
		TaskIDs:        ids,
		CreatedAt:      e.CreatedAt.Time,
	}
}

func taskGitLinkResponse(l database.TaskGitLink) TaskGitLinkResponse {
	return TaskGitLinkResponse{
		ID:             pgutil.UUIDToString(l.ID),
		Kind:           l.Kind,
		ExternalID:     l.ExternalID,
		Title:          l.Title,
		URL:            l.Url,
		Ref:            l.Ref,
		Sha:            l.Sha,
		State:          l.State,
		PipelineStatus: l.PipelineStatus,
		AuthorName:     l.AuthorName,
		AuthorUsername: l.AuthorUsername,
		CreatedAt:      l.CreatedAt.Time,
		UpdatedAt:      l.UpdatedAt.Time,
	}
}
