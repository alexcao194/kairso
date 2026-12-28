package payroll

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/alexcao194/kairso/internal/api/rest/middleware"
	"github.com/alexcao194/kairso/internal/features/access"
	"github.com/alexcao194/kairso/pkg/httpx"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) RegisterRoutes(mux *http.ServeMux, authMid *middleware.AuthMiddleware, gate access.Gate) {
	on := func(next http.HandlerFunc) http.HandlerFunc { return gate.Require(access.FeaturePayroll, next) }
	const base = "/v1/workspaces/{workspaceId}"
	mux.HandleFunc("GET "+base+"/payroll", authMid.Handle(on(h.GetMonth)))
	mux.HandleFunc("GET "+base+"/payroll/me", authMid.Handle(on(h.GetMine)))
	mux.HandleFunc("GET "+base+"/payroll/export", authMid.Handle(on(h.Export)))
	mux.HandleFunc("PUT "+base+"/payroll/settings", authMid.Handle(on(h.UpdateSettings)))
	mux.HandleFunc("GET "+base+"/payroll/members/{memberId}/salaries", authMid.Handle(on(h.ListSalaries)))
	mux.HandleFunc("PUT "+base+"/payroll/members/{memberId}/salaries", authMid.Handle(on(h.SetSalary)))
	mux.HandleFunc("DELETE "+base+"/payroll/members/{memberId}/salaries/{fromMonth}", authMid.Handle(on(h.DeleteSalary)))
	mux.HandleFunc("PUT "+base+"/payroll/members/{memberId}/note", authMid.Handle(on(h.SetNote)))
	mux.HandleFunc("GET "+base+"/payroll/members/{memberId}/bank-accounts", authMid.Handle(on(h.ListMemberBankAccounts)))
	mux.HandleFunc("GET "+base+"/bank-accounts", authMid.Handle(on(h.ListMyBankAccounts)))
	mux.HandleFunc("POST "+base+"/bank-accounts", authMid.Handle(on(h.CreateBankAccount)))
	mux.HandleFunc("PUT "+base+"/bank-accounts/{accountId}", authMid.Handle(on(h.UpdateBankAccount)))
	mux.HandleFunc("DELETE "+base+"/bank-accounts/{accountId}", authMid.Handle(on(h.DeleteBankAccount)))
}

func writeErr(w http.ResponseWriter, err error) {
	var ve ValidationError
	switch {
	case errors.As(err, &ve):
		httpx.Error(w, http.StatusBadRequest, ve.Error())
	case errors.Is(err, ErrDuplicate):
		httpx.Error(w, http.StatusConflict, err.Error())
	case errors.Is(err, ErrForbidden):
		httpx.Error(w, http.StatusForbidden, err.Error())
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, err.Error())
	default:
		httpx.Error(w, http.StatusInternalServerError, "Lỗi máy chủ: "+err.Error())
	}
}

// respond answers with v, which nothing between here and the person may keep.
func respond(w http.ResponseWriter, v any, err error) {
	if err != nil {
		writeErr(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, v)
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := httpx.DecodeJSON(r, v); err != nil {
		httpx.Error(w, http.StatusBadRequest, "Dữ liệu không hợp lệ")
		return false
	}
	return true
}

// @Summary Payroll of a month
// @Description Everyone's hours, salary, KPI, pay and primary bank account. Needs payroll.manage.
// @Tags Payroll
// @Security BearerAuth
// @Produce json
// @Param workspaceId path string true "Workspace ID"
// @Param month query string false "Month (YYYY-MM, defaults to the current month)"
// @Success 200 {object} PayrollMonthResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/payroll [get]
func (h *Handler) GetMonth(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	resp, err := h.svc.Month(r.Context(), r.PathValue("workspaceId"), callerID, r.URL.Query().Get("month"))
	respond(w, resp, err)
}

// @Summary My pay of a month
// @Tags Payroll
// @Security BearerAuth
// @Produce json
// @Param workspaceId path string true "Workspace ID"
// @Param month query string false "Month (YYYY-MM, defaults to the current month)"
// @Success 200 {object} MyPayResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/payroll/me [get]
func (h *Handler) GetMine(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	resp, err := h.svc.Mine(r.Context(), r.PathValue("workspaceId"), callerID, r.URL.Query().Get("month"))
	respond(w, resp, err)
}

// @Summary Export the payroll as Excel
// @Description Follows the company's payroll template, formulas included. Needs payroll.manage.
// @Tags Payroll
// @Security BearerAuth
// @Produce application/vnd.openxmlformats-officedocument.spreadsheetml.sheet
// @Param workspaceId path string true "Workspace ID"
// @Param month query string false "Month (YYYY-MM, defaults to the current month)"
// @Param memberIds query string false "Only these members, comma separated"
// @Success 200 {file} binary "Payroll (.xlsx)"
// @Failure 403 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/payroll/export [get]
func (h *Handler) Export(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	name, data, err := h.svc.Export(r.Context(), r.PathValue("workspaceId"), callerID, r.URL.Query().Get("month"), httpx.ParseCSVParam(r, "memberIds"))
	if err != nil {
		writeErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	httpx.SetAttachment(w, name)
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}

// @Summary Set the payroll parameters from a month on
// @Tags Payroll
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param workspaceId path string true "Workspace ID"
// @Param request body PayrollUpdateSettingsRequest true "Body"
// @Success 200 {object} PayrollSettingsResponse
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/payroll/settings [put]
func (h *Handler) UpdateSettings(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	var req PayrollUpdateSettingsRequest
	if !ok || !decode(w, r, &req) {
		return
	}
	resp, err := h.svc.UpdateSettings(r.Context(), r.PathValue("workspaceId"), callerID, req)
	respond(w, resp, err)
}

// @Summary A member's salary history
// @Description Their own, or anyone's with payroll.manage. Newest first.
// @Tags Payroll
// @Security BearerAuth
// @Produce json
// @Param workspaceId path string true "Workspace ID"
// @Param memberId path string true "Member ID"
// @Success 200 {array} SalaryResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/payroll/members/{memberId}/salaries [get]
func (h *Handler) ListSalaries(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	resp, err := h.svc.Salaries(r.Context(), r.PathValue("workspaceId"), callerID, r.PathValue("memberId"))
	respond(w, resp, err)
}

// @Summary Set a member's salary from a month on
// @Description Earlier months keep the salary they had. Needs payroll.manage.
// @Tags Payroll
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param workspaceId path string true "Workspace ID"
// @Param memberId path string true "Member ID"
// @Param request body SetSalaryRequest true "Body"
// @Success 200 {array} SalaryResponse
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/payroll/members/{memberId}/salaries [put]
func (h *Handler) SetSalary(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	var req SetSalaryRequest
	if !ok || !decode(w, r, &req) {
		return
	}
	resp, err := h.svc.SetSalary(r.Context(), r.PathValue("workspaceId"), callerID, r.PathValue("memberId"), req)
	respond(w, resp, err)
}

// @Summary Remove one step of a member's salary history
// @Tags Payroll
// @Security BearerAuth
// @Param workspaceId path string true "Workspace ID"
// @Param memberId path string true "Member ID"
// @Param fromMonth path string true "Month (YYYY-MM)"
// @Success 204
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/payroll/members/{memberId}/salaries/{fromMonth} [delete]
func (h *Handler) DeleteSalary(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	if err := h.svc.DeleteSalary(r.Context(), r.PathValue("workspaceId"), callerID, r.PathValue("memberId"), r.PathValue("fromMonth")); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// @Summary Set the payroll note of a member's month
// @Tags Payroll
// @Security BearerAuth
// @Accept json
// @Param workspaceId path string true "Workspace ID"
// @Param memberId path string true "Member ID"
// @Param request body SetNoteRequest true "Body"
// @Success 204
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/payroll/members/{memberId}/note [put]
func (h *Handler) SetNote(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	var req SetNoteRequest
	if !ok || !decode(w, r, &req) {
		return
	}
	if err := h.svc.SetNote(r.Context(), r.PathValue("workspaceId"), callerID, r.PathValue("memberId"), req); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// @Summary A member's bank accounts
// @Description Shown on the member's profile, so any member of the workspace may read it. Primary first.
// @Tags Payroll
// @Security BearerAuth
// @Produce json
// @Param workspaceId path string true "Workspace ID"
// @Param memberId path string true "Member ID"
// @Success 200 {array} BankAccountResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/payroll/members/{memberId}/bank-accounts [get]
func (h *Handler) ListMemberBankAccounts(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	resp, err := h.svc.BankAccounts(r.Context(), r.PathValue("workspaceId"), callerID, r.PathValue("memberId"))
	respond(w, resp, err)
}

// @Summary My bank accounts
// @Description Kept per workspace. Primary first.
// @Tags Payroll
// @Security BearerAuth
// @Produce json
// @Param workspaceId path string true "Workspace ID"
// @Success 200 {array} BankAccountResponse
// @Router /v1/workspaces/{workspaceId}/bank-accounts [get]
func (h *Handler) ListMyBankAccounts(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	resp, err := h.svc.BankAccounts(r.Context(), r.PathValue("workspaceId"), callerID, callerID)
	respond(w, resp, err)
}

// @Summary Add a bank account of mine
// @Tags Payroll
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param workspaceId path string true "Workspace ID"
// @Param request body SaveBankAccountRequest true "Body"
// @Success 200 {array} BankAccountResponse
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 409 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/bank-accounts [post]
func (h *Handler) CreateBankAccount(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	var req SaveBankAccountRequest
	if !ok || !decode(w, r, &req) {
		return
	}
	resp, err := h.svc.AddBankAccount(r.Context(), r.PathValue("workspaceId"), callerID, req)
	respond(w, resp, err)
}

// @Summary Change a bank account of mine
// @Tags Payroll
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param workspaceId path string true "Workspace ID"
// @Param accountId path string true "Account ID"
// @Param request body SaveBankAccountRequest true "Body"
// @Success 200 {array} BankAccountResponse
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/bank-accounts/{accountId} [put]
func (h *Handler) UpdateBankAccount(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	var req SaveBankAccountRequest
	if !ok || !decode(w, r, &req) {
		return
	}
	resp, err := h.svc.UpdateBankAccount(r.Context(), r.PathValue("workspaceId"), callerID, r.PathValue("accountId"), req)
	respond(w, resp, err)
}

// @Summary Remove a bank account of mine
// @Tags Payroll
// @Security BearerAuth
// @Produce json
// @Param workspaceId path string true "Workspace ID"
// @Param accountId path string true "Account ID"
// @Success 200 {array} BankAccountResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/bank-accounts/{accountId} [delete]
func (h *Handler) DeleteBankAccount(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	resp, err := h.svc.DeleteBankAccount(r.Context(), r.PathValue("workspaceId"), callerID, r.PathValue("accountId"))
	respond(w, resp, err)
}
