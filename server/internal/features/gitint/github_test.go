package gitint

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"testing"
)

func sign(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func TestGitHubAuthorized(t *testing.T) {
	body := []byte(`{"zen":"Keep it logically awesome."}`)
	if !githubAuthorized("s3cret", body, sign("s3cret", body)) {
		t.Fatal("valid signature rejected")
	}
	for _, h := range []string{"", "sha1=abc", sign("other", body), "sha256=zz"} {
		if githubAuthorized("s3cret", body, h) {
			t.Errorf("signature %q accepted", h)
		}
	}
	if githubAuthorized("", body, sign("", body)) {
		t.Error("empty secret must never authorize")
	}
}

func TestDecodeGitHubPullRequest(t *testing.T) {
	body := []byte(`{"action":"closed","repository":{"full_name":"congty/kairso","html_url":"https://github.com/congty/kairso","default_branch":"main"},
		"sender":{"login":"lan","avatar_url":"https://a/lan.png"},
		"pull_request":{"number":12,"title":"KAIRSO-3 giỏ hàng","body":"","html_url":"https://github.com/congty/kairso/pull/12","state":"closed","merged":true,
		"head":{"ref":"kairso-3-gio-hang","sha":"abc"},"base":{"ref":"main"}}}`)
	ev, err := decodeGitHub("pull_request", body)
	if err != nil {
		t.Fatal(err)
	}
	if ev.kind != KindMergeRequest || ev.repoPath != "congty/kairso" || ev.mr == nil {
		t.Fatalf("event = %+v", ev)
	}
	m := ev.mr
	if m.Number != 12 || m.Action != "merged" || m.State != "merged" || m.TargetBranch != "main" || m.DefaultBranch != "main" || m.User.Username != "lan" {
		t.Fatalf("mr = %+v", m)
	}
}

func TestDecodeGitHubWorkflowRunAndForm(t *testing.T) {
	js := `{"action":"completed","repository":{"full_name":"congty/kairso","html_url":"https://github.com/congty/kairso"},
		"workflow_run":{"id":99,"name":"CI","head_branch":"kairso-3","head_sha":"abc","status":"completed","conclusion":"timed_out","pull_requests":[{"number":12}]}}`
	body := []byte("payload=" + url.QueryEscape(js))
	ev, err := decodeGitHub("workflow_run", body)
	if err != nil {
		t.Fatal(err)
	}
	p := ev.pipeline
	if ev.kind != KindPipeline || p == nil || p.Status != "failed" || p.MRNumber != 12 || p.URL != "https://github.com/congty/kairso/actions/runs/99" {
		t.Fatalf("pipeline = %+v", p)
	}
}

func TestDecodeGitHubPush(t *testing.T) {
	body := []byte(`{"ref":"refs/heads/kairso-3","after":"abc","deleted":false,
		"repository":{"full_name":"congty/kairso","html_url":"https://github.com/congty/kairso"},
		"sender":{"login":"lan"},"pusher":{"name":"lan","email":"lan@congty.vn"},
		"commits":[{"id":"abc","message":"KAIRSO-3 thêm nút","url":"https://github.com/congty/kairso/commit/abc","author":{"name":"Lan"}}]}`)
	ev, err := decodeGitHub("push", body)
	if err != nil {
		t.Fatal(err)
	}
	p := ev.push
	if p == nil || p.Total != 1 || p.BranchURL != "https://github.com/congty/kairso/commits/kairso-3" || p.User.Email != "lan@congty.vn" || p.Commits[0].AuthorName != "Lan" {
		t.Fatalf("push = %+v", p)
	}
}

func TestGhRunStatus(t *testing.T) {
	cases := map[[2]string]string{
		{"queued", ""}: "pending", {"in_progress", ""}: "running", {"completed", "success"}: "success",
		{"completed", "failure"}: "failed", {"completed", "cancelled"}: "canceled", {"completed", "skipped"}: "skipped",
	}
	for in, want := range cases {
		if got := ghRunStatus(in[0], in[1]); got != want {
			t.Errorf("ghRunStatus(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestMergeCommit(t *testing.T) {
	for msg, want := range map[string]bool{
		"Merge pull request #2 from leeminhnam/kairso-4":  true,
		"Merge branch 'main' into 'kairso-5'\n\nKAIRSO-5": true,
		"Merge remote-tracking branch 'origin/main'":      true,
		"KAIRSO-5 thêm nút từ chối":                       false,
		"Merged the cart fix KAIRSO-3":                    false,
	} {
		if got := mergeCommit(msg); got != want {
			t.Errorf("mergeCommit(%q) = %v, want %v", msg, got, want)
		}
	}
}
