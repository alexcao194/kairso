package gitint

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/alexcao194/kairso/internal/api/rest/middleware"
	"github.com/alexcao194/kairso/pkg/httpx"
	"github.com/alexcao194/kairso/pkg/pagination"
)

// maxWebhookBody caps a webhook payload; pushes with many commits stay well below it.
const maxWebhookBody = 5 << 20

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux, authMid *middleware.AuthMiddleware) {
	mux.HandleFunc("GET /v1/workspaces/{workspaceId}/git", authMid.Handle(h.ListConnections))
	mux.HandleFunc("GET /v1/workspaces/{workspaceId}/projects/{projectId}/git", authMid.Handle(h.GetConnection))
	mux.HandleFunc("PUT /v1/workspaces/{workspaceId}/projects/{projectId}/git", authMid.Handle(h.SaveConnection))
	mux.HandleFunc("DELETE /v1/workspaces/{workspaceId}/projects/{projectId}/git", authMid.Handle(h.DeleteConnection))
	mux.HandleFunc("POST /v1/workspaces/{workspaceId}/projects/{projectId}/git/regenerate-secret", authMid.Handle(h.RegenerateSecret))
	mux.HandleFunc("GET /v1/workspaces/{workspaceId}/projects/{projectId}/git/deliveries", authMid.Handle(h.ListDeliveries))
	mux.HandleFunc("GET /v1/workspaces/{workspaceId}/projects/{projectId}/git-events", authMid.Handle(h.ListEvents))
	mux.HandleFunc("GET /v1/workspaces/{workspaceId}/projects/{projectId}/git-events/summary", authMid.Handle(h.EventSummary))
	mux.HandleFunc("GET /v1/tasks/{taskId}/git-links", authMid.Handle(h.ListTaskLinks))
}

// RegisterPublicRoutes mounts the endpoints the git hosts call. They are authenticated by the
// connection's secret: GitLab sends it in X-Gitlab-Token, GitHub signs the body with it.
func (h *Handler) RegisterPublicRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /public/git/{connectionId}/{provider}", h.Webhook)
}

func writeErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrForbidden):
		httpx.Error(w, http.StatusForbidden, err.Error())
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, err.Error())
	default:
		var ve ValidationError
		if errors.As(err, &ve) {
			httpx.Error(w, http.StatusBadRequest, ve.Error())
			return
		}
		httpx.Error(w, http.StatusInternalServerError, "Lỗi máy chủ: "+err.Error())
	}
}

// @Summary Git webhook
// @Description Endpoint the git host calls. provider=gitlab: Push, Merge request and Pipeline events, authenticated by the connection secret in X-Gitlab-Token. provider=github: push, pull_request, workflow_run and ping events, authenticated by X-Hub-Signature-256 (HMAC-SHA256 of the body with the secret).
// @Tags Git
// @Accept json
// @Produce json
// @Param connectionId path string true "Connection ID"
// @Param provider path string true "gitlab | github"
// @Param X-Gitlab-Token header string false "GitLab: connection secret"
// @Param X-Hub-Signature-256 header string false "GitHub: sha256=<hex HMAC of the body>"
// @Param X-GitHub-Event header string false "GitHub: event name"
// @Success 200 {object} WebhookResult
// @Failure 401 {object} WebhookResult
// @Failure 404 {object} WebhookResult
// @Failure 422 {object} WebhookResult
// @Router /public/git/{connectionId}/{provider} [post]
func (h *Handler) Webhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxWebhookBody))
	if err != nil {
		httpx.JSON(w, http.StatusRequestEntityTooLarge, WebhookResult{Message: "Nội dung quá lớn"})
		return
	}
	// GitLab and GitHub give up after 10s; finish the work even if they disconnect first.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 9*time.Second)
	defer cancel()
	status, msg := h.svc.HandleWebhook(ctx, WebhookRequest{
		Provider:     r.PathValue("provider"),
		ConnectionID: r.PathValue("connectionId"),
		Token:        r.Header.Get("X-Gitlab-Token"),
		Signature:    r.Header.Get("X-Hub-Signature-256"),
		Event:        r.Header.Get("X-GitHub-Event"),
		Body:         body,
	})
	httpx.JSON(w, status, WebhookResult{Message: msg})
}

// @Summary List Git connections
// @Description Projects of the workspace connected to a GitLab or GitHub repository
// @Tags Git
// @Security BearerAuth
// @Produce json
// @Param workspaceId path string true "Workspace ID"
// @Success 200 {array} ConnectionSummary
// @Failure 403 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/git [get]
func (h *Handler) ListConnections(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	resp, err := h.svc.ListConnections(r.Context(), r.PathValue("workspaceId"), callerID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// @Summary Get a project's Git connection
// @Description connected=false when the project has no repository. The secret is only returned to project managers.
// @Tags Git
// @Security BearerAuth
// @Produce json
// @Param workspaceId path string true "Workspace ID"
// @Param projectId path string true "Project ID"
// @Success 200 {object} ConnectionResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/projects/{projectId}/git [get]
func (h *Handler) GetConnection(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	resp, err := h.svc.GetConnection(r.Context(), r.PathValue("workspaceId"), r.PathValue("projectId"), callerID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// @Summary Connect or update a project's Git repository
// @Description Give repoUrl (HTTPS or SSH clone URL) or baseUrl + repoPath; provider (gitlab | github) is guessed from the host when omitted. A secret is generated on first connect. Project managers only.
// @Tags Git
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param workspaceId path string true "Workspace ID"
// @Param projectId path string true "Project ID"
// @Param body body ConnectionRequest true "Connection"
// @Success 200 {object} ConnectionResponse
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/projects/{projectId}/git [put]
func (h *Handler) SaveConnection(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	var req ConnectionRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "Nội dung yêu cầu không hợp lệ")
		return
	}
	resp, err := h.svc.SaveConnection(r.Context(), r.PathValue("workspaceId"), r.PathValue("projectId"), callerID, req)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// @Summary Disconnect a project's Git repository
// @Description Code activity and task links already received are kept. Project managers only.
// @Tags Git
// @Security BearerAuth
// @Param workspaceId path string true "Workspace ID"
// @Param projectId path string true "Project ID"
// @Success 204
// @Failure 404 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/projects/{projectId}/git [delete]
func (h *Handler) DeleteConnection(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	if err := h.svc.DeleteConnection(r.Context(), r.PathValue("workspaceId"), r.PathValue("projectId"), callerID); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// @Summary Regenerate the webhook secret
// @Description The old secret stops working at once; update it on the git host. Project managers only.
// @Tags Git
// @Security BearerAuth
// @Produce json
// @Param workspaceId path string true "Workspace ID"
// @Param projectId path string true "Project ID"
// @Success 200 {object} ConnectionResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/projects/{projectId}/git/regenerate-secret [post]
func (h *Handler) RegenerateSecret(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	resp, err := h.svc.RegenerateSecret(r.Context(), r.PathValue("workspaceId"), r.PathValue("projectId"), callerID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// @Summary Recent webhook deliveries
// @Description The latest 30 calls the git host made (kept for 7 days). Project managers only.
// @Tags Git
// @Security BearerAuth
// @Produce json
// @Param workspaceId path string true "Workspace ID"
// @Param projectId path string true "Project ID"
// @Success 200 {array} DeliveryResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/projects/{projectId}/git/deliveries [get]
func (h *Handler) ListDeliveries(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	resp, err := h.svc.ListDeliveries(r.Context(), r.PathValue("workspaceId"), r.PathValue("projectId"), callerID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// @Summary Project code activity
// @Description Pushes, merge/pull requests and finished pipelines/workflow runs, newest first
// @Tags Git
// @Security BearerAuth
// @Produce json
// @Param workspaceId path string true "Workspace ID"
// @Param projectId path string true "Project ID"
// @Param kind query string false "push | merge_request | pipeline"
// @Param author query string false "Git username"
// @Param ref query string false "Branch"
// @Param request query pagination.Params false "Pagination"
// @Success 200 {object} pagination.Response[GitEventResponse]
// @Failure 403 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/projects/{projectId}/git-events [get]
func (h *Handler) ListEvents(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	resp, err := h.svc.ListEvents(r.Context(), r.PathValue("workspaceId"), r.PathValue("projectId"), callerID,
		ListGitEventsParams{Kind: q.Get("kind"), Author: q.Get("author"), Ref: q.Get("ref")}, pagination.Parse(r, 30, 100))
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// @Summary Project code activity summary
// @Description Open merge/pull requests, merges in the last 7 days, branches whose latest pipeline failed, and filter values
// @Tags Git
// @Security BearerAuth
// @Produce json
// @Param workspaceId path string true "Workspace ID"
// @Param projectId path string true "Project ID"
// @Success 200 {object} GitEventSummaryResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/projects/{projectId}/git-events/summary [get]
func (h *Handler) EventSummary(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	resp, err := h.svc.EventSummary(r.Context(), r.PathValue("workspaceId"), r.PathValue("projectId"), callerID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// @Summary Commits and merge/pull requests of a task
// @Description Merge/pull requests first, then commits, that mention the task's code
// @Tags Git
// @Security BearerAuth
// @Produce json
// @Param taskId path string true "Task ID"
// @Success 200 {array} TaskGitLinkResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Router /v1/tasks/{taskId}/git-links [get]
func (h *Handler) ListTaskLinks(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	resp, err := h.svc.ListTaskLinks(r.Context(), r.PathValue("taskId"), callerID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}
