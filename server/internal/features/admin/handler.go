package admin

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/alexcao194/kairso/internal/api/rest/middleware"
	"github.com/alexcao194/kairso/pkg/httpx"
	"github.com/alexcao194/kairso/pkg/pagination"
)

type Handler struct {
	svc Service
}

func NewHandler(svc Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux, authMid *middleware.AuthMiddleware) {
	mux.HandleFunc("GET /v1/instance", authMid.Handle(h.Instance))
	mux.HandleFunc("POST /v1/client-errors", h.ReportClientError)

	mux.HandleFunc("GET /v1/admin/overview", authMid.Handle(h.adminOnly(h.Overview)))
	mux.HandleFunc("GET /v1/admin/system", authMid.Handle(h.adminOnly(h.System)))
	mux.HandleFunc("GET /v1/admin/settings", authMid.Handle(h.adminOnly(h.GetSettings)))
	mux.HandleFunc("PUT /v1/admin/settings", authMid.Handle(h.adminOnly(h.UpdateSettings)))
	mux.HandleFunc("GET /v1/admin/audit", authMid.Handle(h.adminOnly(h.ListAudit)))

	mux.HandleFunc("GET /v1/admin/users", authMid.Handle(h.adminOnly(h.ListUsers)))
	mux.HandleFunc("GET /v1/admin/users/{userId}", authMid.Handle(h.adminOnly(h.GetUser)))
	mux.HandleFunc("POST /v1/admin/users", authMid.Handle(h.adminOnly(h.CreateUser)))
	mux.HandleFunc("POST /v1/admin/users/{userId}/password-link", authMid.Handle(h.adminOnly(h.PasswordLink)))
	mux.HandleFunc("PATCH /v1/admin/users/{userId}", authMid.Handle(h.adminOnly(h.UpdateUser)))
	mux.HandleFunc("DELETE /v1/admin/users/{userId}", authMid.Handle(h.adminOnly(h.DeleteUser)))

	mux.HandleFunc("GET /v1/admin/workspaces", authMid.Handle(h.adminOnly(h.ListWorkspaces)))
	mux.HandleFunc("POST /v1/admin/workspaces", authMid.Handle(h.adminOnly(h.CreateWorkspace)))
	mux.HandleFunc("PATCH /v1/admin/workspaces/{workspaceId}", authMid.Handle(h.adminOnly(h.UpdateWorkspace)))
	mux.HandleFunc("POST /v1/admin/workspaces/{workspaceId}/transfer", authMid.Handle(h.adminOnly(h.TransferWorkspace)))
	mux.HandleFunc("DELETE /v1/admin/workspaces/{workspaceId}", authMid.Handle(h.adminOnly(h.DeleteWorkspace)))
}

func (h *Handler) adminOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := middleware.RequireUser(w, r)
		if !ok {
			return
		}
		if !h.svc.IsAdmin(r.Context(), userID) {
			httpx.Error(w, http.StatusForbidden, ErrNotAdmin.Error())
			return
		}
		next(w, r)
	}
}

// writeErr maps service errors to HTTP status codes.
func writeErr(w http.ResponseWriter, err error, what string) {
	if msg, ok := httpx.AsForbidden(err); ok {
		httpx.Error(w, http.StatusForbidden, msg)
		return
	}
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, err.Error())
	case errors.Is(err, ErrInvalid):
		httpx.Error(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, ErrSelf), errors.Is(err, ErrLastAdmin), errors.Is(err, ErrOwnsWorkspaces),
		errors.Is(err, ErrAliasTaken), errors.Is(err, ErrEmailTaken):
		httpx.Error(w, http.StatusConflict, err.Error())
	default:
		slog.Error("admin: "+what, "error", err)
		httpx.Error(w, http.StatusInternalServerError, fmt.Sprintf("%s: %s", what, err.Error()))
	}
}

// @Summary Instance info
// @Description Name, announcement and whether the caller is an instance admin.
// @Tags Admin
// @Produce json
// @Security BearerAuth
// @Success 200 {object} InstanceInfoResponse
// @Router /v1/instance [get]
func (h *Handler) Instance(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	resp, err := h.svc.Instance(r.Context(), userID)
	if err != nil {
		writeErr(w, err, "Không thể lấy thông tin máy chủ")
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// @Summary Admin overview
// @Tags Admin
// @Produce json
// @Security BearerAuth
// @Success 200 {object} AdminOverviewResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Router /v1/admin/overview [get]
func (h *Handler) Overview(w http.ResponseWriter, r *http.Request) {
	resp, err := h.svc.Overview(r.Context())
	if err != nil {
		writeErr(w, err, "Không thể lấy số liệu")
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// @Summary System status
// @Tags Admin
// @Produce json
// @Security BearerAuth
// @Success 200 {object} AdminSystemResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Router /v1/admin/system [get]
func (h *Handler) System(w http.ResponseWriter, r *http.Request) {
	resp, err := h.svc.System(r.Context())
	if err != nil {
		writeErr(w, err, "Không thể lấy trạng thái hệ thống")
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// @Summary Get instance settings
// @Tags Admin
// @Produce json
// @Security BearerAuth
// @Success 200 {object} AdminSettingsResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Router /v1/admin/settings [get]
func (h *Handler) GetSettings(w http.ResponseWriter, r *http.Request) {
	resp, err := h.svc.GetSettings(r.Context())
	if err != nil {
		writeErr(w, err, "Không thể lấy cài đặt")
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// @Summary Update instance settings
// @Tags Admin
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param request body AdminUpdateSettingsRequest true "Settings"
// @Success 200 {object} AdminSettingsResponse
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Router /v1/admin/settings [put]
func (h *Handler) UpdateSettings(w http.ResponseWriter, r *http.Request) {
	userID, _ := middleware.RequireUser(w, r)
	var req AdminUpdateSettingsRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, fmt.Sprintf("Nội dung yêu cầu không hợp lệ: %s", err.Error()))
		return
	}
	resp, err := h.svc.UpdateSettings(r.Context(), userID, req)
	if err != nil {
		writeErr(w, err, "Không thể lưu cài đặt")
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// @Summary Admin audit log
// @Tags Admin
// @Produce json
// @Security BearerAuth
// @Param request query pagination.Params false "Pagination"
// @Success 200 {object} pagination.Response[AdminAuditEntry]
// @Failure 403 {object} httpx.ErrorResponse
// @Router /v1/admin/audit [get]
func (h *Handler) ListAudit(w http.ResponseWriter, r *http.Request) {
	resp, err := h.svc.ListAudit(r.Context(), pagination.Parse(r, 50, 200))
	if err != nil {
		writeErr(w, err, "Không thể lấy nhật ký")
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// @Summary List users (admin)
// @Tags Admin
// @Produce json
// @Security BearerAuth
// @Param q query string false "Search name, alias or email"
// @Param status query string false "admin, disabled or active" Enums(admin, disabled, active)
// @Param request query pagination.Params false "Pagination"
// @Success 200 {object} pagination.Response[AdminUserResponse]
// @Failure 403 {object} httpx.ErrorResponse
// @Router /v1/admin/users [get]
func (h *Handler) ListUsers(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	resp, err := h.svc.ListUsers(r.Context(), q.Get("q"), q.Get("status"), pagination.Parse(r, 50, 200))
	if err != nil {
		writeErr(w, err, "Không thể lấy danh sách người dùng")
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// @Summary Get user (admin)
// @Tags Admin
// @Produce json
// @Security BearerAuth
// @Param userId path string true "User ID"
// @Success 200 {object} AdminUserDetailResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Router /v1/admin/users/{userId} [get]
func (h *Handler) GetUser(w http.ResponseWriter, r *http.Request) {
	resp, err := h.svc.GetUser(r.Context(), r.PathValue("userId"))
	if err != nil {
		writeErr(w, err, "Không thể lấy người dùng")
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// sessionOnly refuses API keys: these answers contain a link that signs in as someone else.
func sessionOnly(w http.ResponseWriter, r *http.Request) bool {
	if middleware.IsAPIKeyRequest(r.Context()) {
		httpx.Error(w, http.StatusForbidden, "API key không được dùng cho thao tác này")
		return false
	}
	return true
}

// @Summary Create a user (admin)
// @Description Creates an account and returns a one-time link token for the person to choose a password. Ignores the sign-up policy.
// @Tags Admin
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param request body AdminCreateUserRequest true "User"
// @Success 201 {object} AdminPasswordLinkResponse
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 409 {object} httpx.ErrorResponse
// @Router /v1/admin/users [post]
func (h *Handler) CreateUser(w http.ResponseWriter, r *http.Request) {
	if !sessionOnly(w, r) {
		return
	}
	actorID, _ := middleware.RequireUser(w, r)
	var req AdminCreateUserRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, fmt.Sprintf("Nội dung yêu cầu không hợp lệ: %s", err.Error()))
		return
	}
	resp, err := h.svc.CreateUser(r.Context(), actorID, req)
	if err != nil {
		writeErr(w, err, "Không thể tạo người dùng")
		return
	}
	httpx.JSON(w, http.StatusCreated, resp)
}

// @Summary Create a set-password link (admin)
// @Description One-time link token (72 hours) for a user to choose a new password. Also emailed when the server sends email.
// @Tags Admin
// @Produce json
// @Security BearerAuth
// @Param userId path string true "User ID"
// @Success 200 {object} AdminPasswordLinkResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Router /v1/admin/users/{userId}/password-link [post]
func (h *Handler) PasswordLink(w http.ResponseWriter, r *http.Request) {
	if !sessionOnly(w, r) {
		return
	}
	actorID, _ := middleware.RequireUser(w, r)
	resp, err := h.svc.PasswordLink(r.Context(), actorID, r.PathValue("userId"))
	if err != nil {
		writeErr(w, err, "Không thể tạo liên kết")
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// @Summary Edit, disable, enable, promote or demote a user
// @Tags Admin
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param userId path string true "User ID"
// @Param request body AdminUpdateUserRequest true "Changes"
// @Success 200 {object} AdminUserDetailResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Failure 409 {object} httpx.ErrorResponse
// @Router /v1/admin/users/{userId} [patch]
func (h *Handler) UpdateUser(w http.ResponseWriter, r *http.Request) {
	actorID, _ := middleware.RequireUser(w, r)
	var req AdminUpdateUserRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, fmt.Sprintf("Nội dung yêu cầu không hợp lệ: %s", err.Error()))
		return
	}
	resp, err := h.svc.UpdateUser(r.Context(), actorID, r.PathValue("userId"), req)
	if err != nil {
		writeErr(w, err, "Không thể cập nhật người dùng")
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// @Summary Delete a user (admin)
// @Description Signs the user out everywhere and frees their alias and email. Their tasks and comments stay.
// @Tags Admin
// @Security BearerAuth
// @Param userId path string true "User ID"
// @Success 204
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Failure 409 {object} httpx.ErrorResponse
// @Router /v1/admin/users/{userId} [delete]
func (h *Handler) DeleteUser(w http.ResponseWriter, r *http.Request) {
	actorID, _ := middleware.RequireUser(w, r)
	if err := h.svc.DeleteUser(r.Context(), actorID, r.PathValue("userId")); err != nil {
		writeErr(w, err, "Không thể xoá người dùng")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// @Summary List workspaces (admin)
// @Tags Admin
// @Produce json
// @Security BearerAuth
// @Param q query string false "Search workspace name or owner"
// @Param request query pagination.Params false "Pagination"
// @Success 200 {object} pagination.Response[AdminWorkspaceResponse]
// @Failure 403 {object} httpx.ErrorResponse
// @Router /v1/admin/workspaces [get]
func (h *Handler) ListWorkspaces(w http.ResponseWriter, r *http.Request) {
	resp, err := h.svc.ListWorkspaces(r.Context(), r.URL.Query().Get("q"), pagination.Parse(r, 50, 200))
	if err != nil {
		writeErr(w, err, "Không thể lấy danh sách workspace")
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// @Summary Create a workspace (admin)
// @Tags Admin
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param request body AdminCreateWorkspaceRequest true "Workspace"
// @Success 201 {object} map[string]string
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Router /v1/admin/workspaces [post]
func (h *Handler) CreateWorkspace(w http.ResponseWriter, r *http.Request) {
	actorID, _ := middleware.RequireUser(w, r)
	var req AdminCreateWorkspaceRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, fmt.Sprintf("Nội dung yêu cầu không hợp lệ: %s", err.Error()))
		return
	}
	id, err := h.svc.CreateWorkspace(r.Context(), actorID, req)
	if err != nil {
		writeErr(w, err, "Không thể tạo workspace")
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]string{"id": id})
}

// @Summary Rename, disable or enable a workspace (admin)
// @Tags Admin
// @Accept json
// @Security BearerAuth
// @Param workspaceId path string true "Workspace ID"
// @Param request body AdminUpdateWorkspaceRequest true "Changes"
// @Success 204
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Router /v1/admin/workspaces/{workspaceId} [patch]
func (h *Handler) UpdateWorkspace(w http.ResponseWriter, r *http.Request) {
	actorID, _ := middleware.RequireUser(w, r)
	var req AdminUpdateWorkspaceRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, fmt.Sprintf("Nội dung yêu cầu không hợp lệ: %s", err.Error()))
		return
	}
	if err := h.svc.UpdateWorkspace(r.Context(), actorID, r.PathValue("workspaceId"), req); err != nil {
		writeErr(w, err, "Không thể cập nhật workspace")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// @Summary Transfer workspace ownership (admin)
// @Tags Admin
// @Accept json
// @Security BearerAuth
// @Param workspaceId path string true "Workspace ID"
// @Param request body AdminTransferWorkspaceRequest true "New owner"
// @Success 204
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Router /v1/admin/workspaces/{workspaceId}/transfer [post]
func (h *Handler) TransferWorkspace(w http.ResponseWriter, r *http.Request) {
	actorID, _ := middleware.RequireUser(w, r)
	var req AdminTransferWorkspaceRequest
	if err := httpx.DecodeJSON(r, &req); err != nil || req.UserID == "" {
		httpx.Error(w, http.StatusBadRequest, "Cần chọn người nhận")
		return
	}
	if err := h.svc.TransferWorkspace(r.Context(), actorID, r.PathValue("workspaceId"), req.UserID); err != nil {
		writeErr(w, err, "Không thể chuyển quyền sở hữu")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// @Summary Delete a workspace (admin)
// @Tags Admin
// @Security BearerAuth
// @Param workspaceId path string true "Workspace ID"
// @Success 204
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Router /v1/admin/workspaces/{workspaceId} [delete]
func (h *Handler) DeleteWorkspace(w http.ResponseWriter, r *http.Request) {
	actorID, _ := middleware.RequireUser(w, r)
	if err := h.svc.DeleteWorkspace(r.Context(), actorID, r.PathValue("workspaceId")); err != nil {
		writeErr(w, err, "Không thể xoá workspace")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
