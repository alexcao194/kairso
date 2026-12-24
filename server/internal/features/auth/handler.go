package auth

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/alexcao194/kairso/internal/api/rest/middleware"
	"github.com/alexcao194/kairso/pkg/httpx"
	"github.com/alexcao194/kairso/pkg/jwt"
	"github.com/alexcao194/kairso/pkg/password"
)

type Handler struct {
	svc Service
}

func NewHandler(svc Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux, authMid *middleware.AuthMiddleware) {
	mux.HandleFunc("POST /v1/auth/firebase/login", h.LoginWithFirebase)
	mux.HandleFunc("POST /v1/auth/refresh", h.Refresh)
	mux.HandleFunc("GET /v1/auth/methods", h.Methods)
	mux.HandleFunc("POST /v1/auth/login", h.Login)
	mux.HandleFunc("POST /v1/auth/register", h.Register)
	mux.HandleFunc("POST /v1/auth/password/forgot", h.Forgot)
	mux.HandleFunc("POST /v1/auth/password/set", h.SetPassword)
	mux.HandleFunc("POST /v1/auth/email/verify", h.VerifyEmail)
	mux.HandleFunc("GET /v1/auth/account", authMid.Handle(h.Account))
	mux.HandleFunc("POST /v1/auth/password/change", authMid.Handle(h.ChangePassword))
}

// @Summary Login With Firebase
// @Description Verify a Firebase ID token from web, iOS, or Android sign-in providers such as Google and Apple, then return backend JWT tokens
// @Tags Auth
// @Accept json
// @Produce json
// @Param request body FirebaseLoginRequest true "Firebase ID token and alias"
// @Success 200 {object} LoginResponse
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 401 {object} httpx.ErrorResponse
// @Failure 409 {object} httpx.ErrorResponse
// @Failure 500 {object} httpx.ErrorResponse
// @Router /v1/auth/firebase/login [post]
func (h *Handler) LoginWithFirebase(w http.ResponseWriter, r *http.Request) {
	var req FirebaseLoginRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, fmt.Sprintf("Nội dung yêu cầu không hợp lệ: %s", err.Error()))
		return
	}
	req.IDToken = strings.TrimSpace(req.IDToken)
	if req.IDToken == "" {
		httpx.Error(w, http.StatusBadRequest, "idToken là bắt buộc")
		return
	}
	resp, err := h.svc.LoginWithFirebase(r.Context(), req)
	if err != nil {
		if msg, ok := httpx.AsForbidden(err); ok {
			httpx.Error(w, http.StatusForbidden, msg)
			return
		}
		if errors.Is(err, ErrInvalidFirebaseToken) {
			httpx.Error(w, http.StatusUnauthorized, "Firebase token không hợp lệ")
			return
		}
		if errors.Is(err, ErrFirebaseNotConfigured) {
			httpx.Error(w, http.StatusNotFound, err.Error())
			return
		}
		if errors.Is(err, ErrAliasAlreadyExists) || errors.Is(err, ErrEmailTaken) {
			httpx.Error(w, http.StatusConflict, err.Error())
			return
		}
		httpx.Error(w, http.StatusInternalServerError, fmt.Sprintf("Đăng nhập Firebase thất bại: %s", err.Error()))
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// @Summary Refresh Token
// @Description Exchange a valid backend refresh token for a new access token and refresh token pair
// @Tags Auth
// @Accept json
// @Produce json
// @Param request body RefreshRequest true "Refresh token"
// @Success 200 {object} TokenResponse
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 401 {object} httpx.ErrorResponse
// @Router /v1/auth/refresh [post]
func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) {
	var req RefreshRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, fmt.Sprintf("Nội dung yêu cầu không hợp lệ: %s", err.Error()))
		return
	}
	req.RefreshToken = strings.TrimSpace(req.RefreshToken)
	if req.RefreshToken == "" {
		httpx.Error(w, http.StatusBadRequest, "refreshToken là bắt buộc")
		return
	}

	resp, err := h.svc.Refresh(r.Context(), req.RefreshToken)
	if err != nil {
		if msg, ok := httpx.AsForbidden(err); ok {
			httpx.Error(w, http.StatusForbidden, msg)
			return
		}
		if errors.Is(err, jwt.ErrInvalidToken) || errors.Is(err, jwt.ErrExpiredToken) {
			httpx.Error(w, http.StatusUnauthorized, err.Error())
			return
		}
		httpx.Error(w, http.StatusInternalServerError, fmt.Sprintf("Làm mới phiên đăng nhập thất bại: %s", err.Error()))
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// writeErr maps password sign-in errors to HTTP status codes.
func writeErr(w http.ResponseWriter, err error) {
	if msg, ok := httpx.AsForbidden(err); ok {
		httpx.Error(w, http.StatusForbidden, msg)
		return
	}
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, ErrBadCredentials):
		status = http.StatusUnauthorized
	case errors.Is(err, ErrTooManyAttempts):
		status = http.StatusTooManyRequests
	case errors.Is(err, ErrEmailTaken), errors.Is(err, ErrAliasAlreadyExists):
		status = http.StatusConflict
	case errors.Is(err, ErrInvalidLink):
		status = http.StatusGone
	case errors.Is(err, ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, ErrSetupCode):
		status = http.StatusForbidden
	case errors.Is(err, ErrInvalidEmail), errors.Is(err, ErrSamePassword), errors.Is(err, ErrWrongPassword),
		errors.Is(err, password.ErrTooShort), errors.Is(err, password.ErrTooLong):
		status = http.StatusBadRequest
	default:
		slog.Error("auth", "error", err)
		httpx.Error(w, status, "Máy chủ gặp lỗi, vui lòng thử lại")
		return
	}
	httpx.Error(w, status, err.Error())
}

// decode reads a small JSON body, or answers 400.
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := httpx.DecodeJSON(r, v); err != nil {
		httpx.Error(w, http.StatusBadRequest, fmt.Sprintf("Nội dung yêu cầu không hợp lệ: %s", err.Error()))
		return false
	}
	return true
}

func answer(w http.ResponseWriter, resp any, err error) {
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// sessionUser is the signed-in user; API keys can't manage the account's password.
func sessionUser(w http.ResponseWriter, r *http.Request) (string, bool) {
	if middleware.IsAPIKeyRequest(r.Context()) {
		httpx.Error(w, http.StatusForbidden, "API key không được dùng cho thao tác này")
		return "", false
	}
	return middleware.RequireUser(w, r)
}

// @Summary Sign-in methods
// @Description What the sign-in screen can offer on this server
// @Tags Auth
// @Accept json
// @Produce json
// @Success 200 {object} MethodsResponse
// @Failure 400 {object} httpx.ErrorResponse
// @Router /v1/auth/methods [get]
func (h *Handler) Methods(w http.ResponseWriter, r *http.Request) {
	resp, err := h.svc.Methods(r.Context())
	answer(w, resp, err)
}

// @Summary Login With Password
// @Description Sign in with a Kairso email and password
// @Tags Auth
// @Accept json
// @Produce json
// @Param request body PasswordLoginRequest true "Request"
// @Success 200 {object} LoginResponse
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 401 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 429 {object} httpx.ErrorResponse
// @Router /v1/auth/login [post]
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req PasswordLoginRequest
	if !decode(w, r, &req) {
		return
	}
	resp, err := h.svc.Login(r.Context(), req)
	answer(w, resp, err)
}

// @Summary Register With Password
// @Description Create an account with an email and password. When only verified emails may sign up, the answer is emailSent and the account is created from the emailed link.
// @Tags Auth
// @Accept json
// @Produce json
// @Param request body SignUpRequest true "Request"
// @Success 200 {object} LoginResponse
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 409 {object} httpx.ErrorResponse
// @Failure 429 {object} httpx.ErrorResponse
// @Router /v1/auth/register [post]
func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var req SignUpRequest
	if !decode(w, r, &req) {
		return
	}
	locale := "vi"
	if strings.HasPrefix(strings.ToLower(r.Header.Get("Accept-Language")), "en") {
		locale = "en"
	}
	resp, err := h.svc.Register(r.Context(), req, locale)
	answer(w, resp, err)
}

// @Summary Forgot Password
// @Description Email a link to set a new password. Answers the same whether or not the account exists.
// @Tags Auth
// @Accept json
// @Produce json
// @Param request body ForgotPasswordRequest true "Request"
// @Success 204
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 429 {object} httpx.ErrorResponse
// @Router /v1/auth/password/forgot [post]
func (h *Handler) Forgot(w http.ResponseWriter, r *http.Request) {
	var req ForgotPasswordRequest
	if !decode(w, r, &req) {
		return
	}
	if err := h.svc.Forgot(r.Context(), req.Email); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// @Summary Set Password
// @Description Choose a new password with a one-time token (passwordToken, or the token of a link) and sign in
// @Tags Auth
// @Accept json
// @Produce json
// @Param request body SetPasswordRequest true "Request"
// @Success 200 {object} LoginResponse
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 410 {object} httpx.ErrorResponse
// @Router /v1/auth/password/set [post]
func (h *Handler) SetPassword(w http.ResponseWriter, r *http.Request) {
	var req SetPasswordRequest
	if !decode(w, r, &req) {
		return
	}
	resp, err := h.svc.SetPassword(r.Context(), req.Token, req.NewPassword)
	answer(w, resp, err)
}

// @Summary Verify Email
// @Description Confirm an email address with the token of the emailed link
// @Tags Auth
// @Accept json
// @Produce json
// @Param request body VerifyEmailRequest true "Request"
// @Success 204
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 410 {object} httpx.ErrorResponse
// @Router /v1/auth/email/verify [post]
func (h *Handler) VerifyEmail(w http.ResponseWriter, r *http.Request) {
	var req VerifyEmailRequest
	if !decode(w, r, &req) {
		return
	}
	if err := h.svc.VerifyEmail(r.Context(), req.Token); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// @Summary Get Sign In Account
// @Description How the signed-in user can sign in
// @Tags Auth
// @Accept json
// @Produce json
// @Security BearerAuth
// @Success 200 {object} AccountResponse
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 401 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Router /v1/auth/account [get]
func (h *Handler) Account(w http.ResponseWriter, r *http.Request) {
	userID, ok := sessionUser(w, r)
	if !ok {
		return
	}
	resp, err := h.svc.Account(r.Context(), userID)
	answer(w, resp, err)
}

// @Summary Change Password
// @Description Change the password, or add one to an account without. Ends every other session and returns a new one.
// @Tags Auth
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param request body ChangePasswordRequest true "Request"
// @Success 200 {object} LoginResponse
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 401 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 429 {object} httpx.ErrorResponse
// @Router /v1/auth/password/change [post]
func (h *Handler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	userID, ok := sessionUser(w, r)
	if !ok {
		return
	}
	var req ChangePasswordRequest
	if !decode(w, r, &req) {
		return
	}
	resp, err := h.svc.ChangePassword(r.Context(), userID, req.CurrentPassword, req.NewPassword)
	answer(w, resp, err)
}
