package gitint

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/alexcao194/kairso/internal/database"
	"github.com/alexcao194/kairso/internal/features/task"
	"github.com/alexcao194/kairso/internal/i18n"
	"github.com/alexcao194/kairso/pkg/pagination"
	"github.com/alexcao194/kairso/pkg/pgutil"
	"github.com/alexcao194/kairso/pkg/randtoken"
	"github.com/alexcao194/kairso/pkg/realtime"
	"github.com/jackc/pgx/v5/pgtype"
)

var (
	ErrForbidden = errors.New("Bạn không có quyền thực hiện thao tác này")
	ErrNotFound  = errors.New("Không tìm thấy kết nối Git")
)

type ValidationError struct{ Msg string }

func (e ValidationError) Error() string { return e.Msg }

func invalid(format string, a ...any) error { return ValidationError{Msg: fmt.Sprintf(format, a...)} }

// TaskUpdater changes tasks through the task service, so status changes made by webhooks keep
// their history, notifications, realtime events and outgoing webhooks.
type TaskUpdater interface {
	UpdateTask(ctx context.Context, taskID, callerID string, req task.UpdateTaskRequest) (*task.TaskResponse, error)
	GetTask(ctx context.Context, taskID string) (*task.TaskResponse, error)
}

type Service struct {
	repo     Repository
	tasks    TaskUpdater
	notifier task.NotificationPublisher
	realtime realtime.Broadcaster
}

func NewService(repo Repository, tasks TaskUpdater, notifier task.NotificationPublisher) *Service {
	return &Service{repo: repo, tasks: tasks, notifier: notifier}
}

func (s *Service) SetRealtime(rt realtime.Broadcaster) { s.realtime = rt }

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

// access checks the project belongs to the workspace and the caller is a member of it.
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
	if a.canManage, err = s.repo.CanManageProject(ctx, pid, a.caller); err != nil {
		return a, err
	}
	return a, nil
}

func (s *Service) manager(ctx context.Context, workspaceID, projectID, callerID string) (projectAccess, error) {
	a, err := s.access(ctx, workspaceID, projectID, callerID)
	if err != nil {
		return a, err
	}
	if !a.canManage {
		return a, ErrForbidden
	}
	return a, nil
}

func (s *Service) GetConnection(ctx context.Context, workspaceID, projectID, callerID string) (*ConnectionResponse, error) {
	a, err := s.access(ctx, workspaceID, projectID, callerID)
	if err != nil {
		return nil, err
	}
	prefix := task.CodePrefix(a.project.Name)
	c, ok, err := s.repo.GetConnectionByProject(ctx, a.project.ID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return &ConnectionResponse{ProjectID: projectID, CanManage: a.canManage, TaskCodePrefix: prefix,
			RuleMROpenedReview: true, RuleMRMergedDone: true, RulePipelineFailedNotify: true,
			RulePushInProgress: true, RuleMRClosedInProgress: true}, nil
	}
	resp := connectionResponse(c, prefix, a.canManage)
	resp.LastError = i18n.Translate(i18n.FromContext(ctx), resp.LastError)
	return &resp, nil
}

func resolveRepo(req ConnectionRequest) (RepoRef, error) {
	provider := strings.ToLower(strings.TrimSpace(req.Provider))
	if provider != "" && !ValidProvider(provider) {
		return RepoRef{}, invalid("provider phải là gitlab hoặc github")
	}
	if strings.TrimSpace(req.BaseURL) != "" || strings.TrimSpace(req.RepoPath) != "" {
		base, err := NormalizeBaseURL(req.BaseURL)
		if err != nil {
			return RepoRef{}, ValidationError{Msg: err.Error()}
		}
		if provider == "" {
			provider = providerForHost(base)
		}
		path, err := NormalizeRepoPath(req.RepoPath, provider)
		if err != nil {
			return RepoRef{}, ValidationError{Msg: err.Error()}
		}
		return RepoRef{Provider: provider, BaseURL: base, Path: path}, nil
	}
	ref, err := ParseRepoURL(req.RepoURL, provider)
	if err != nil {
		return RepoRef{}, ValidationError{Msg: err.Error()}
	}
	return ref, nil
}

func boolOr(v *bool, def bool) bool {
	if v == nil {
		return def
	}
	return *v
}

func (s *Service) SaveConnection(ctx context.Context, workspaceID, projectID, callerID string, req ConnectionRequest) (*ConnectionResponse, error) {
	a, err := s.manager(ctx, workspaceID, projectID, callerID)
	if err != nil {
		return nil, err
	}
	repo, err := resolveRepo(req)
	if err != nil {
		return nil, err
	}
	branch := strings.TrimSpace(req.MergeBranch)
	if len(branch) > 255 {
		return nil, invalid("Tên nhánh tối đa 255 ký tự")
	}
	cur, exists, err := s.repo.GetConnectionByProject(ctx, a.project.ID)
	if err != nil {
		return nil, err
	}
	secret := cur.Secret
	if !exists {
		if secret, err = randtoken.Generate(24); err != nil {
			return nil, err
		}
	}
	defEnabled, defReview, defDone, defNotify, defPush, defClosed := true, true, true, true, true, true
	if exists {
		defEnabled, defReview, defDone, defNotify = cur.Enabled, cur.RuleMrOpenedReview, cur.RuleMrMergedDone, cur.RulePipelineFailedNotify
		defPush, defClosed = cur.RulePushInProgress, cur.RuleMrClosedInProgress
	}
	c, err := s.repo.UpsertConnection(ctx, database.UpsertGitConnectionParams{
		WorkspaceID:              a.project.WorkspaceID,
		ProjectID:                a.project.ID,
		Provider:                 repo.Provider,
		BaseUrl:                  repo.BaseURL,
		RepoPath:                 repo.Path,
		Secret:                   secret,
		Enabled:                  boolOr(req.Enabled, defEnabled),
		MergeBranch:              branch,
		RuleMrOpenedReview:       boolOr(req.RuleMROpenedReview, defReview),
		RuleMrMergedDone:         boolOr(req.RuleMRMergedDone, defDone),
		RulePipelineFailedNotify: boolOr(req.RulePipelineFailedNotify, defNotify),
		RulePushInProgress:       boolOr(req.RulePushInProgress, defPush),
		RuleMrClosedInProgress:   boolOr(req.RuleMRClosedInProgress, defClosed),
		CreatedBy:                a.caller,
	})
	if err != nil {
		return nil, err
	}
	s.broadcastConnection(c, callerID)
	resp := connectionResponse(c, task.CodePrefix(a.project.Name), true)
	return &resp, nil
}

func (s *Service) DeleteConnection(ctx context.Context, workspaceID, projectID, callerID string) error {
	a, err := s.manager(ctx, workspaceID, projectID, callerID)
	if err != nil {
		return err
	}
	n, err := s.repo.DeleteConnection(ctx, a.project.ID)
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	s.broadcast(pgutil.UUIDToString(a.project.WorkspaceID), "git.connection_deleted", projectID, callerID, nil)
	return nil
}

func (s *Service) RegenerateSecret(ctx context.Context, workspaceID, projectID, callerID string) (*ConnectionResponse, error) {
	a, err := s.manager(ctx, workspaceID, projectID, callerID)
	if err != nil {
		return nil, err
	}
	secret, err := randtoken.Generate(24)
	if err != nil {
		return nil, err
	}
	c, ok, err := s.repo.UpdateSecret(ctx, a.project.ID, secret)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrNotFound
	}
	resp := connectionResponse(c, task.CodePrefix(a.project.Name), true)
	return &resp, nil
}

func (s *Service) ListDeliveries(ctx context.Context, workspaceID, projectID, callerID string) ([]DeliveryResponse, error) {
	a, err := s.manager(ctx, workspaceID, projectID, callerID)
	if err != nil {
		return nil, err
	}
	c, ok, err := s.repo.GetConnectionByProject(ctx, a.project.ID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return []DeliveryResponse{}, nil
	}
	rows, err := s.repo.ListDeliveries(ctx, c.ID)
	if err != nil {
		return nil, err
	}
	out := make([]DeliveryResponse, 0, len(rows))
	for _, d := range rows {
		resp := deliveryResponse(d)
		resp.Message = i18n.Translate(i18n.FromContext(ctx), resp.Message) // kept in Vietnamese
		out = append(out, resp)
	}
	return out, nil
}

// ListConnections lists the workspace's connected projects, for any workspace member.
func (s *Service) ListConnections(ctx context.Context, workspaceID, callerID string) ([]ConnectionSummary, error) {
	ws, err := parseID(workspaceID, "workspaceId")
	if err != nil {
		return nil, err
	}
	caller, err := parseID(callerID, "userId")
	if err != nil {
		return nil, err
	}
	member, err := s.repo.IsWorkspaceMember(ctx, ws, caller)
	if err != nil {
		return nil, err
	}
	if !member {
		return nil, ErrForbidden
	}
	rows, err := s.repo.ListConnections(ctx, ws)
	if err != nil {
		return nil, err
	}
	out := make([]ConnectionSummary, 0, len(rows))
	for _, c := range rows {
		resp := connectionSummary(c)
		resp.LastError = i18n.Translate(i18n.FromContext(ctx), resp.LastError)
		out = append(out, resp)
	}
	return out, nil
}

var eventKinds = map[string]bool{KindPush: true, KindMergeRequest: true, KindPipeline: true}

func (s *Service) ListEvents(ctx context.Context, workspaceID, projectID, callerID string, f ListGitEventsParams, p pagination.Params) (pagination.Response[GitEventResponse], error) {
	a, err := s.access(ctx, workspaceID, projectID, callerID)
	if err != nil {
		return pagination.Response[GitEventResponse]{}, err
	}
	if f.Kind != "" && !eventKinds[f.Kind] {
		return pagination.Response[GitEventResponse]{}, invalid("kind phải là push, merge_request hoặc pipeline")
	}
	rows, err := s.repo.ListEvents(ctx, database.ListGitEventsParams{
		ProjectID: a.project.ID, Kind: f.Kind, Author: f.Author, Ref: f.Ref,
		RowOffset: int32(p.Offset()), RowLimit: int32(p.LimitWithMore()),
	})
	if err != nil {
		return pagination.Response[GitEventResponse]{}, err
	}
	hasMore := pagination.Process(&rows, p.Limit)
	items := make([]GitEventResponse, 0, len(rows))
	for _, e := range rows {
		items = append(items, gitEventResponse(e))
	}
	return pagination.NewResponse(items, hasMore, p.Page, p.Limit), nil
}

func (s *Service) EventSummary(ctx context.Context, workspaceID, projectID, callerID string) (*GitEventSummaryResponse, error) {
	a, err := s.access(ctx, workspaceID, projectID, callerID)
	if err != nil {
		return nil, err
	}
	sum, err := s.repo.EventSummary(ctx, a.project.ID)
	if err != nil {
		return nil, err
	}
	filters, err := s.repo.EventFilters(ctx, a.project.ID)
	if err != nil {
		return nil, err
	}
	resp := &GitEventSummaryResponse{
		OpenMergeRequests: int(sum.OpenMrs), MergedThisWeek: int(sum.MergedWeek), FailingPipelines: int(sum.FailingPipelines),
		Authors: []string{}, Refs: []string{},
	}
	for _, f := range filters {
		if f.Field == "author" {
			resp.Authors = append(resp.Authors, f.Value)
		} else {
			resp.Refs = append(resp.Refs, f.Value)
		}
	}
	return resp, nil
}

func (s *Service) ListTaskLinks(ctx context.Context, taskID, callerID string) ([]TaskGitLinkResponse, error) {
	tid, err := parseID(taskID, "taskId")
	if err != nil {
		return nil, err
	}
	caller, err := parseID(callerID, "userId")
	if err != nil {
		return nil, err
	}
	pid, ok, err := s.repo.GetTaskProject(ctx, tid)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New("Không tìm thấy task")
	}
	member, err := s.repo.IsProjectMember(ctx, pid, caller)
	if err != nil {
		return nil, err
	}
	if !member {
		return nil, ErrForbidden
	}
	rows, err := s.repo.ListLinks(ctx, tid)
	if err != nil {
		return nil, err
	}
	out := make([]TaskGitLinkResponse, 0, len(rows))
	for _, l := range rows {
		out = append(out, taskGitLinkResponse(l))
	}
	return out, nil
}

func (s *Service) broadcast(workspaceID, eventType, entityID, actorID string, entity any) {
	if s.realtime == nil || workspaceID == "" {
		return
	}
	s.realtime.Broadcast(realtime.Event{Type: eventType, WorkspaceID: workspaceID, EntityID: entityID, ActorID: actorID, Entity: entity})
}

func (s *Service) broadcastConnection(c database.GitConnection, actorID string) {
	s.broadcast(pgutil.UUIDToString(c.WorkspaceID), "git.connection_updated", pgutil.UUIDToString(c.ProjectID), actorID, nil)
}
