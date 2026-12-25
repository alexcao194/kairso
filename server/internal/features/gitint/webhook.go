package gitint

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/alexcao194/kairso/internal/database"
	"github.com/alexcao194/kairso/internal/features/task"
	"github.com/alexcao194/kairso/pkg/pgutil"
	"github.com/jackc/pgx/v5/pgtype"
)

// maxCommitsPerPush bounds the work one push can cause.
const maxCommitsPerPush = 100

var errNotAnEvent = errors.New("not a webhook event")

// ---- provider-neutral events, filled by decodeGitLab / decodeGitHub ----

type actorInfo struct{ Name, Username, Avatar, Email string }

type commitInfo struct{ ID, Message, URL, AuthorName string }

type pushEvent struct {
	Ref       string // full ref, refs/heads/…
	After     string
	Deleted   bool
	BranchURL string // web page listing the branch's commits
	User      actorInfo
	Commits   []commitInfo
	Total     int
}

// mrEvent is a GitLab merge request or a GitHub pull request.
type mrEvent struct {
	Number        int
	Action        string // opened, reopened, closed, merged, updated; "" for actions Kairso ignores
	RawAction     string
	State         string // opened, closed, merged
	Title         string
	Description   string
	URL           string
	SourceBranch  string
	TargetBranch  string
	HeadSha       string
	DefaultBranch string
	User          actorInfo
}

// pipelineEvent is a GitLab pipeline or a GitHub Actions workflow run, with GitLab's statuses.
type pipelineEvent struct {
	ID       int64
	Status   string
	Ref      string
	Sha      string
	URL      string
	Title    string
	MRNumber int
	User     actorInfo
}

type parsedEvent struct {
	kind     string // push, merge_request, pipeline, or the host's own name for anything else
	repoPath string
	push     *pushEvent
	mr       *mrEvent
	pipeline *pipelineEvent
}

// webhookCall is one webhook request being handled.
type webhookCall struct {
	conn    database.GitConnection
	project database.GetProjectForGitRow
	prefix  string
}

func (w webhookCall) workspaceID() string { return pgutil.UUIDToString(w.project.WorkspaceID) }
func (w webhookCall) projectID() string   { return pgutil.UUIDToString(w.project.ID) }
func (w webhookCall) github() bool        { return w.conn.Provider == ProviderGitHub }

// mrRef is how the host writes a merge request number: !12 on GitLab, PR #12 on GitHub.
func (w webhookCall) mrRef(n string) string {
	if w.github() {
		return "Pull request #" + n
	}
	return "Merge request !" + n
}

func providerName(p string) string {
	if p == ProviderGitHub {
		return "GitHub"
	}
	return "GitLab"
}

// WebhookRequest is one call from a git host.
type WebhookRequest struct {
	Provider     string // from the URL: gitlab | github
	ConnectionID string
	Token        string // X-Gitlab-Token
	Signature    string // X-Hub-Signature-256
	Event        string // X-GitHub-Event
	Body         []byte
}

// HandleWebhook processes one webhook call and returns the HTTP status and message to answer
// with. Every call made with a known connection is logged as a delivery.
func (s *Service) HandleWebhook(ctx context.Context, req WebhookRequest) (int, string) {
	id, err := pgutil.ParseUUID(req.ConnectionID)
	if err != nil || !ValidProvider(req.Provider) {
		return http.StatusNotFound, ErrNotFound.Error()
	}
	conn, ok, err := s.repo.GetConnection(ctx, id)
	if err != nil {
		return http.StatusInternalServerError, "Lỗi máy chủ"
	}
	if !ok {
		return http.StatusNotFound, ErrNotFound.Error()
	}

	label := req.Event
	if req.Provider == ProviderGitLab {
		label = gitlabKind(req.Body)
	}
	if req.Provider != conn.Provider {
		return s.finish(ctx, conn, label, http.StatusUnprocessableEntity,
			fmt.Sprintf("Dự án đang nối với %s nhưng webhook gọi vào URL của %s. Sửa URL webhook trên %s",
				providerName(conn.Provider), providerName(req.Provider), providerName(req.Provider)), true)
	}

	var ev parsedEvent
	if conn.Provider == ProviderGitHub {
		if !githubAuthorized(conn.Secret, req.Body, req.Signature) {
			return s.finish(ctx, conn, label, http.StatusUnauthorized, "Sai chữ ký (X-Hub-Signature-256): kiểm tra Secret trên GitHub", true)
		}
	} else if !gitlabAuthorized(conn.Secret, req.Token) {
		return s.finish(ctx, conn, label, http.StatusUnauthorized, "Sai secret (X-Gitlab-Token)", true)
	}
	if !conn.Enabled {
		return s.finish(ctx, conn, label, http.StatusOK, "Kết nối đang tắt, bỏ qua sự kiện", false)
	}
	if conn.Provider == ProviderGitHub {
		ev, err = decodeGitHub(req.Event, req.Body)
	} else {
		ev, err = decodeGitLab(req.Body)
	}
	if errors.Is(err, errNotAnEvent) {
		return s.finish(ctx, conn, label, http.StatusBadRequest, fmt.Sprintf("Nội dung không phải sự kiện %s", providerName(conn.Provider)), true)
	}
	if err != nil {
		return s.finish(ctx, conn, label, http.StatusBadRequest, "Không đọc được nội dung: "+err.Error(), true)
	}
	if got := ev.repoPath; got != "" && !strings.EqualFold(got, conn.RepoPath) {
		return s.finish(ctx, conn, label, http.StatusUnprocessableEntity,
			fmt.Sprintf("Repo không khớp: nhận %s, dự án đang gắn %s", got, conn.RepoPath), true)
	}
	if ev.kind == "ping" {
		return s.finish(ctx, conn, label, http.StatusOK, fmt.Sprintf("Đã kết nối với %s", providerName(conn.Provider)), false)
	}

	project, ok, err := s.repo.GetProject(ctx, conn.ProjectID)
	if err != nil || !ok {
		return s.finish(ctx, conn, label, http.StatusInternalServerError, "Không đọc được dự án", true)
	}
	call := webhookCall{conn: conn, project: project, prefix: task.CodePrefix(project.Name)}

	var msg string
	switch {
	case ev.push != nil:
		msg, err = s.handlePush(ctx, call, *ev.push)
	case ev.mr != nil:
		msg, err = s.handleMergeRequest(ctx, call, *ev.mr)
	case ev.pipeline != nil:
		msg, err = s.handlePipeline(ctx, call, *ev.pipeline)
	default:
		return s.finish(ctx, conn, label, http.StatusOK, fmt.Sprintf("Bỏ qua sự kiện %s", label), false)
	}
	if err != nil {
		slog.Error("git webhook failed", "connection", req.ConnectionID, "provider", conn.Provider, "kind", label, "error", err)
		return s.finish(ctx, conn, label, http.StatusInternalServerError, "Lỗi khi xử lý: "+err.Error(), true)
	}
	return s.finish(ctx, conn, label, http.StatusOK, msg, false)
}

func itoa64(n int64) string { return strconv.FormatInt(n, 10) }

// finish logs the delivery and records the connection's last event/error.
func (s *Service) finish(ctx context.Context, conn database.GitConnection, kind string, status int, msg string, failed bool) (int, string) {
	if err := s.repo.InsertDelivery(ctx, database.InsertGitDeliveryParams{
		ConnectionID: conn.ID, EventType: kind, Success: !failed, StatusCode: int32(status), Message: truncate(msg, 1000),
	}); err != nil {
		slog.Warn("git delivery log failed", "error", err)
	}
	lastError := ""
	if failed {
		lastError = truncate(msg, 1000)
	}
	if err := s.repo.Touch(ctx, conn.ID, lastError); err != nil {
		slog.Warn("git touch failed", "error", err)
	}
	s.broadcastConnection(conn, "")
	return status, msg
}

// findTasks resolves sequence numbers to the project's tasks, keyed by number.
func (s *Service) findTasks(ctx context.Context, call webhookCall, nums []int) (map[int]database.FindTasksBySequenceRow, error) {
	out := map[int]database.FindTasksBySequenceRow{}
	if len(nums) == 0 {
		return out, nil
	}
	seq := make([]int32, 0, len(nums))
	for _, n := range nums {
		seq = append(seq, int32(n))
	}
	rows, err := s.repo.FindTasks(ctx, call.project.ID, seq)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[int(r.SequenceNo)] = r
	}
	return out, nil
}

func uniqueIDs(ids []pgtype.UUID) []pgtype.UUID {
	seen := map[pgtype.UUID]bool{}
	out := make([]pgtype.UUID, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func (s *Service) recordEvent(ctx context.Context, call webhookCall, arg database.InsertGitEventParams) error {
	arg.ProjectID = call.project.ID
	arg.TaskIds = uniqueIDs(arg.TaskIds)
	e, err := s.repo.InsertEvent(ctx, arg)
	if err != nil {
		return err
	}
	s.broadcast(call.workspaceID(), "git.event", call.projectID(), "", gitEventResponse(e))
	return nil
}

func zeroSha(sha string) bool { return strings.Trim(sha, "0") == "" }

func (s *Service) handlePush(ctx context.Context, call webhookCall, p pushEvent) (string, error) {
	if !strings.HasPrefix(p.Ref, "refs/heads/") {
		return "Bỏ qua push không phải nhánh", nil
	}
	branch := branchName(p.Ref)
	if p.Deleted {
		return fmt.Sprintf("Nhánh %s đã bị xoá", branch), nil
	}
	commits := p.Commits
	if len(commits) > maxCommitsPerPush {
		commits = commits[len(commits)-maxCommitsPerPush:]
	}
	branchNums := TaskNumbers(call.prefix, branch)
	perCommit := make([][]int, len(commits))
	all := append([]int{}, branchNums...)
	for i, c := range commits {
		perCommit[i] = TaskNumbers(call.prefix, c.Message)
		all = append(all, perCommit[i]...)
	}
	tasks, err := s.findTasks(ctx, call, all)
	if err != nil {
		return "", err
	}
	var taskIDs []pgtype.UUID
	var workNums []int // tasks with real work in this push; merge commits don't count
	for i, c := range commits {
		nums := append(append([]int{}, branchNums...), perCommit[i]...)
		if !mergeCommit(c.Message) {
			workNums = append(workNums, nums...)
		}
		for _, n := range nums {
			t, ok := tasks[n]
			if !ok {
				continue
			}
			if _, err := s.repo.UpsertLink(ctx, database.UpsertTaskGitLinkParams{
				TaskID: t.ID, ProjectID: call.project.ID, Kind: KindCommit, ExternalID: truncate(c.ID, 64),
				Title: firstLine(c.Message), Url: truncate(c.URL, 2048), Ref: truncate(branch, 255), Sha: truncate(c.ID, 64),
				AuthorName: truncate(c.AuthorName, 255), AuthorUsername: truncate(p.User.Username, 255),
			}); err != nil {
				return "", err
			}
			taskIDs = append(taskIDs, t.ID)
		}
	}
	count := p.Total
	if count == 0 {
		count = len(p.Commits)
	}
	title, url := "", p.BranchURL
	if len(commits) > 0 {
		last := commits[len(commits)-1]
		title = firstLine(last.Message)
		if len(commits) == 1 && last.URL != "" {
			url = last.URL
		}
	}
	if err := s.recordEvent(ctx, call, database.InsertGitEventParams{
		Kind: KindPush, Action: "pushed", Ref: truncate(branch, 255), Sha: truncate(p.After, 64),
		Title: title, Url: truncate(url, 2048), CommitCount: int32(count),
		AuthorName: truncate(p.User.Name, 255), AuthorUsername: truncate(p.User.Username, 255), AuthorAvatar: truncate(p.User.Avatar, 2048),
		TaskIds: taskIDs,
	}); err != nil {
		return "", err
	}
	moved := 0
	if call.conn.RulePushInProgress && len(workNums) > 0 {
		moved = s.moveTasks(ctx, call, p.User.Email, tasks, uniqueNums(workNums), task.TaskStatusInProgress,
			task.TaskStatusBacklog, task.TaskStatusTodo)
	}
	msg := fmt.Sprintf("Push %d commit lên %s, gắn %d task", count, branch, len(uniqueIDs(taskIDs)))
	if moved > 0 {
		msg = fmt.Sprintf("%s, đổi trạng thái %d task", msg, moved)
	}
	return msg, nil
}

// mergeCommit reports whether a commit message is one Git, GitLab or GitHub writes when merging
// ("Merge branch 'x' into 'y'", "Merge pull request #2 from …", "Merge remote-tracking branch …").
// Such commits carry other tasks' work, so they don't start any task.
func mergeCommit(message string) bool {
	return strings.HasPrefix(firstLine(message), "Merge ")
}

func uniqueNums(nums []int) []int {
	seen := map[int]bool{}
	out := make([]int, 0, len(nums))
	for _, n := range nums {
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
}

func (s *Service) handleMergeRequest(ctx context.Context, call webhookCall, a mrEvent) (string, error) {
	if a.Number == 0 {
		return "Bỏ qua merge request không có số", nil
	}
	iid := strconv.Itoa(a.Number)
	action := a.Action
	nums := TaskNumbers(call.prefix, a.Title, a.Description, a.SourceBranch)
	// Task codes written only in the branch's commits count too: those commits were linked when pushed.
	branchNums, err := s.repo.BranchTaskNumbers(ctx, call.project.ID, truncate(a.SourceBranch, 255))
	if err != nil {
		return "", err
	}
	for _, n := range branchNums {
		nums = append(nums, int(n))
	}
	nums = uniqueNums(nums)
	tasks, err := s.findTasks(ctx, call, nums)
	if err != nil {
		return "", err
	}
	var taskIDs []pgtype.UUID
	for _, n := range nums {
		t, ok := tasks[n]
		if !ok {
			continue
		}
		if _, err := s.repo.UpsertLink(ctx, database.UpsertTaskGitLinkParams{
			TaskID: t.ID, ProjectID: call.project.ID, Kind: KindMergeRequest, ExternalID: iid,
			Title: truncate(a.Title, 500), Url: truncate(a.URL, 2048), Ref: truncate(a.SourceBranch, 255),
			Sha: truncate(a.HeadSha, 64), State: truncate(a.State, 32),
			AuthorName: truncate(a.User.Name, 255), AuthorUsername: truncate(a.User.Username, 255),
		}); err != nil {
			return "", err
		}
		taskIDs = append(taskIDs, t.ID)
	}
	if len(taskIDs) > 0 {
		s.broadcast(call.workspaceID(), "git.links_updated", call.projectID(), "", nil)
	}

	moved := 0
	switch action {
	case "opened", "reopened":
		if call.conn.RuleMrOpenedReview {
			moved = s.moveTasks(ctx, call, a.User.Email, tasks, nums, task.TaskStatusReview,
				task.TaskStatusBacklog, task.TaskStatusTodo, task.TaskStatusInProgress)
		}
	case "merged":
		want := call.conn.MergeBranch
		if want == "" {
			want = a.DefaultBranch
		}
		if call.conn.RuleMrMergedDone && (want == "" || a.TargetBranch == want) {
			moved = s.moveTasks(ctx, call, a.User.Email, tasks, nums, task.TaskStatusDone,
				task.TaskStatusBacklog, task.TaskStatusTodo, task.TaskStatusInProgress, task.TaskStatusReview)
		}
	case "closed":
		// Closed without merging: the work goes back to whoever was doing it.
		if call.conn.RuleMrClosedInProgress {
			moved = s.moveTasks(ctx, call, a.User.Email, tasks, nums, task.TaskStatusInProgress, task.TaskStatusReview)
		}
	}

	if action != "" && action != "updated" {
		if err := s.recordEvent(ctx, call, database.InsertGitEventParams{
			Kind: KindMergeRequest, Action: action, Ref: truncate(a.TargetBranch, 255), ExternalID: iid,
			Sha: truncate(a.HeadSha, 64), Title: truncate(a.Title, 500), Url: truncate(a.URL, 2048),
			AuthorName: truncate(a.User.Name, 255), AuthorUsername: truncate(a.User.Username, 255), AuthorAvatar: truncate(a.User.Avatar, 2048),
			TaskIds: taskIDs,
		}); err != nil {
			return "", err
		}
	}
	verb := action
	if verb == "" {
		verb = a.RawAction
	}
	msg := fmt.Sprintf("%s %s, gắn %d task", call.mrRef(iid), verb, len(taskIDs))
	if moved > 0 {
		msg = fmt.Sprintf("%s, đổi trạng thái %d task", msg, moved)
	}
	return msg, nil
}

// actor picks who a status change is made as: the git user when their e-mail belongs to a
// project member, else whoever set up the connection. GitHub does not send e-mails for pull
// requests, so their changes are made as whoever set up the connection.
func (s *Service) actor(ctx context.Context, call webhookCall, email string) (string, bool) {
	if email = strings.TrimSpace(email); email != "" && strings.Contains(email, "@") {
		if id, ok, err := s.repo.FindMemberByEmail(ctx, call.project.ID, email); err == nil && ok {
			return pgutil.UUIDToString(id), true
		}
	}
	if call.conn.CreatedBy.Valid {
		return pgutil.UUIDToString(call.conn.CreatedBy), true
	}
	return "", false
}

// moveTasks sets the mentioned tasks whose status is one of from to the target status.
func (s *Service) moveTasks(ctx context.Context, call webhookCall, email string, tasks map[int]database.FindTasksBySequenceRow, nums []int, to task.TaskStatus, from ...task.TaskStatus) int {
	allowed := map[string]bool{}
	for _, f := range from {
		allowed[string(f)] = true
	}
	actorID, ok := "", false
	moved := 0
	for _, n := range nums {
		t, found := tasks[n]
		if !found || !allowed[string(t.Status)] {
			continue
		}
		if !ok {
			if actorID, ok = s.actor(ctx, call, email); !ok {
				return moved
			}
		}
		status := to
		if _, err := s.tasks.UpdateTask(ctx, pgutil.UUIDToString(t.ID), actorID, task.UpdateTaskRequest{Status: &status, StatusSet: true}); err != nil {
			slog.Warn("git: could not change task status", "task", pgutil.UUIDToString(t.ID), "error", err)
			continue
		}
		moved++
	}
	return moved
}

var finishedPipeline = map[string]bool{"success": true, "failed": true, "canceled": true}

func (s *Service) handlePipeline(ctx context.Context, call webhookCall, a pipelineEvent) (string, error) {
	status := truncate(a.Status, 32)
	label := "Pipeline #" + itoa64(a.ID)
	if call.github() {
		label = "Workflow " + a.Title + " #" + itoa64(a.ID)
	}
	mrIID := ""
	if a.MRNumber > 0 {
		mrIID = strconv.Itoa(a.MRNumber)
	}
	ids, err := s.repo.UpdatePipeline(ctx, database.UpdateTaskGitLinkPipelineParams{
		Status: status, ProjectID: call.project.ID, Sha: truncate(a.Sha, 64), MrIid: mrIID,
	})
	if err != nil {
		return "", err
	}
	ids = uniqueIDs(ids)
	if len(ids) > 0 {
		s.broadcast(call.workspaceID(), "git.links_updated", call.projectID(), "", nil)
	}
	if !finishedPipeline[status] {
		return label + " " + status, nil
	}
	if err := s.recordEvent(ctx, call, database.InsertGitEventParams{
		Kind: KindPipeline, Action: status, Ref: truncate(a.Ref, 255), ExternalID: itoa64(a.ID),
		Sha: truncate(a.Sha, 64), Title: truncate(a.Title, 500), Url: truncate(a.URL, 2048),
		AuthorName: truncate(a.User.Name, 255), AuthorUsername: truncate(a.User.Username, 255), AuthorAvatar: truncate(a.User.Avatar, 2048),
		TaskIds: ids,
	}); err != nil {
		return "", err
	}
	notified := 0
	if status == "failed" && call.conn.RulePipelineFailedNotify && s.notifier != nil {
		notified = s.notifyPipelineFailed(ctx, call, ids, a.Ref)
	}
	msg := fmt.Sprintf("%s %s, %d task liên quan", label, status, len(ids))
	if notified > 0 {
		msg = fmt.Sprintf("%s, đã báo %d người", msg, notified)
	}
	return msg, nil
}

func (s *Service) notifyPipelineFailed(ctx context.Context, call webhookCall, ids []pgtype.UUID, ref string) int {
	sent := 0
	for _, id := range ids {
		t, err := s.tasks.GetTask(ctx, pgutil.UUIDToString(id))
		if err != nil || t == nil {
			continue
		}
		for _, w := range t.Workers {
			if w.User.ID == "" {
				continue
			}
			if err := s.notifier.PublishTaskNotification(ctx, task.TaskNotificationEvent{
				Type: task.NotificationTypeTaskPipelineFailed, RecipientID: w.User.ID, WorkspaceID: call.workspaceID(),
				TaskID: t.ID, ProjectID: t.ProjectID, Title: t.Title, Status: t.Status, Ref: ref,
			}); err != nil {
				slog.Warn("git: pipeline notification failed", "error", err)
				continue
			}
			sent++
		}
	}
	return sent
}
