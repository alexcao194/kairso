package gitint

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"strings"
)

// ---- GitHub webhook payloads (only the fields Kairso reads) ----

type ghRepo struct {
	FullName      string `json:"full_name"`
	HTMLURL       string `json:"html_url"`
	DefaultBranch string `json:"default_branch"`
}

type ghUser struct {
	Login     string `json:"login"`
	AvatarURL string `json:"avatar_url"`
}

type ghPush struct {
	Ref        string `json:"ref"`
	After      string `json:"after"`
	Deleted    bool   `json:"deleted"`
	Repository ghRepo `json:"repository"`
	Sender     ghUser `json:"sender"`
	Pusher     struct {
		Name  string `json:"name"`
		Email string `json:"email"`
	} `json:"pusher"`
	Commits []struct {
		ID      string `json:"id"`
		Message string `json:"message"`
		URL     string `json:"url"`
		Author  struct {
			Name  string `json:"name"`
			Email string `json:"email"`
		} `json:"author"`
	} `json:"commits"`
}

type ghPullRequest struct {
	Action      string `json:"action"`
	Repository  ghRepo `json:"repository"`
	Sender      ghUser `json:"sender"`
	PullRequest struct {
		Number  int    `json:"number"`
		Title   string `json:"title"`
		Body    string `json:"body"`
		HTMLURL string `json:"html_url"`
		State   string `json:"state"`
		Merged  bool   `json:"merged"`
		Head    struct {
			Ref string `json:"ref"`
			Sha string `json:"sha"`
		} `json:"head"`
		Base struct {
			Ref string `json:"ref"`
		} `json:"base"`
	} `json:"pull_request"`
}

type ghWorkflowRun struct {
	Action      string `json:"action"`
	Repository  ghRepo `json:"repository"`
	Sender      ghUser `json:"sender"`
	WorkflowRun struct {
		ID           int64  `json:"id"`
		Name         string `json:"name"`
		HeadBranch   string `json:"head_branch"`
		HeadSha      string `json:"head_sha"`
		Status       string `json:"status"`
		Conclusion   string `json:"conclusion"`
		HTMLURL      string `json:"html_url"`
		PullRequests []struct {
			Number int `json:"number"`
		} `json:"pull_requests"`
	} `json:"workflow_run"`
}

// githubAuthorized checks X-Hub-Signature-256: "sha256=" + hex HMAC-SHA256 of the raw body,
// keyed with the connection secret.
func githubAuthorized(secret string, body []byte, header string) bool {
	sig, ok := strings.CutPrefix(strings.TrimSpace(header), "sha256=")
	if !ok || secret == "" {
		return false
	}
	got, err := hex.DecodeString(sig)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hmac.Equal(got, mac.Sum(nil))
}

// githubJSON returns the JSON document of a webhook body. GitHub sends it as is for content
// type application/json, and as the "payload" form field for application/x-www-form-urlencoded.
func githubJSON(body []byte) []byte {
	if bytes.HasPrefix(body, []byte("payload=")) {
		if v, err := url.ParseQuery(string(body)); err == nil {
			return []byte(v.Get("payload"))
		}
	}
	return body
}

func (u ghUser) actor() actorInfo { return actorInfo{Username: u.Login, Avatar: u.AvatarURL} }

// ghRunStatus maps a workflow run's status/conclusion to GitLab's pipeline statuses, which the
// rest of the code uses.
func ghRunStatus(status, conclusion string) string {
	switch status {
	case "completed":
	case "in_progress":
		return "running"
	default:
		return "pending"
	}
	switch conclusion {
	case "success":
		return "success"
	case "failure", "timed_out", "startup_failure":
		return "failed"
	case "cancelled":
		return "canceled"
	default: // skipped, neutral, action_required, stale
		return conclusion
	}
}

func ghPRAction(action string, merged bool) string {
	switch action {
	case "opened", "reopened":
		return action
	case "closed":
		if merged {
			return "merged"
		}
		return "closed"
	case "synchronize", "edited":
		return "updated"
	}
	return ""
}

// decodeGitHub turns a GitHub webhook (event name from X-GitHub-Event) into a provider-neutral event.
func decodeGitHub(event string, body []byte) (parsedEvent, error) {
	body = githubJSON(body)
	var head struct {
		Repository ghRepo `json:"repository"`
	}
	if err := json.Unmarshal(body, &head); err != nil || event == "" {
		return parsedEvent{}, errNotAnEvent
	}
	ev := parsedEvent{kind: event, repoPath: head.Repository.FullName}
	web := strings.TrimRight(head.Repository.HTMLURL, "/")
	switch event {
	case "push":
		var p ghPush
		if err := json.Unmarshal(body, &p); err != nil {
			return ev, err
		}
		pe := &pushEvent{
			Ref: p.Ref, After: p.After, Deleted: p.Deleted || zeroSha(p.After), Total: len(p.Commits),
			User: actorInfo{Username: p.Sender.Login, Avatar: p.Sender.AvatarURL, Email: p.Pusher.Email},
		}
		if pe.User.Username == "" {
			pe.User.Username = p.Pusher.Name
		}
		pe.BranchURL = web + "/commits/" + branchName(p.Ref)
		for _, c := range p.Commits {
			pe.Commits = append(pe.Commits, commitInfo{ID: c.ID, Message: c.Message, URL: c.URL, AuthorName: c.Author.Name})
		}
		ev.push = pe
	case "pull_request":
		var p ghPullRequest
		if err := json.Unmarshal(body, &p); err != nil {
			return ev, err
		}
		pr := p.PullRequest
		state := "opened"
		switch {
		case pr.Merged:
			state = "merged"
		case pr.State == "closed":
			state = "closed"
		}
		ev.kind = KindMergeRequest
		ev.mr = &mrEvent{
			Number: pr.Number, RawAction: p.Action, Action: ghPRAction(p.Action, pr.Merged), State: state,
			Title: pr.Title, Description: pr.Body, URL: pr.HTMLURL, SourceBranch: pr.Head.Ref,
			TargetBranch: pr.Base.Ref, HeadSha: pr.Head.Sha, DefaultBranch: p.Repository.DefaultBranch,
			User: p.Sender.actor(),
		}
	case "workflow_run":
		var p ghWorkflowRun
		if err := json.Unmarshal(body, &p); err != nil {
			return ev, err
		}
		r := p.WorkflowRun
		ev.kind = KindPipeline
		pl := &pipelineEvent{
			ID: r.ID, Status: ghRunStatus(r.Status, r.Conclusion), Ref: r.HeadBranch, Sha: r.HeadSha,
			URL: r.HTMLURL, Title: r.Name, User: p.Sender.actor(),
		}
		if pl.URL == "" {
			pl.URL = web + "/actions/runs/" + itoa64(r.ID)
		}
		if len(r.PullRequests) > 0 {
			pl.MRNumber = r.PullRequests[0].Number
		}
		ev.pipeline = pl
	}
	return ev, nil
}
