package middleware

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/alexcao194/kairso/pkg/httpx"
	"github.com/alexcao194/kairso/pkg/jwt"
)

type contextKey string

const (
	UserContextKey contextKey = "user_id"
	ConnContextKey contextKey = "conn_id"
)

const ConnIDHeader = "X-Conn-Id"

type AuthMiddleware struct {
	jwtSvc jwt.TokenService
	keys   APIKeyResolver
	gate   UserGate
}

// UserGate reports whether an account may use the API (not disabled or deleted by an instance
// admin). API keys are checked when they are resolved; this covers session tokens.
type UserGate interface {
	Active(ctx context.Context, userID string) bool
	// SessionValid is false for sessions from before the last password change.
	SessionValid(ctx context.Context, userID string, issuedAt time.Time) bool
}

// SessionAlive checks a validated session token against the gate.
func SessionAlive(ctx context.Context, g UserGate, claims *jwt.Claims) bool {
	return claims.IssuedAt != nil && g.SessionValid(ctx, claims.UserID, claims.IssuedAt.Time)
}

// AccountDisabledMessage is the answer to requests from a disabled account.
const AccountDisabledMessage = "Tài khoản đã bị quản trị viên khoá"

// SetUserGate turns on the disabled-account check for session tokens.
func (m *AuthMiddleware) SetUserGate(g UserGate) { m.gate = g }

func NewAuthMiddleware(jwtSvc jwt.TokenService) *AuthMiddleware {
	return &AuthMiddleware{jwtSvc: jwtSvc}
}

// SetAPIKeyResolver accepts "Authorization: Bearer ksk_..." personal API keys besides JWTs.
func (m *AuthMiddleware) SetAPIKeyResolver(r APIKeyResolver) { m.keys = r }

func (m *AuthMiddleware) Authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Already authenticated by an API key upstream (app token middleware, MCP tool calls).
		if IsAPIKeyRequest(r.Context()) {
			next.ServeHTTP(w, r)
			return
		}
		if key := BearerAPIKey(r); key != "" {
			r, ok := authenticateAPIKey(w, r, m.keys, key)
			if ok {
				next.ServeHTTP(w, r)
			}
			return
		}
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			httpx.Error(w, http.StatusUnauthorized, "Thiếu header Authorization")
			return
		}
		parts := strings.Split(authHeader, " ")
		if len(parts) != 2 || parts[0] != "Bearer" {
			httpx.Error(w, http.StatusUnauthorized, "Định dạng Authorization không hợp lệ")
			return
		}
		tokenStr := parts[1]
		claims, err := m.jwtSvc.ValidateToken(tokenStr)
		if err != nil {
			httpx.Error(w, http.StatusUnauthorized, err.Error())
			return
		}
		if !claims.AuthorizesRequests() {
			httpx.Error(w, http.StatusUnauthorized, jwt.ErrInvalidToken.Error())
			return
		}
		if m.gate != nil && !m.gate.Active(r.Context(), claims.UserID) {
			httpx.Error(w, http.StatusForbidden, AccountDisabledMessage)
			return
		}
		if m.gate != nil && !SessionAlive(r.Context(), m.gate, claims) {
			httpx.Error(w, http.StatusUnauthorized, jwt.ErrExpiredToken.Error())
			return
		}
		ctx := context.WithValue(r.Context(), UserContextKey, claims.UserID)
		if connID := r.Header.Get(ConnIDHeader); connID != "" {
			ctx = context.WithValue(ctx, ConnContextKey, connID)
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
func (m *AuthMiddleware) Handle(next http.HandlerFunc) http.HandlerFunc {
	return m.Authenticate(next).ServeHTTP
}
func GetUserIDFromContext(ctx context.Context) (string, bool) {
	userID, ok := ctx.Value(UserContextKey).(string)
	return userID, ok
}

func GetConnIDFromContext(ctx context.Context) string {
	connID, _ := ctx.Value(ConnContextKey).(string)
	return connID
}

// RequireUser returns the authenticated user's ID, or writes 401 and returns false.
func RequireUser(w http.ResponseWriter, r *http.Request) (string, bool) {
	id, ok := GetUserIDFromContext(r.Context())
	if !ok {
		httpx.Error(w, http.StatusUnauthorized, "Chưa xác thực hoặc phiên đăng nhập đã hết hạn")
	}
	return id, ok
}
