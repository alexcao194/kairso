package jira

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/alexcao194/kairso/internal/api/rest/middleware"
	"github.com/alexcao194/kairso/pkg/httpx"
)

// maxCSVBody caps an uploaded CSV export (sent as JSON text).
const maxCSVBody = 60 << 20

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux, authMid *middleware.AuthMiddleware) {
	const base = "/v1/workspaces/{workspaceId}/projects/{projectId}/jira"
	mux.HandleFunc("GET "+base+"/imports", authMid.Handle(h.ListImports))
	mux.HandleFunc("POST "+base+"/imports/csv", authMid.Handle(h.CreateCSVImport))
	mux.HandleFunc("POST "+base+"/imports/api", authMid.Handle(h.CreateAPIImport))
	mux.HandleFunc("GET "+base+"/imports/{importId}", authMid.Handle(h.GetImport))
	mux.HandleFunc("POST "+base+"/imports/{importId}/run", authMid.Handle(h.RunImport))
	mux.HandleFunc("DELETE "+base+"/imports/{importId}", authMid.Handle(h.DeleteImport))
	mux.HandleFunc("GET "+base+"/export", authMid.Handle(h.Export))
}

func writeErr(w http.ResponseWriter, err error) {
	var ve ValidationError
	switch {
	case errors.Is(err, ErrForbidden):
		httpx.Error(w, http.StatusForbidden, err.Error())
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, err.Error())
	case errors.Is(err, ErrConflict):
		httpx.Error(w, http.StatusConflict, err.Error())
	case errors.As(err, &ve):
		httpx.Error(w, http.StatusBadRequest, ve.Error())
	default:
		httpx.Error(w, http.StatusInternalServerError, "Lỗi máy chủ: "+err.Error())
	}
}

// @Summary List Jira imports
// @Description The project's recent Jira imports and the members their people can be matched to. Items and members are empty unless the caller manages the project (canImport).
// @Tags Jira
// @Security BearerAuth
// @Produce json
// @Param workspaceId path string true "Workspace ID"
// @Param projectId path string true "Project ID"
// @Success 200 {object} JiraImportListResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/projects/{projectId}/jira/imports [get]
func (h *Handler) ListImports(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	resp, err := h.svc.ListImports(r.Context(), r.PathValue("workspaceId"), r.PathValue("projectId"), callerID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// @Summary Read a Jira CSV export
// @Description Reads the issues of a Jira CSV export (Filters → Export → CSV) and returns them summarized, ready for mapping (status ready). Project managers only.
// @Tags Jira
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param workspaceId path string true "Workspace ID"
// @Param projectId path string true "Project ID"
// @Param request body CreateJiraCSVImportRequest true "The CSV file as text"
// @Success 201 {object} JiraImportResponse
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/projects/{projectId}/jira/imports/csv [post]
func (h *Handler) CreateCSVImport(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxCSVBody)
	var req CreateJiraCSVImportRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			httpx.Error(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("Tệp lớn hơn %d MB. Hãy chia nhỏ khi xuất từ Jira", maxCSVBody>>20))
			return
		}
		httpx.Error(w, http.StatusBadRequest, "Nội dung yêu cầu không hợp lệ: "+err.Error())
		return
	}
	resp, err := h.svc.CreateCSVImport(r.Context(), r.PathValue("workspaceId"), r.PathValue("projectId"), callerID, req)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, resp)
}

// @Summary Read issues from Jira
// @Description Signs in to Jira with the given credentials, then reads the issues of a project key or JQL query in the background (status fetching, then ready or failed). Poll the import for progress. The token is not stored. Project managers only.
// @Tags Jira
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param workspaceId path string true "Workspace ID"
// @Param projectId path string true "Project ID"
// @Param request body CreateJiraAPIImportRequest true "Jira site, credentials and query"
// @Success 201 {object} JiraImportResponse
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/projects/{projectId}/jira/imports/api [post]
func (h *Handler) CreateAPIImport(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	var req CreateJiraAPIImportRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "Nội dung yêu cầu không hợp lệ: "+err.Error())
		return
	}
	resp, err := h.svc.CreateAPIImport(r.Context(), r.PathValue("workspaceId"), r.PathValue("projectId"), callerID, req)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, resp)
}

// @Summary Get a Jira import
// @Description Status, progress, the summary of the issues read and, once done, what was created.
// @Tags Jira
// @Security BearerAuth
// @Produce json
// @Param workspaceId path string true "Workspace ID"
// @Param projectId path string true "Project ID"
// @Param importId path string true "Import ID"
// @Success 200 {object} JiraImportResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/projects/{projectId}/jira/imports/{importId} [get]
func (h *Handler) GetImport(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	resp, err := h.svc.GetImport(r.Context(), r.PathValue("workspaceId"), r.PathValue("projectId"), callerID, r.PathValue("importId"))
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// @Summary Run a Jira import
// @Description Creates the tasks (with modules, sprints, labels, assignees, comments and attachments) from a ready import, in the background (status importing, then done; on failure it goes back to ready with the error and nothing created).
// @Tags Jira
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param workspaceId path string true "Workspace ID"
// @Param projectId path string true "Project ID"
// @Param importId path string true "Import ID"
// @Param request body RunJiraImportRequest true "Mapping and options"
// @Success 202 {object} JiraImportResponse
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Failure 409 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/projects/{projectId}/jira/imports/{importId}/run [post]
func (h *Handler) RunImport(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	var req RunJiraImportRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "Nội dung yêu cầu không hợp lệ: "+err.Error())
		return
	}
	resp, err := h.svc.RunImport(r.Context(), r.PathValue("workspaceId"), r.PathValue("projectId"), callerID, r.PathValue("importId"), req)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusAccepted, resp)
}

// @Summary Discard a Jira import
// @Description Deletes the import (stopping it if it is still reading from Jira). Tasks already created stay.
// @Tags Jira
// @Security BearerAuth
// @Param workspaceId path string true "Workspace ID"
// @Param projectId path string true "Project ID"
// @Param importId path string true "Import ID"
// @Success 204
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Failure 409 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/projects/{projectId}/jira/imports/{importId} [delete]
func (h *Handler) DeleteImport(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	if err := h.svc.DeleteImport(r.Context(), r.PathValue("workspaceId"), r.PathValue("projectId"), callerID, r.PathValue("importId")); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// @Summary Export the project for Jira
// @Description The project's tasks as a CSV file Jira's CSV importer reads: modules as epics, sub-tasks under their parent, assignees and reporters by email, labels, comments and attachment links.
// @Tags Jira
// @Security BearerAuth
// @Produce text/csv
// @Param workspaceId path string true "Workspace ID"
// @Param projectId path string true "Project ID"
// @Success 200 {file} binary "Jira CSV"
// @Failure 403 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/projects/{projectId}/jira/export [get]
func (h *Handler) Export(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	out, err := h.svc.Export(r.Context(), r.PathValue("workspaceId"), r.PathValue("projectId"), callerID)
	if err != nil {
		writeErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", out.FileName))
	_, _ = w.Write(out.Data)
}
