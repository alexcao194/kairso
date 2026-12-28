package project

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/alexcao194/kairso/internal/api/rest/middleware"
	"github.com/alexcao194/kairso/internal/database"
	"github.com/alexcao194/kairso/internal/features/access"
	"github.com/alexcao194/kairso/internal/features/history"
	"github.com/alexcao194/kairso/pkg/httpx"
	"github.com/alexcao194/kairso/pkg/pgutil"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// Moving a project, with everything in it, to another workspace.

var (
	ErrTransferNotFound      = errors.New("Không tìm thấy dự án")
	ErrTransferForbidden     = errors.New("Bạn phải là chủ hoặc quản trị viên của cả hai workspace")
	ErrTransferSameWorkspace = errors.New("Dự án đã ở workspace này")
	ErrTransferTargetNeeded  = errors.New("Hãy chọn workspace đích")
)

// TransferIDs are the parsed IDs of a transfer.
type TransferIDs struct {
	Project, Source, Target pgtype.UUID
}

// checkTransfer lets holders and admins of both workspaces move a project between them.
func (s *service) checkTransfer(ctx context.Context, repo Repository, sourceID, projectID, targetID, callerID string) (TransferIDs, error) {
	var ids TransferIDs
	if strings.TrimSpace(targetID) == "" {
		return ids, ErrTransferTargetNeeded
	}
	var err1, err2, err3 error
	ids.Project, err1 = pgutil.ParseUUID(projectID)
	ids.Source, err2 = pgutil.ParseUUID(sourceID)
	ids.Target, err3 = pgutil.ParseUUID(targetID)
	if errors.Join(err1, err2, err3) != nil {
		return ids, ErrTransferNotFound
	}
	// Permission first: whether the project exists is not for outsiders to know.
	for _, ws := range []string{sourceID, targetID} {
		g, err := repo.GetCallerAccess(ctx, ws, callerID)
		if err != nil {
			return ids, err
		}
		if g.Role != access.RoleHolder && g.Role != access.RoleAdmin {
			return ids, ErrTransferForbidden
		}
	}
	project, err := repo.LockProject(ctx, ids.Project)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && project.WorkspaceID != ids.Source) {
		return ids, ErrTransferNotFound
	}
	if err != nil {
		return ids, err
	}
	if ids.Source == ids.Target {
		return ids, ErrTransferSameWorkspace
	}
	return ids, nil
}

func (s *service) ListTransferTargets(ctx context.Context, sourceID, callerID string) ([]TransferTargetResponse, error) {
	return s.repo.ListTransferTargets(ctx, sourceID, callerID)
}

// PreviewTransfer says what moves and who loses access, before anything changes.
func (s *service) PreviewTransfer(ctx context.Context, sourceID, projectID, targetID, callerID string) (*ProjectTransferPreviewResponse, error) {
	ids, err := s.checkTransfer(ctx, s.repo, sourceID, projectID, targetID, callerID)
	if err != nil {
		return nil, err
	}
	return s.repo.TransferPreview(ctx, ids)
}

func (s *service) TransferProject(ctx context.Context, sourceID, projectID, targetID, callerID string) (*ProjectResponse, error) {
	var (
		result  ProjectResponse
		target  string
		leaving []ProjectMemberResponse
		members []ProjectMemberResponse
	)
	err := s.repo.ExecTx(ctx, func(tx Repository) error {
		ids, err := s.checkTransfer(ctx, tx, sourceID, projectID, targetID, callerID)
		if err != nil {
			return err
		}
		preview, err := tx.TransferPreview(ctx, ids)
		if err != nil {
			return err
		}
		leaving = preview.LeavingMembers
		if err := renumberTakenQuotes(ctx, tx, ids); err != nil {
			return err
		}
		result, target, err = tx.MoveProject(ctx, ids, callerID)
		if err != nil {
			return err
		}
		if members, err = tx.ListProjectMemberRoles(ctx, ids.Project); err != nil {
			return err
		}
		// The holder may have stayed behind.
		for _, m := range members {
			if m.Role == ProjectRoleHolder {
				return nil
			}
		}
		_, err = tx.AddProjectMember(ctx, projectID, callerID, ProjectRoleHolder)
		return err
	})
	if err != nil {
		return nil, err
	}

	s.broadcast(ctx, sourceID, "project.deleted", projectID, callerID, nil)
	s.broadcast(ctx, targetID, "project.created", projectID, callerID, result)
	for _, m := range leaving {
		s.notifyTransfer(ctx, m.UserID, callerID, sourceID, "", result.Name, target)
	}
	for _, m := range members {
		s.notifyTransfer(ctx, m.UserID, callerID, targetID, projectID, result.Name, target)
	}
	return &result, nil
}

// notifyTransfer tells a member where the project went. The move is done by then, so a failure is
// only logged. projectID is empty for people who can no longer open the project.
func (s *service) notifyTransfer(ctx context.Context, userID, callerID, workspaceID, projectID, projectName, target string) {
	if s.publisher == nil || userID == callerID {
		return
	}
	if err := s.publisher.PublishProjectNotification(ctx, ProjectNotificationEvent{
		Type: NotificationTypeProjectTransferred, RecipientID: userID, WorkspaceID: workspaceID,
		ProjectID: projectID, ProjectName: projectName, WorkspaceName: target,
	}); err != nil {
		slog.WarnContext(ctx, "project transfer notification", "error", err)
	}
}

// renumberTakenQuotes adds a suffix to the quotes whose number the target already uses, so the
// original number still shows. Versions of a quote share their number and change together.
func renumberTakenQuotes(ctx context.Context, tx Repository, ids TransferIDs) error {
	taken, err := tx.ListTakenQuoteNumbers(ctx, ids)
	if err != nil {
		return err
	}
	for _, number := range taken {
		for n := 2; ; n++ {
			next := fmt.Sprintf("%s-%d", number, n)
			exists, err := tx.QuoteNumberExists(ctx, ids, next)
			if err != nil {
				return err
			}
			if exists {
				continue
			}
			if err := tx.RenumberProjectQuote(ctx, ids, number, next); err != nil {
				return err
			}
			break
		}
	}
	return nil
}

func (r *repository) LockProject(ctx context.Context, projectID pgtype.UUID) (database.Project, error) {
	return r.queries.GetProjectByIDForUpdate(ctx, projectID)
}

func (r *repository) ListTransferTargets(ctx context.Context, sourceID, callerID string) ([]TransferTargetResponse, error) {
	source, err := pgutil.ParseUUID(sourceID)
	if err != nil {
		return nil, err
	}
	caller, err := pgutil.ParseUUID(callerID)
	if err != nil {
		return nil, err
	}
	rows, err := r.queries.ListTransferTargets(ctx, database.ListTransferTargetsParams{UserID: caller, SourceID: source})
	if err != nil {
		return nil, err
	}
	return transferTargetsFromRows(rows), nil
}

func (r *repository) TransferPreview(ctx context.Context, ids TransferIDs) (*ProjectTransferPreviewResponse, error) {
	sum, err := r.queries.ProjectTransferSummary(ctx, database.ProjectTransferSummaryParams{ProjectID: ids.Project, TargetID: ids.Target})
	if err != nil {
		return nil, err
	}
	folders, err := r.queries.ListProjectFolderTree(ctx, ids.Project)
	if err != nil {
		return nil, err
	}
	files, err := r.queries.CountFilesInFolders(ctx, folders)
	if err != nil {
		return nil, err
	}
	leaving, err := r.queries.ListProjectMembersOutsideWorkspace(ctx, database.ListProjectMembersOutsideWorkspaceParams{ProjectID: ids.Project, TargetID: ids.Target})
	if err != nil {
		return nil, err
	}
	resp := projectTransferPreviewResponse(sum, files, leaving)
	return &resp, nil
}

// MoveProject moves the project's rows and returns it with the target workspace's name.
func (r *repository) MoveProject(ctx context.Context, ids TransferIDs, callerID string) (ProjectResponse, string, error) {
	fail := func(err error) (ProjectResponse, string, error) { return ProjectResponse{}, "", err }
	q := r.queries
	caller, err := pgutil.ParseUUID(callerID)
	if err != nil {
		return fail(err)
	}
	from, err := q.GetActiveWorkspaceName(ctx, ids.Source)
	if err != nil {
		return fail(err)
	}
	to, err := q.GetActiveWorkspaceName(ctx, ids.Target)
	if err != nil {
		return fail(err)
	}
	row, err := q.SetProjectWorkspace(ctx, database.SetProjectWorkspaceParams{TargetID: ids.Target, ProjectID: ids.Project})
	if err != nil {
		return fail(err)
	}
	folders, err := q.ListProjectFolderTree(ctx, ids.Project)
	if err != nil {
		return fail(err)
	}
	for _, step := range []func() error{
		func() error {
			return q.MoveFilesToWorkspace(ctx, database.MoveFilesToWorkspaceParams{TargetID: ids.Target, Folders: folders})
		},
		func() error {
			return q.MoveFoldersToWorkspace(ctx, database.MoveFoldersToWorkspaceParams{TargetID: ids.Target, Folders: folders})
		},
		func() error {
			return q.MoveMeetingsToWorkspace(ctx, database.MoveMeetingsToWorkspaceParams{TargetID: ids.Target, ProjectID: ids.Project})
		},
		func() error {
			return q.MoveGitConnectionToWorkspace(ctx, database.MoveGitConnectionToWorkspaceParams{TargetID: ids.Target, ProjectID: ids.Project})
		},
		func() error {
			return q.MoveNotificationsToWorkspace(ctx, database.MoveNotificationsToWorkspaceParams{TargetID: ids.Target, SourceID: ids.Source, ProjectID: ids.Project})
		},
		func() error {
			return q.CopyQuoteCustomers(ctx, database.CopyQuoteCustomersParams{TargetID: ids.Target, ProjectID: ids.Project})
		},
		func() error {
			return q.MoveQuotesToWorkspace(ctx, database.MoveQuotesToWorkspaceParams{TargetID: ids.Target, ProjectID: ids.Project})
		},
		func() error {
			return q.RaiseQuoteCounters(ctx, database.RaiseQuoteCountersParams{TargetID: ids.Target, ProjectID: ids.Project})
		},
		func() error {
			return q.DeleteProjectMembersOutsideWorkspace(ctx, database.DeleteProjectMembersOutsideWorkspaceParams{ProjectID: ids.Project, TargetID: ids.Target})
		},
		func() error {
			return history.Insert(ctx, q, "project", pgutil.UUIDToString(ids.Project), caller, "workspace", &from, &to)
		},
	} {
		if err := step(); err != nil {
			return fail(err)
		}
	}
	return projectResponseFromDatabaseProject(row), to, nil
}

func (r *repository) ListProjectMemberRoles(ctx context.Context, projectID pgtype.UUID) ([]ProjectMemberResponse, error) {
	rows, err := r.queries.ListProjectMemberRoles(ctx, projectID)
	if err != nil {
		return nil, err
	}
	return projectMembersFromRoles(projectID, rows), nil
}

func (r *repository) ListTakenQuoteNumbers(ctx context.Context, ids TransferIDs) ([]string, error) {
	return r.queries.ListTakenQuoteNumbers(ctx, database.ListTakenQuoteNumbersParams{ProjectID: ids.Project, TargetID: ids.Target})
}

func (r *repository) QuoteNumberExists(ctx context.Context, ids TransferIDs, number string) (bool, error) {
	return r.queries.QuoteNumberExists(ctx, database.QuoteNumberExistsParams{Number: number, TargetID: ids.Target, ProjectID: ids.Project})
}

func (r *repository) RenumberProjectQuote(ctx context.Context, ids TransferIDs, from, to string) error {
	return r.queries.RenumberProjectQuote(ctx, database.RenumberProjectQuoteParams{NewNumber: to, ProjectID: ids.Project, OldNumber: from})
}

// @Summary List Workspaces a Project Can Move To
// @Description The other workspaces where the caller is holder or admin; empty unless the caller is one here too.
// @Tags Projects
// @Produce json
// @Security BearerAuth
// @Param workspaceId path string true "Workspace ID"
// @Success 200 {object} TransferTargetsResponse
// @Router /v1/workspaces/{workspaceId}/project-transfer-targets [get]
func (h *Handler) ListTransferTargets(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	items, err := h.svc.ListTransferTargets(r.Context(), r.PathValue("workspaceId"), callerID)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, fmt.Sprintf("Không thể lấy danh sách workspace: %s", err.Error()))
		return
	}
	httpx.JSON(w, http.StatusOK, TransferTargetsResponse{Items: items})
}

// @Summary Preview Moving a Project to Another Workspace
// @Description What moves with the project and which members lose access because they are not in the target workspace. Changes nothing. Caller must be holder or admin of both workspaces.
// @Tags Projects
// @Produce json
// @Security BearerAuth
// @Param workspaceId path string true "Workspace ID"
// @Param projectId path string true "Project ID"
// @Param targetWorkspaceId query string true "Target workspace ID"
// @Success 200 {object} ProjectTransferPreviewResponse
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/projects/{projectId}/transfer [get]
func (h *Handler) PreviewTransfer(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	resp, err := h.svc.PreviewTransfer(r.Context(), r.PathValue("workspaceId"), r.PathValue("projectId"), r.URL.Query().Get("targetWorkspaceId"), callerID)
	if err != nil {
		transferError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// @Summary Move a Project to Another Workspace
// @Description Moves the project with its modules, tasks, files, meeting minutes, quotes and Git connection. Members who are not in the target workspace leave the project; a quote whose number is taken there gets a suffix. Caller must be holder or admin of both workspaces.
// @Tags Projects
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param workspaceId path string true "Workspace ID"
// @Param projectId path string true "Project ID"
// @Param request body TransferProjectRequest true "Target workspace"
// @Success 200 {object} ProjectResponse
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/projects/{projectId}/transfer [post]
func (h *Handler) TransferProject(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	var req TransferProjectRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, fmt.Sprintf("Nội dung yêu cầu không hợp lệ: %s", err.Error()))
		return
	}
	resp, err := h.svc.TransferProject(r.Context(), r.PathValue("workspaceId"), r.PathValue("projectId"), req.TargetWorkspaceID, callerID)
	if err != nil {
		transferError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

func transferError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrTransferForbidden):
		httpx.Error(w, http.StatusForbidden, err.Error())
	case errors.Is(err, ErrTransferNotFound):
		httpx.Error(w, http.StatusNotFound, err.Error())
	case errors.Is(err, ErrTransferSameWorkspace), errors.Is(err, ErrTransferTargetNeeded):
		httpx.Error(w, http.StatusBadRequest, err.Error())
	default:
		httpx.Error(w, http.StatusInternalServerError, fmt.Sprintf("Không thể chuyển dự án: %s", err.Error()))
	}
}
