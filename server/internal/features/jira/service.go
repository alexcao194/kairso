package jira

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/alexcao194/kairso/internal/database"
	"github.com/alexcao194/kairso/internal/features/task"
	"github.com/alexcao194/kairso/internal/i18n"
	storage "github.com/alexcao194/kairso/pkg/minio"
	"github.com/alexcao194/kairso/pkg/pgutil"
	"github.com/alexcao194/kairso/pkg/realtime"
	"github.com/alexcao194/kairso/pkg/vntime"
	"github.com/jackc/pgx/v5/pgtype"
	"golang.org/x/sync/errgroup"
)

var (
	ErrForbidden = errors.New("Bạn không có quyền thực hiện thao tác này")
	ErrNotFound  = errors.New("Không tìm thấy lần nhập Jira")
	ErrConflict  = errors.New("Lần nhập này đang chạy hoặc đã xong")
)

type ValidationError struct{ Msg string }

func (e ValidationError) Error() string { return e.Msg }

func invalid(format string, a ...any) error { return ValidationError{Msg: fmt.Sprintf(format, a...)} }

// Storage keeps the attachments copied from Jira.
type Storage interface {
	PutObject(ctx context.Context, objectName string, r io.Reader, size int64, contentType string) (string, error)
}

type Service struct {
	repo         Repository
	storage      Storage
	allowPrivate bool
	realtime     realtime.Broadcaster

	bg      context.Context
	mu      sync.Mutex
	cancels map[string]context.CancelFunc
}

// NewService builds the service. allowPrivate lets the API source reach a Jira on a private
// network (self-hosted setups); storage may be nil, attachments are then linked, not copied.
func NewService(repo Repository, store Storage, allowPrivate bool) *Service {
	return &Service{repo: repo, storage: store, allowPrivate: allowPrivate, bg: context.Background(), cancels: map[string]context.CancelFunc{}}
}

func (s *Service) SetRealtime(rt realtime.Broadcaster) { s.realtime = rt }

// Start sets the context background imports run under, and settles imports a restart cut short.
func (s *Service) Start(ctx context.Context) {
	s.bg = ctx
	if err := s.repo.FailInterrupted(ctx, "Máy chủ khởi động lại khi đang chạy. Hãy thử lại"); err != nil {
		slog.Warn("jira: settle interrupted imports", "error", err)
	}
	if err := s.repo.PurgeOld(ctx); err != nil {
		slog.Warn("jira: purge old imports", "error", err)
	}
}

func parseID(v, what string) (pgtype.UUID, error) {
	id, err := pgutil.ParseUUID(v)
	if err != nil {
		return pgtype.UUID{}, invalid("%s không hợp lệ", what)
	}
	return id, nil
}

type projectAccess struct {
	project   database.GetProjectForGitRow
	caller    pgtype.UUID
	canManage bool
}

func (s *Service) access(ctx context.Context, workspaceID, projectID, callerID string) (projectAccess, error) {
	var a projectAccess
	ws, err := parseID(workspaceID, "workspaceId")
	if err != nil {
		return a, err
	}
	pid, err := parseID(projectID, "projectId")
	if err != nil {
		return a, err
	}
	if a.caller, err = parseID(callerID, "userId"); err != nil {
		return a, err
	}
	p, ok, err := s.repo.GetProject(ctx, pid)
	if err != nil {
		return a, err
	}
	if !ok || p.WorkspaceID != ws {
		return a, errors.New("Không tìm thấy dự án")
	}
	a.project = p
	member, err := s.repo.IsProjectMember(ctx, pid, a.caller)
	if err != nil {
		return a, err
	}
	if !member {
		return a, ErrForbidden
	}
	a.canManage, err = s.repo.CanManageProject(ctx, pid, a.caller)
	return a, err
}

// manager is access for importing, which only project managers may do.
func (s *Service) manager(ctx context.Context, workspaceID, projectID, callerID string) (projectAccess, error) {
	a, err := s.access(ctx, workspaceID, projectID, callerID)
	if err == nil && !a.canManage {
		err = ErrForbidden
	}
	return a, err
}

func (s *Service) getImport(ctx context.Context, a projectAccess, importID string) (database.GetJiraImportRow, error) {
	id, err := parseID(importID, "importId")
	if err != nil {
		return database.GetJiraImportRow{}, err
	}
	row, ok, err := s.repo.GetImport(ctx, id)
	if err != nil {
		return row, err
	}
	if !ok || row.ProjectID != a.project.ID {
		return row, ErrNotFound
	}
	return row, nil
}

func (s *Service) members(ctx context.Context, projectID pgtype.UUID) ([]Member, error) {
	rows, err := s.repo.ListMembers(ctx, projectID)
	if err != nil {
		return nil, err
	}
	return membersFromRows(rows), nil
}

func (s *Service) linked(ctx context.Context, projectID pgtype.UUID) (map[string]pgtype.UUID, error) {
	rows, err := s.repo.ListLinkedIssues(ctx, projectID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]pgtype.UUID, len(rows))
	for _, r := range rows {
		out[r.IssueKey] = r.TaskID
	}
	return out, nil
}

func (s *Service) ListImports(ctx context.Context, workspaceID, projectID, callerID string) (*JiraImportListResponse, error) {
	a, err := s.access(ctx, workspaceID, projectID, callerID)
	if err != nil {
		return nil, err
	}
	resp := &JiraImportListResponse{Items: []JiraImportResponse{}, Members: []JiraMemberOption{}, CanImport: a.canManage}
	if !a.canManage {
		return resp, nil
	}
	rows, err := s.repo.ListImports(ctx, a.project.ID)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		resp.Items = append(resp.Items, importResponseFromRow(r, i18n.FromContext(ctx)))
	}
	members, err := s.members(ctx, a.project.ID)
	if err != nil {
		return nil, err
	}
	resp.Members = memberOptions(members)
	return resp, nil
}

func (s *Service) GetImport(ctx context.Context, workspaceID, projectID, callerID, importID string) (*JiraImportResponse, error) {
	a, err := s.manager(ctx, workspaceID, projectID, callerID)
	if err != nil {
		return nil, err
	}
	row, err := s.getImport(ctx, a, importID)
	if err != nil {
		return nil, err
	}
	resp := importResponseFromRow(row, i18n.FromContext(ctx))
	return &resp, nil
}

// store saves read issues with their summary and makes the import ready for mapping.
func (s *Service) store(ctx context.Context, importID, projectID pgtype.UUID, issues []Issue, account string) error {
	members, err := s.members(ctx, projectID)
	if err != nil {
		return err
	}
	linked, err := s.linked(ctx, projectID)
	if err != nil {
		return err
	}
	keys := make(map[string]string, len(linked))
	for k := range linked {
		keys[k] = ""
	}
	sum := summarize(issues, members, keys)
	sum.Account = account
	issuesJSON, err := json.Marshal(issues)
	if err != nil {
		return err
	}
	sumJSON, err := json.Marshal(sum)
	if err != nil {
		return err
	}
	return s.repo.SetFetched(ctx, database.SetJiraImportFetchedParams{ID: importID, Issues: issuesJSON, Summary: sumJSON, Total: int32(len(issues))})
}

func (s *Service) CreateCSVImport(ctx context.Context, workspaceID, projectID, callerID string, req CreateJiraCSVImportRequest) (*JiraImportResponse, error) {
	a, err := s.manager(ctx, workspaceID, projectID, callerID)
	if err != nil {
		return nil, err
	}
	issues, err := ParseCSV([]byte(req.Content))
	if err != nil {
		return nil, ValidationError{Msg: err.Error()}
	}
	if len(issues) > maxIssues {
		return nil, invalid("Tệp có %d issue, quá giới hạn %d của một lần nhập. Hãy chia nhỏ tệp", len(issues), maxIssues)
	}
	name := strings.TrimSpace(req.FileName)
	if utf8.RuneCountInString(name) > 255 {
		name = string([]rune(name)[:255])
	}
	row, err := s.repo.CreateImport(ctx, database.CreateJiraImportParams{
		ProjectID: a.project.ID, CreatedBy: a.caller, Source: SourceCSV, Status: StatusFetching, FileName: name,
	})
	if err != nil {
		return nil, err
	}
	if err := s.store(ctx, row.ID, a.project.ID, issues, ""); err != nil {
		_ = s.repo.DeleteImport(context.WithoutCancel(ctx), row.ID)
		return nil, err
	}
	return s.GetImport(ctx, workspaceID, projectID, callerID, pgutil.UUIDToString(row.ID))
}

func (s *Service) CreateAPIImport(ctx context.Context, workspaceID, projectID, callerID string, req CreateJiraAPIImportRequest) (*JiraImportResponse, error) {
	a, err := s.manager(ctx, workspaceID, projectID, callerID)
	if err != nil {
		return nil, err
	}
	jql, err := BuildJQL(req.Query)
	if err != nil {
		return nil, ValidationError{Msg: err.Error()}
	}
	c, err := newClient(Credentials{BaseURL: req.BaseURL, Email: req.Email, Token: req.APIToken}, s.allowPrivate)
	if err != nil {
		return nil, ValidationError{Msg: err.Error()}
	}
	// Sign in now, so wrong credentials are reported right away rather than by the background job.
	checkCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	account, err := c.Check(checkCtx)
	cancel()
	if err != nil {
		return nil, ValidationError{Msg: err.Error()}
	}
	row, err := s.repo.CreateImport(ctx, database.CreateJiraImportParams{
		ProjectID: a.project.ID, CreatedBy: a.caller, Source: SourceAPI, Status: StatusFetching, BaseUrl: c.base, Query: jql,
	})
	if err != nil {
		return nil, err
	}
	id := row.ID
	jobCtx := s.track(id)
	go func() {
		defer s.untrack(id)
		issues, err := c.Search(jobCtx, jql, func(read, total int) {
			_ = s.repo.SetProgress(jobCtx, id, read, total)
		})
		if err == nil && len(issues) == 0 {
			err = errors.New("Câu truy vấn không khớp issue nào")
		}
		if err == nil {
			err = s.store(jobCtx, id, a.project.ID, issues, account)
		}
		if err != nil {
			if jobCtx.Err() != nil && s.bg.Err() == nil {
				return // deleted by the user
			}
			slog.Warn("jira: read issues", "import", pgutil.UUIDToString(id), "error", err)
			_ = s.repo.Fail(context.WithoutCancel(jobCtx), id, err.Error())
		}
	}()
	resp := importResponseFromRow(row, i18n.FromContext(ctx))
	return &resp, nil
}

func (s *Service) track(id pgtype.UUID) context.Context {
	ctx, cancel := context.WithCancel(s.bg)
	s.mu.Lock()
	s.cancels[pgutil.UUIDToString(id)] = cancel
	s.mu.Unlock()
	return ctx
}

func (s *Service) untrack(id pgtype.UUID) {
	s.mu.Lock()
	if cancel, ok := s.cancels[pgutil.UUIDToString(id)]; ok {
		cancel()
		delete(s.cancels, pgutil.UUIDToString(id))
	}
	s.mu.Unlock()
}

// DeleteImport discards an import; one still reading from Jira is stopped. A running import
// cannot be deleted: its tasks are created in one transaction that is already under way.
func (s *Service) DeleteImport(ctx context.Context, workspaceID, projectID, callerID, importID string) error {
	a, err := s.manager(ctx, workspaceID, projectID, callerID)
	if err != nil {
		return err
	}
	row, err := s.getImport(ctx, a, importID)
	if err != nil {
		return err
	}
	if row.Status == StatusImporting {
		return ErrConflict
	}
	s.untrack(row.ID)
	return s.repo.DeleteImport(ctx, row.ID)
}

func (s *Service) RunImport(ctx context.Context, workspaceID, projectID, callerID, importID string, req RunJiraImportRequest) (*JiraImportResponse, error) {
	a, err := s.manager(ctx, workspaceID, projectID, callerID)
	if err != nil {
		return nil, err
	}
	row, err := s.getImport(ctx, a, importID)
	if err != nil {
		return nil, err
	}
	switch req.ModuleBy {
	case ModuleByEpic, ModuleBySprint, ModuleByVersion, ModuleByNone:
	case "":
		req.ModuleBy = ModuleByNone
	default:
		return nil, invalid("moduleBy phải là epic, sprint, version hoặc none")
	}
	for name, st := range req.Statuses {
		if !validStatuses[st] {
			return nil, invalid("Trạng thái %q của %q không hợp lệ", st, name)
		}
	}
	for name, p := range req.Priorities {
		if p < 1 || p > 4 {
			return nil, invalid("Độ ưu tiên của %q phải từ 1 đến 4", name)
		}
	}
	members, err := s.members(ctx, a.project.ID)
	if err != nil {
		return nil, err
	}
	memberIDs := map[string]bool{}
	for _, m := range members {
		memberIDs[m.ID] = true
	}
	for key, uid := range req.People {
		if uid != "" && !memberIDs[uid] {
			return nil, invalid("Người được chọn cho %q không thuộc dự án", key)
		}
	}
	var c *client
	if req.Attachments && row.Source == SourceAPI {
		if strings.TrimSpace(req.APIToken) == "" {
			return nil, invalid("Nhập lại API token để chép tệp đính kèm")
		}
		if c, err = newClient(Credentials{BaseURL: row.BaseUrl, Email: req.Email, Token: req.APIToken}, s.allowPrivate); err != nil {
			return nil, ValidationError{Msg: err.Error()}
		}
	}
	started, err := s.repo.StartRun(ctx, row.ID)
	if err != nil {
		return nil, err
	}
	if !started {
		return nil, ErrConflict
	}
	job := importJob{
		svc: s, id: row.ID, project: a.project, caller: a.caller, baseURL: row.BaseUrl,
		req: req, members: members, client: c,
	}
	jobCtx := s.track(row.ID)
	go func() {
		defer s.untrack(row.ID)
		result, err := job.run(jobCtx)
		if err != nil {
			slog.Warn("jira: import", "import", pgutil.UUIDToString(row.ID), "error", err)
			msg := err.Error()
			var ve ValidationError
			if !errors.As(err, &ve) {
				msg = "Nhập không thành công, chưa có gì được tạo: " + msg
			}
			_ = s.repo.Fail(context.WithoutCancel(jobCtx), row.ID, msg)
			return
		}
		resJSON, _ := json.Marshal(result)
		_ = s.repo.Finish(context.WithoutCancel(jobCtx), row.ID, resJSON)
		s.broadcast(a.project.WorkspaceID, a.project.ID, a.caller)
	}()
	return s.GetImport(ctx, workspaceID, projectID, callerID, importID)
}

// broadcast tells open clients that tasks, modules and labels of the project changed.
func (s *Service) broadcast(workspaceID, projectID, actorID pgtype.UUID) {
	if s.realtime == nil {
		return
	}
	for _, t := range []string{"task.imported", "module.imported", "task_label.imported"} {
		s.realtime.Broadcast(realtime.Event{
			Type:        t,
			WorkspaceID: pgutil.UUIDToString(workspaceID),
			EntityID:    pgutil.UUIDToString(projectID),
			ActorID:     pgutil.UUIDToString(actorID),
		})
	}
}

// ---- The import itself ----

type importJob struct {
	svc     *Service
	id      pgtype.UUID
	project database.GetProjectForGitRow
	caller  pgtype.UUID
	baseURL string
	req     RunJiraImportRequest
	members []Member
	client  *client

	done, total int
	lastReport  time.Time
}

func (j *importJob) tick(ctx context.Context, n int) {
	j.done += n
	if time.Since(j.lastReport) > 700*time.Millisecond {
		j.lastReport = time.Now()
		_ = j.svc.repo.SetProgress(ctx, j.id, j.done, j.total)
	}
}

type uploaded struct {
	url, mime, name string
	size            int64
	author          *Person
	created         *time.Time
}

type plannedModule struct {
	name        string
	start, end  *time.Time
	scrum       string
	releasedAt  *time.Time
	sprint      *Sprint
	existingID  pgtype.UUID
	createdID   pgtype.UUID
	createdHere bool
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return strings.TrimSpace(string([]rune(s)[:n-1])) + "…"
}

func (j *importJob) userFor(p *Person) string {
	if p == nil {
		return ""
	}
	if uid, ok := j.req.People[p.Key]; ok {
		return uid
	}
	return suggestMember(p, j.members)
}

func (j *importJob) statusFor(is Issue) string {
	if st, ok := j.req.Statuses[is.Status]; ok {
		return st
	}
	return suggestStatus(is.Status, is.StatusCategory)
}

func (j *importJob) priorityFor(is Issue) int {
	if is.Priority == "" {
		return 2
	}
	if p, ok := j.req.Priorities[is.Priority]; ok {
		return p
	}
	return suggestPriority(is.Priority)
}

// currentSprint is the sprint an issue belongs to now: its active one, else the last listed.
func currentSprint(is Issue) *Sprint {
	if len(is.Sprints) == 0 {
		return nil
	}
	for i := range is.Sprints {
		if is.Sprints[i].State == "active" {
			return &is.Sprints[i]
		}
	}
	return &is.Sprints[len(is.Sprints)-1]
}

func sprintScrum(state string) (string, database.ModuleSprintStatus) {
	switch state {
	case "active":
		return "in_progress", database.ModuleSprintStatusActive
	case "closed":
		return "done", database.ModuleSprintStatusCompleted
	}
	return "backlog", database.ModuleSprintStatusPlanned
}

func (j *importJob) run(ctx context.Context) (*JiraImportResult, error) {
	repo := j.svc.repo
	raw, err := repo.GetImportIssues(ctx, j.id)
	if err != nil {
		return nil, err
	}
	var issues []Issue
	if err := json.Unmarshal(raw, &issues); err != nil {
		return nil, fmt.Errorf("đọc issue đã lưu: %w", err)
	}
	if len(issues) == 0 {
		return nil, invalid("Không còn issue nào để nhập. Hãy đọc lại từ Jira")
	}
	linked, err := j.svc.linked(ctx, j.project.ID)
	if err != nil {
		return nil, err
	}
	res := &JiraImportResult{}
	byKey := make(map[string]*Issue, len(issues))
	for i := range issues {
		byKey[issues[i].Key] = &issues[i]
	}
	epicMode := j.req.ModuleBy == ModuleByEpic

	// Which issues become tasks.
	var todo []*Issue
	for i := range issues {
		is := &issues[i]
		if epicMode && is.IsEpic() {
			continue
		}
		if _, ok := linked[is.Key]; ok && j.req.SkipExisting {
			res.Skipped++
			continue
		}
		todo = append(todo, is)
	}

	// The parent task of an issue, by key: in epic mode an epic is a module, not a parent.
	parentKey := func(is *Issue) string {
		p := is.ParentKey
		if p != "" && epicMode {
			if pi, ok := byKey[p]; ok && pi.IsEpic() {
				p = ""
			}
		}
		if p == "" && !epicMode && is.EpicKey != "" {
			p = is.EpicKey
		}
		if p == is.Key {
			return ""
		}
		return p
	}

	// Modules, keyed by lower-cased name.
	existingModules, err := repo.ListModules(ctx, j.project.ID)
	if err != nil {
		return nil, err
	}
	moduleByName := map[string]*plannedModule{}
	for _, m := range existingModules {
		moduleByName[strings.ToLower(strings.TrimSpace(m.Name))] = &plannedModule{name: m.Name, existingID: m.ID}
	}
	var moduleOrder []*plannedModule
	useModule := func(name string, fill func(*plannedModule)) *plannedModule {
		name = truncate(name, 255)
		if name == "" {
			return nil
		}
		k := strings.ToLower(name)
		if m, ok := moduleByName[k]; ok {
			return m
		}
		m := &plannedModule{name: name, scrum: "backlog", createdHere: true}
		if fill != nil {
			fill(m)
		}
		moduleByName[k] = m
		moduleOrder = append(moduleOrder, m)
		return m
	}
	var ownModule func(is *Issue, depth int) *plannedModule
	ownModule = func(is *Issue, depth int) *plannedModule {
		switch j.req.ModuleBy {
		case ModuleByEpic:
			epicKey := is.EpicKey
			if epicKey == "" && is.ParentKey != "" {
				if p, ok := byKey[is.ParentKey]; ok && p.IsEpic() {
					epicKey = p.Key
				}
			}
			if epicKey == "" {
				break
			}
			if epic, ok := byKey[epicKey]; ok {
				return useModule(epic.Summary, func(m *plannedModule) {
					m.start, m.end = epic.Start, epic.Due
					switch epic.StatusCategory {
					case "indeterminate":
						m.scrum = "in_progress"
					case "done":
						m.scrum = "done"
					}
				})
			}
			return useModule(epicKey, nil)
		case ModuleBySprint:
			if sp := currentSprint(*is); sp != nil {
				spCopy := *sp
				return useModule(sp.Name, func(m *plannedModule) {
					m.start, m.end = spCopy.Start, spCopy.End
					m.scrum, _ = sprintScrum(spCopy.State)
					m.sprint = &spCopy
				})
			}
		case ModuleByVersion:
			if len(is.FixVersions) > 0 {
				v := is.FixVersions[0]
				return useModule(v.Name, func(m *plannedModule) {
					if v.Released {
						m.scrum = "released"
						m.releasedAt = v.Date
						if m.releasedAt == nil {
							now := time.Now()
							m.releasedAt = &now
						}
					}
					m.end = v.Date
				})
			}
		}
		// Sub-tasks go where their parent goes.
		if p := parentKey(is); p != "" && depth < 10 {
			if pi, ok := byKey[p]; ok {
				return ownModule(pi, depth+1)
			}
		}
		return nil
	}
	taskModule := make(map[string]*plannedModule, len(todo))
	for _, is := range todo {
		if m := ownModule(is, 0); m != nil {
			taskModule[is.Key] = m
		}
	}

	// Parents before children.
	depth := map[string]int{}
	var depthOf func(key string, guard int) int
	depthOf = func(key string, guard int) int {
		if d, ok := depth[key]; ok {
			return d
		}
		is, ok := byKey[key]
		if !ok || guard > 20 {
			return 0
		}
		d := 0
		if p := parentKey(is); p != "" {
			if _, ok := byKey[p]; ok {
				d = depthOf(p, guard+1) + 1
			}
		}
		depth[key] = d
		return d
	}
	for _, is := range todo {
		depthOf(is.Key, 0)
	}
	sortIssues(todo, depth)

	// Labels.
	existingLabels, err := repo.ListLabels(ctx, j.project.ID)
	if err != nil {
		return nil, err
	}
	labelIDs := map[string]pgtype.UUID{}
	for _, l := range existingLabels {
		labelIDs[strings.ToLower(strings.TrimSpace(l.Name))] = l.ID
	}
	labelsOf := func(is *Issue) []string {
		names := is.Labels
		if j.req.ComponentsAsLabels {
			names = append(append([]string{}, names...), is.Components...)
		}
		return uniqueStrings(names)
	}

	// Attachments are copied before the transaction, so it does not wait on downloads.
	files := map[string][]uploaded{}
	attachCount := 0
	if j.req.Attachments {
		for _, is := range todo {
			attachCount += len(is.Attachments)
		}
	}
	copyFiles := j.client != nil && j.svc.storage != nil
	j.total = len(todo)
	if copyFiles {
		j.total += attachCount
	}
	_ = repo.SetProgress(ctx, j.id, 0, j.total)
	if copyFiles && attachCount > 0 {
		if files, err = j.copyAttachments(ctx, todo, res); err != nil {
			return nil, err
		}
	}

	err = repo.WithTx(ctx, func(tx Repository) error {
		for _, m := range moduleOrder {
			id, err := tx.InsertModule(ctx, database.InsertImportedModuleParams{
				ProjectID:   j.project.ID,
				Name:        m.name,
				StartDate:   pgutil.Timestamptz(m.start),
				EndDate:     pgutil.Timestamptz(m.end),
				ScrumStatus: database.ModuleScrumStatus(m.scrum),
				ReleasedAt:  pgutil.Timestamptz(m.releasedAt),
			})
			if err != nil {
				return fmt.Errorf("tạo module %q: %w", m.name, err)
			}
			m.createdID = id
			res.Modules++
			if sp := m.sprint; sp != nil && sp.Start != nil && sp.End != nil && !sp.End.Before(*sp.Start) && sp.End.Sub(*sp.Start) <= 32*24*time.Hour {
				_, status := sprintScrum(sp.State)
				if err := tx.InsertSprint(ctx, database.CreateModuleSprintParams{
					ModuleID:  id,
					Name:      truncate(sp.Name, 120),
					Goal:      sp.Goal,
					StartDate: pgtype.Date{Time: sp.Start.In(vnLoc()), Valid: true},
					EndDate:   pgtype.Date{Time: sp.End.In(vnLoc()), Valid: true},
					Status:    status,
				}); err != nil {
					return fmt.Errorf("tạo sprint %q: %w", sp.Name, err)
				}
				res.Sprints++
			}
		}

		for _, is := range todo {
			for _, name := range labelsOf(is) {
				k := strings.ToLower(name)
				if _, ok := labelIDs[k]; ok {
					continue
				}
				id, err := tx.InsertLabel(ctx, database.CreateTaskLabelParams{
					ProjectID: j.project.ID, CreatedByID: j.caller, Name: truncate(name, 255), Color: labelColor(name),
				})
				if err != nil {
					return fmt.Errorf("tạo nhãn %q: %w", name, err)
				}
				labelIDs[k] = id
				res.Labels++
			}
		}

		if len(todo) == 0 {
			return nil
		}
		last, err := tx.ReserveSequence(ctx, j.project.ID, len(todo))
		if err != nil {
			return err
		}
		seq := int(last) - len(todo) + 1
		res.FirstCode, res.LastCode = task.Code(j.project.Name, seq), task.Code(j.project.Name, int(last))

		taskIDs := make(map[string]pgtype.UUID, len(todo)+len(linked))
		for k, id := range linked {
			taskIDs[k] = id
		}
		now := time.Now()
		for _, is := range todo {
			var moduleID, parentID pgtype.UUID
			if m := taskModule[is.Key]; m != nil {
				moduleID = m.existingID
				if m.createdHere {
					moduleID = m.createdID
				}
			}
			if p := parentKey(is); p != "" {
				parentID = taskIDs[p] // created earlier (parents go first) or imported before
			}
			status := j.statusFor(*is)
			created := now
			if is.Created != nil {
				created = *is.Created
			}
			updated := created
			if is.Updated != nil && is.Updated.After(created) {
				updated = *is.Updated
			}
			var completed *time.Time
			if status == statusDone || status == statusReview {
				completed = firstTime(is.Resolved, is.Updated, &created)
			}
			start, end := is.Start, endOfDay(is.Due)
			if start != nil && end != nil && start.After(*end) {
				start = nil
			}
			creator := j.caller
			if uid := j.userFor(is.Reporter); uid != "" {
				creator = pgutil.MustUUID(uid)
			}
			refs, copied := j.attachmentRefs(is, files[is.Key])
			taskID, err := tx.InsertTask(ctx, database.InsertImportedTaskParams{
				ProjectID:        j.project.ID,
				ModuleID:         moduleID,
				CreatedByID:      creator,
				ParentID:         parentID,
				Title:            truncate(is.Summary, 255),
				Description:      j.description(is, refs, copied),
				Status:           database.TaskStatus(status),
				Priority:         int32(j.priorityFor(*is)),
				StartDate:        pgutil.Timestamptz(start),
				EndDate:          pgutil.Timestamptz(end),
				FirstCompletedAt: pgutil.Timestamptz(completed),
				Estimation:       int32(math.Ceil(float64(is.EstimateSec) / 3600)),
				SequenceNo:       int32(seq),
				CreatedAt:        pgtype.Timestamptz{Time: created, Valid: true},
				UpdatedAt:        pgtype.Timestamptz{Time: updated, Valid: true},
			})
			if err != nil {
				return fmt.Errorf("tạo task cho %s: %w", is.Key, err)
			}
			seq++
			taskIDs[is.Key] = taskID
			res.Created++
			if err := tx.UpsertIssueLink(ctx, database.UpsertJiraIssueLinkParams{ProjectID: j.project.ID, IssueKey: truncate(is.Key, 64), TaskID: taskID}); err != nil {
				return err
			}
			if uid := j.userFor(is.Assignee); uid != "" {
				if err := tx.InsertWorker(ctx, taskID, pgutil.MustUUID(uid)); err != nil {
					return err
				}
			}
			for _, name := range labelsOf(is) {
				if err := tx.AttachLabel(ctx, taskID, labelIDs[strings.ToLower(name)]); err != nil {
					return err
				}
			}
			if j.req.Comments {
				for _, c := range is.Comments {
					author := j.caller
					body := resolveAttachmentRefs(c.Body, refs, copied)
					if uid := j.userFor(c.Author); uid != "" {
						author = pgutil.MustUUID(uid)
					} else if c.Author != nil {
						body = "**" + c.Author.Name + "** (Jira)\n\n" + body
					}
					at := created
					if c.Created != nil {
						at = *c.Created
					}
					if err := tx.InsertComment(ctx, database.InsertImportedTaskCommentParams{
						TaskID: taskID, AuthorID: author, Content: body, CreatedAt: pgtype.Timestamptz{Time: at, Valid: true},
					}); err != nil {
						return fmt.Errorf("tạo bình luận cho %s: %w", is.Key, err)
					}
					res.Comments++
				}
			}
			for _, f := range files[is.Key] {
				uploader := j.caller
				if uid := j.userFor(f.author); uid != "" {
					uploader = pgutil.MustUUID(uid)
				}
				if err := tx.InsertAttachment(ctx, database.CreateEntityAttachmentParams{
					EntityType: "task", EntityID: taskID, UploaderID: uploader,
					FileName: truncate(f.name, 255), FileUrl: f.url,
					ContentType: pgutil.TextOrNull(truncate(f.mime, 100)), SizeBytes: pgutil.Int8OrNull(f.size),
				}); err != nil {
					return fmt.Errorf("lưu tệp đính kèm của %s: %w", is.Key, err)
				}
				res.Attachments++
			}
			j.tick(ctx, 1)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	_ = repo.SetProgress(ctx, j.id, j.total, j.total)
	return res, nil
}

// description is the task description: the issue's, then the attachments left on Jira, then a
// line naming the issue it came from.
func (j *importJob) description(is *Issue, refs map[string]string, copied bool) string {
	var b strings.Builder
	b.WriteString(resolveAttachmentRefs(is.Description, refs, copied))
	if !copied && j.req.Attachments && len(is.Attachments) > 0 {
		b.WriteString("\n\n**Tệp đính kèm trên Jira**\n")
		for _, a := range is.Attachments {
			fmt.Fprintf(&b, "\n- [%s](%s)", strings.ReplaceAll(a.Name, "]", `\]`), a.URL)
		}
	}
	ref := is.Key
	if j.baseURL != "" && !strings.HasPrefix(is.Key, "ROW-") {
		ref = fmt.Sprintf("[%s](%s/browse/%s)", is.Key, j.baseURL, is.Key)
	}
	footer := "Jira: " + ref
	if is.StoryPoints > 0 {
		footer += fmt.Sprintf(" · %s story points", trimFloat(is.StoryPoints))
	}
	if b.Len() > 0 {
		b.WriteString("\n\n---\n")
	}
	b.WriteString("*" + footer + "*")
	return b.String()
}

// attachmentRefs maps attachment names to where they can be opened: the copies in Kairso when
// the files were copied (copied=true), else the files on Jira.
func (j *importJob) attachmentRefs(is *Issue, files []uploaded) (map[string]string, bool) {
	refs := map[string]string{}
	if len(files) > 0 {
		for _, f := range files {
			refs[f.name] = f.url
		}
		return refs, true
	}
	for _, a := range is.Attachments {
		refs[a.Name] = a.URL
	}
	return refs, false
}

func trimFloat(f float64) string {
	s := fmt.Sprintf("%.2f", f)
	return strings.TrimRight(strings.TrimRight(s, "0"), ".")
}

// copyAttachments downloads the issues' attachments from Jira into Kairso's storage. Files that
// fail are reported as warnings rather than stopping the import.
func (j *importJob) copyAttachments(ctx context.Context, todo []*Issue, res *JiraImportResult) (map[string][]uploaded, error) {
	out := map[string][]uploaded{}
	var mu sync.Mutex
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(4)
	warn := func(msg string) {
		mu.Lock()
		defer mu.Unlock()
		if len(res.Warnings) < 50 {
			res.Warnings = append(res.Warnings, msg)
		}
	}
	for _, is := range todo {
		for _, a := range is.Attachments {
			key, a := is.Key, a
			g.Go(func() error {
				defer func() {
					mu.Lock()
					j.tick(gctx, 1)
					mu.Unlock()
				}()
				if a.Size > maxAttachmentBytes {
					warn(fmt.Sprintf("%s: bỏ qua %s (lớn hơn %d MB)", key, a.Name, maxAttachmentBytes>>20))
					return nil
				}
				u, err := j.copyOne(gctx, a)
				if err != nil {
					if gctx.Err() != nil {
						return gctx.Err()
					}
					warn(fmt.Sprintf("%s: không chép được %s (%v)", key, a.Name, err))
					return nil
				}
				mu.Lock()
				out[key] = append(out[key], u)
				mu.Unlock()
				return nil
			})
		}
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}
	return out, nil
}

func (j *importJob) copyOne(ctx context.Context, a Attachment) (uploaded, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	body, size, mime, err := j.client.Download(ctx, a.URL)
	if err != nil {
		return uploaded{}, err
	}
	defer body.Close()
	var r io.Reader = body
	if size < 0 {
		// Unknown length: read it in, refusing anything over the cap.
		data, err := io.ReadAll(io.LimitReader(body, maxAttachmentBytes+1))
		if err != nil {
			return uploaded{}, err
		}
		if len(data) > maxAttachmentBytes {
			return uploaded{}, errors.New("tệp quá lớn")
		}
		r, size = bytes.NewReader(data), int64(len(data))
	}
	if a.MimeType != "" {
		mime = a.MimeType
	}
	name := a.Name
	if name == "" {
		name = "attachment"
	}
	url, err := j.svc.storage.PutObject(ctx, storage.FileObjectName("project", pgutil.UUIDToString(j.project.ID), name), r, size, mime)
	if err != nil {
		return uploaded{}, fmt.Errorf("lưu tệp: %w", err)
	}
	return uploaded{url: url, mime: mime, name: name, size: size, author: a.Author, created: a.Created}, nil
}

// sortIssues puts parents before their children, keeping Jira's order otherwise.
func sortIssues(issues []*Issue, depth map[string]int) {
	sort.SliceStable(issues, func(a, b int) bool { return depth[issues[a].Key] < depth[issues[b].Key] })
}

func firstTime(ts ...*time.Time) *time.Time {
	for _, t := range ts {
		if t != nil {
			return t
		}
	}
	return nil
}

func vnLoc() *time.Location { return vntime.Location }

// endOfDay moves a due date given as a day (midnight) to the end of that day, as Kairso stores
// due dates.
func endOfDay(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := t.In(vnLoc())
	if v.Hour() == 0 && v.Minute() == 0 && v.Second() == 0 {
		v = time.Date(v.Year(), v.Month(), v.Day(), 23, 59, 59, 0, vnLoc())
	}
	return &v
}

// labelColor gives each new label a stable color from Kairso's label palette.
func labelColor(name string) string {
	palette := []string{"#2563eb", "#16a34a", "#d97706", "#dc2626", "#7c3aed", "#0891b2", "#db2777", "#65a30d", "#475569"}
	h := 0
	for _, r := range strings.ToLower(name) {
		h = h*31 + int(r)
	}
	if h < 0 {
		h = -h
	}
	return palette[h%len(palette)]
}
