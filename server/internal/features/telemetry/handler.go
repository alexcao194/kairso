package telemetry

import (
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"

	"github.com/alexcao194/kairso/internal/api/rest/middleware"
	"github.com/alexcao194/kairso/pkg/httpx"
)

type Handler struct {
	svc     Service
	isOwner func(r *http.Request, userID string) bool
}

func NewHandler(svc Service, isOwner func(r *http.Request, userID string) bool) *Handler {
	return &Handler{svc: svc, isOwner: isOwner}
}

// RegisterPublicRoutes: called by other Kairso servers, so no sign-in or app token.
func (h *Handler) RegisterPublicRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /public/telemetry/register", h.Register)
	mux.HandleFunc("POST /public/telemetry/ping", h.Ping)
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux, authMid *middleware.AuthMiddleware) {
	mux.HandleFunc("GET /v1/admin/fleet", authMid.Handle(h.Fleet))
}

// senderIP is the caller's address as seen by Cloudflare or the reverse proxy in front of the
// collector. CF-Connecting-IP and X-Real-IP are set by the proxy; in X-Forwarded-For only the
// last entry (added by our proxy) is trusted, earlier ones can be typed by the caller.
func senderIP(r *http.Request) string {
	for _, h := range []string{"CF-Connecting-IP", "X-Real-IP"} {
		if v := strings.TrimSpace(r.Header.Get(h)); v != "" {
			return v
		}
	}
	if f := r.Header.Get("X-Forwarded-For"); f != "" {
		parts := strings.Split(f, ",")
		return strings.TrimSpace(parts[len(parts)-1])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func writeErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNotCollector):
		httpx.Error(w, http.StatusNotFound, "Not found")
	case errors.Is(err, ErrTooMany):
		httpx.Error(w, http.StatusTooManyRequests, err.Error())
	case errors.Is(err, ErrUnknown):
		httpx.Error(w, http.StatusUnauthorized, err.Error())
	case errors.Is(err, ErrInvalid):
		httpx.Error(w, http.StatusBadRequest, err.Error())
	default:
		slog.Error("telemetry", "error", err)
		httpx.Error(w, http.StatusInternalServerError, "Internal error")
	}
}

// @Summary Register a Kairso server (telemetry)
// @Description Called by Kairso servers on first start to get an anonymous instance ID. Only answered by the project's collector; at most 5 registrations per network a day.
// @Tags Telemetry
// @Accept json
// @Produce json
// @Param request body RegisterRequest true "Server version"
// @Success 200 {object} RegisterResponse
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Failure 429 {object} httpx.ErrorResponse
// @Router /public/telemetry/register [post]
func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	if !h.svc.Enabled() {
		writeErr(w, ErrNotCollector)
		return
	}
	var req RegisterRequest
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := httpx.DecodeJSON(r, &req); err != nil {
		writeErr(w, ErrInvalid)
		return
	}
	resp, err := h.svc.Register(r.Context(), senderIP(r), req)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// @Summary Daily ping from a Kairso server (telemetry)
// @Description A registered server reports that it is still running, with its version and coarse user/workspace ranges. Only answered by the project's collector.
// @Tags Telemetry
// @Accept json
// @Param request body PingRequest true "Ping"
// @Success 204
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 401 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Router /public/telemetry/ping [post]
func (h *Handler) Ping(w http.ResponseWriter, r *http.Request) {
	if !h.svc.Enabled() {
		writeErr(w, ErrNotCollector)
		return
	}
	var req PingRequest
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := httpx.DecodeJSON(r, &req); err != nil {
		writeErr(w, ErrInvalid)
		return
	}
	if err := h.svc.Ping(r.Context(), senderIP(r), req); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// @Summary How many Kairso servers are running
// @Description Counts of servers that sent the daily ping, by period, version and size. Read-only, computed from the received pings. Only on the project's collector, for admins listed in ADMIN_EMAILS.
// @Tags Admin
// @Produce json
// @Security BearerAuth
// @Success 200 {object} FleetResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Router /v1/admin/fleet [get]
func (h *Handler) Fleet(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	if !h.svc.Enabled() {
		writeErr(w, ErrNotCollector)
		return
	}
	if !h.isOwner(r, userID) {
		httpx.Error(w, http.StatusForbidden, "Chỉ quản trị viên trong ADMIN_EMAILS mới xem được số liệu này")
		return
	}
	resp, err := h.svc.Fleet(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}
