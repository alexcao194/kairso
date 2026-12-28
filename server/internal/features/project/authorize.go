package project

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/alexcao194/kairso/internal/api/rest/middleware"
	"github.com/alexcao194/kairso/internal/features/access"
	"github.com/alexcao194/kairso/pkg/httpx"
	"github.com/alexcao194/kairso/pkg/pgutil"
	"github.com/jackc/pgx/v5"
)

// ErrProjectNotFound also answers people outside the workspace: whether the project exists is not
// for them to know.
var ErrProjectNotFound = errors.New("Không tìm thấy dự án")

// ProjectAction is what a caller wants to do with a project.
type ProjectAction int

const (
	// ActionManageMembers only checks that the caller may know of the project; the member methods
	// check the permission itself.
	ActionManageMembers ProjectAction = iota
	// ActionOpen: read the project and use its links, notes and files. Members of the project, the
	// people ListProjects shows it to.
	ActionOpen
	// ActionEdit: project admins and holders, workspace admins and holders.
	ActionEdit
	// ActionDelete: project holders, workspace admins and holders.
	ActionDelete
)

// AuthorizeProject checks that callerID may do action. workspaceID is the one in the route, empty
// when the route has none; the project must belong to it.
func (s *service) AuthorizeProject(ctx context.Context, workspaceID, projectID, callerID string, action ProjectAction) error {
	if _, err := pgutil.ParseUUID(projectID); err != nil {
		return ErrProjectNotFound
	}
	pctx, err := s.repo.GetProjectContext(ctx, projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrProjectNotFound
	}
	if err != nil {
		return err
	}
	if workspaceID != "" {
		wid, err := pgutil.ParseUUID(workspaceID)
		if err != nil || pgutil.UUIDToString(wid) != pctx.WorkspaceID {
			return ErrProjectNotFound
		}
	}
	workspace, err := s.repo.GetCallerAccess(ctx, pctx.WorkspaceID, callerID)
	if err != nil {
		return err
	}
	// Someone removed from the workspace may still have a project_users row; it opens nothing.
	if !workspace.IsMember() {
		return ErrProjectNotFound
	}
	role, err := s.repo.GetProjectMemberRole(ctx, projectID, callerID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	manager := workspace.Role == access.RoleHolder || workspace.Role == access.RoleAdmin
	allowed := false
	switch action {
	case ActionManageMembers:
		allowed = true
	case ActionOpen:
		if role == "" {
			return fmt.Errorf("%w: bạn không thuộc dự án này", ErrForbidden)
		}
		allowed = true
	case ActionEdit:
		allowed = manager || role == ProjectRoleHolder || role == ProjectRoleAdmin
	case ActionDelete:
		allowed = manager || role == ProjectRoleHolder
	}
	if !allowed {
		return ErrForbidden
	}
	return nil
}

// authorize returns the caller when they may do action on the route's project, or writes the error.
func (h *Handler) authorize(w http.ResponseWriter, r *http.Request, action ProjectAction) (string, bool) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return "", false
	}
	err := h.svc.AuthorizeProject(r.Context(), r.PathValue("workspaceId"), r.PathValue("projectId"), callerID, action)
	switch {
	case err == nil:
		return callerID, true
	case errors.Is(err, ErrProjectNotFound):
		httpx.Error(w, http.StatusNotFound, err.Error())
	case errors.Is(err, ErrForbidden):
		httpx.Error(w, http.StatusForbidden, err.Error())
	default:
		httpx.Error(w, http.StatusInternalServerError, fmt.Sprintf("Không kiểm tra được quyền: %s", err.Error()))
	}
	return "", false
}

// itemNotFound answers for a link, note or file that is not in the route's project.
func itemNotFound(w http.ResponseWriter, err error) bool {
	if !errors.Is(err, pgx.ErrNoRows) {
		return false
	}
	httpx.Error(w, http.StatusNotFound, "Không tìm thấy dữ liệu")
	return true
}
