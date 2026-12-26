package admin

import (
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/alexcao194/kairso/internal/api/rest/middleware"
	"github.com/alexcao194/kairso/pkg/httpx"
)

// ClientErrorRequest is an uncaught error reported by the web app (mobile apps use Crashlytics).
type ClientErrorRequest struct {
	Message string `json:"message"`
	Stack   string `json:"stack,omitempty"`
	URL     string `json:"url,omitempty"`
	Source  string `json:"source,omitempty" enums:"window,promise,react"`
	Release string `json:"release,omitempty"`
}

// errorLimiter keeps one client from flooding the log: at most 20 reports per minute per IP.
type errorLimiter struct {
	mu   sync.Mutex
	hits map[string][]time.Time
}

func (l *errorLimiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if len(l.hits) > 10000 {
		l.hits = map[string][]time.Time{}
	}
	kept := l.hits[key][:0]
	for _, t := range l.hits[key] {
		if now.Sub(t) < time.Minute {
			kept = append(kept, t)
		}
	}
	if len(kept) >= 20 {
		l.hits[key] = kept
		return false
	}
	l.hits[key] = append(kept, now)
	return true
}

var clientErrors = &errorLimiter{hits: map[string][]time.Time{}}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}

func clientIP(r *http.Request) string {
	if f := r.Header.Get("X-Forwarded-For"); f != "" {
		return strings.TrimSpace(strings.Split(f, ",")[0])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// @Summary Report a web client error
// @Description Uncaught errors from the web app, written to the server log (shown in the admin console's System tab). No sign-in needed; rate limited.
// @Tags Admin
// @Accept json
// @Param request body ClientErrorRequest true "Error"
// @Success 204
// @Failure 400 {object} httpx.ErrorResponse
// @Router /v1/client-errors [post]
func (h *Handler) ReportClientError(w http.ResponseWriter, r *http.Request) {
	var req ClientErrorRequest
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	if err := httpx.DecodeJSON(r, &req); err != nil || strings.TrimSpace(req.Message) == "" {
		httpx.Error(w, http.StatusBadRequest, "Thiếu nội dung lỗi")
		return
	}
	if clientErrors.allow(clientIP(r)) {
		// Redact before clipping, so that a cut cannot leave half a token unrecognized. Page
		// addresses can hold one (/set-password#token=…).
		safe := func(s string, n int) string { return clip(middleware.RedactText(s), n) }
		slog.Error("web client error: "+safe(req.Message, 300),
			"source", safe(req.Source, 20), "page", safe(req.URL, 300), "release", safe(req.Release, 40),
			"user_agent", safe(r.UserAgent(), 200), "stack", safe(req.Stack, 2000))
	}
	w.WriteHeader(http.StatusNoContent)
}
