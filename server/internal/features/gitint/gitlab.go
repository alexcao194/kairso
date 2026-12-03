package gitint

import (
	"crypto/subtle"
	"encoding/json"
	"strings"
)

// ---- GitLab webhook payloads (only the fields Kairso reads) ----

type glProject struct {
	WebURL            string `json:"web_url"`
	PathWithNamespace string `json:"path_with_namespace"`
	DefaultBranch     string `json:"default_branch"`
}

type glUser struct {
	Name      string `json:"name"`
	Username  string `json:"username"`
	AvatarURL string `json:"avatar_url"`
	Email     string `json:"email"`
}

func (u glUser) actor() actorInfo {
	return actorInfo{Name: u.Name, Username: u.Username, Avatar: u.AvatarURL, Email: u.Email}
}

type glCommit struct {
	ID      string `json:"id"`
	Message string `json:"message"`
	URL     string `json:"url"`
	Author  struct {
		Name  string `json:"name"`
		Email string `json:"email"`
	} `json:"author"`
}

type glPush struct {
	Ref               string     `json:"ref"`
	After             string     `json:"after"`
	UserName          string     `json:"user_name"`
	UserUsername      string     `json:"user_username"`
	UserEmail         string     `json:"user_email"`
	UserAvatar        string     `json:"user_avatar"`
	Project           glProject  `json:"project"`
	Commits           []glCommit `json:"commits"`
	TotalCommitsCount int        `json:"total_commits_count"`
}

type glMergeRequest struct {
	User             glUser    `json:"user"`
	Project          glProject `json:"project"`
	ObjectAttributes struct {
		IID          int    `json:"iid"`
		Title        string `json:"title"`
		Description  string `json:"description"`
		URL          string `json:"url"`
		SourceBranch string `json:"source_branch"`
		TargetBranch string `json:"target_branch"`
		State        string `json:"state"`
		Action       string `json:"action"`
		LastCommit   struct {
			ID string `json:"id"`
		} `json:"last_commit"`
	} `json:"object_attributes"`
}

type glPipeline struct {
	User             glUser    `json:"user"`
	Project          glProject `json:"project"`
	ObjectAttributes struct {
		ID     int64  `json:"id"`
		Ref    string `json:"ref"`
		Sha    string `json:"sha"`
		Status string `json:"status"`
		URL    string `json:"url"`
	} `json:"object_attributes"`
	MergeRequest *struct {
		IID   int    `json:"iid"`
		Title string `json:"title"`
	} `json:"merge_request"`
}

// gitlabAuthorized checks the secret GitLab sends in X-Gitlab-Token.
func gitlabAuthorized(secret, token string) bool {
	return subtle.ConstantTimeCompare([]byte(token), []byte(secret)) == 1
}

// gitlabKind is the event name GitLab puts in the body, used to label deliveries.
func gitlabKind(body []byte) string {
	var head struct {
		ObjectKind string `json:"object_kind"`
	}
	_ = json.Unmarshal(body, &head)
	return head.ObjectKind
}

var glMRActions = map[string]string{"open": "opened", "reopen": "reopened", "close": "closed", "merge": "merged", "update": "updated"}

// decodeGitLab turns a GitLab webhook body into a provider-neutral event.
func decodeGitLab(body []byte) (parsedEvent, error) {
	var head struct {
		ObjectKind string    `json:"object_kind"`
		Project    glProject `json:"project"`
	}
	if err := json.Unmarshal(body, &head); err != nil || head.ObjectKind == "" {
		return parsedEvent{}, errNotAnEvent
	}
	ev := parsedEvent{kind: head.ObjectKind, repoPath: head.Project.PathWithNamespace}
	web := strings.TrimRight(head.Project.WebURL, "/")
	switch head.ObjectKind {
	case "push":
		var p glPush
		if err := json.Unmarshal(body, &p); err != nil {
			return ev, err
		}
		pe := &pushEvent{
			Ref: p.Ref, After: p.After, Deleted: zeroSha(p.After), Total: p.TotalCommitsCount,
			User: actorInfo{Name: p.UserName, Username: p.UserUsername, Avatar: p.UserAvatar, Email: p.UserEmail},
		}
		pe.BranchURL = web + "/-/commits/" + branchName(p.Ref)
		for _, c := range p.Commits {
			pe.Commits = append(pe.Commits, commitInfo{ID: c.ID, Message: c.Message, URL: c.URL, AuthorName: c.Author.Name})
		}
		ev.push = pe
	case "merge_request":
		var p glMergeRequest
		if err := json.Unmarshal(body, &p); err != nil {
			return ev, err
		}
		a := p.ObjectAttributes
		me := &mrEvent{
			Number: a.IID, RawAction: a.Action, Action: glMRActions[a.Action], State: a.State,
			Title: a.Title, Description: a.Description, URL: a.URL, SourceBranch: a.SourceBranch,
			TargetBranch: a.TargetBranch, HeadSha: a.LastCommit.ID, DefaultBranch: p.Project.DefaultBranch,
			User: p.User.actor(),
		}
		if me.Action == "merged" {
			me.State = "merged"
		}
		ev.mr = me
	case "pipeline":
		var p glPipeline
		if err := json.Unmarshal(body, &p); err != nil {
			return ev, err
		}
		a := p.ObjectAttributes
		pl := &pipelineEvent{
			ID: a.ID, Status: a.Status, Ref: a.Ref, Sha: a.Sha, URL: a.URL, User: p.User.actor(),
		}
		if pl.URL == "" {
			pl.URL = web + "/-/pipelines/" + itoa64(a.ID)
		}
		if p.MergeRequest != nil {
			pl.MRNumber, pl.Title = p.MergeRequest.IID, p.MergeRequest.Title
		}
		ev.pipeline = pl
	}
	return ev, nil
}
