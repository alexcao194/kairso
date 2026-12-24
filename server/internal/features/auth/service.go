package auth

import (
	"context"
	"errors"
	"time"

	"github.com/alexcao194/kairso/internal/config"
	"github.com/alexcao194/kairso/pkg/httpx"
	"github.com/alexcao194/kairso/pkg/jwt"
	"github.com/jackc/pgx/v5"
)

var (
	ErrInvalidFirebaseToken  = errors.New("Firebase token không hợp lệ")
	ErrFirebaseNotConfigured = errors.New("Máy chủ chưa cấu hình xác thực Firebase")
)

type FirebaseVerifier interface {
	VerifyIDToken(ctx context.Context, idToken string) (*FirebaseToken, error)
}

type Service interface {
	LoginWithFirebase(ctx context.Context, req FirebaseLoginRequest) (*LoginResponse, error)
	Refresh(ctx context.Context, refreshToken string) (*TokenResponse, error)

	Methods(ctx context.Context) (*MethodsResponse, error)
	Login(ctx context.Context, req PasswordLoginRequest) (*LoginResponse, error)
	Register(ctx context.Context, req SignUpRequest, locale string) (*LoginResponse, error)
	Forgot(ctx context.Context, email string) error
	SetPassword(ctx context.Context, token, newPassword string) (*LoginResponse, error)
	ChangePassword(ctx context.Context, userID, current, newPassword string) (*LoginResponse, error)
	VerifyEmail(ctx context.Context, token string) error
	Account(ctx context.Context, userID string) (*AccountResponse, error)
}

// Policy is the instance admin's say over sign-in: who may sign up, who is disabled, who becomes admin.
type Policy interface {
	CheckSignup(ctx context.Context, email string, verified bool) error
	// AfterLogin refuses disabled accounts. With bootstrap it may make the user the first admin.
	AfterLogin(ctx context.Context, userID, email string, verified, bootstrap bool) error
	// NeedsAdmin reports that the server has no active admin yet.
	NeedsAdmin(ctx context.Context) (bool, error)
	Active(ctx context.Context, userID string) bool
}

type service struct {
	policy   Policy
	repo     Repository
	verifier FirebaseVerifier
	jwtSvc   jwt.TokenService
	cfg      *config.AppConfig
	mailer   Mailer

	logins, signups, resets *limiter
}

func NewService(repo Repository, verifier FirebaseVerifier, jwtSvc jwt.TokenService, cfg *config.AppConfig) *service {
	return &service{
		repo: repo, verifier: verifier, jwtSvc: jwtSvc, cfg: cfg,
		logins: newLimiter(10, 15*time.Minute), signups: newLimiter(10, 15*time.Minute), resets: newLimiter(3, 15*time.Minute),
	}
}

func (s *service) SetPolicy(p Policy) { s.policy = p }

func (s *service) SetMailer(m Mailer) { s.mailer = m }

func (s *service) LoginWithFirebase(ctx context.Context, req FirebaseLoginRequest) (*LoginResponse, error) {
	if s.verifier == nil {
		return nil, ErrFirebaseNotConfigured
	}
	token, err := s.verifier.VerifyIDToken(ctx, req.IDToken)
	if err != nil || token == nil || token.UID == "" {
		return nil, ErrInvalidFirebaseToken
	}
	params := firebaseParamsFromToken(token)
	user, err := s.upsertFirebaseUser(ctx, params)
	if err != nil {
		return nil, err
	}
	if token.SignInProvider == "password" {
		cred, err := s.repo.Credentials(ctx, user.ID)
		if err != nil {
			return nil, err
		}
		// Once there is a Kairso password, the old one kept by Firebase must stop working.
		if cred.Hash != "" {
			return nil, httpx.Forbidden("Tài khoản này đã đổi sang mật khẩu Kairso. Hãy đăng nhập bằng mật khẩu mới (cập nhật ứng dụng nếu cần)")
		}
		// Apps from before Kairso passwords don't send the flag and still get a session.
		if req.PasswordSetup {
			if s.policy != nil && !s.policy.Active(ctx, user.ID) {
				return nil, httpx.Forbidden("Tài khoản đã bị quản trị viên khoá")
			}
			setup, err := s.newToken(ctx, AuthToken{Purpose: purposeSetup, UserID: user.ID}, tokenTTL[purposeSetup])
			if err != nil {
				return nil, err
			}
			return &LoginResponse{PasswordToken: setup}, nil
		}
	}
	return s.session(ctx, user, true)
}

func (s *service) Refresh(ctx context.Context, refreshToken string) (*TokenResponse, error) {
	claims, err := s.jwtSvc.ValidateToken(refreshToken)
	if err != nil {
		return nil, err
	}
	if claims.TokenType != jwt.TokenTypeRefresh {
		return nil, jwt.ErrInvalidToken
	}
	if s.policy != nil && !s.policy.Active(ctx, claims.UserID) {
		return nil, httpx.Forbidden("Tài khoản đã bị quản trị viên khoá")
	}
	cred, err := s.repo.Credentials(ctx, claims.UserID)
	if err != nil {
		return nil, err
	}
	if claims.IssuedAt == nil || claims.IssuedAt.Before(cred.SessionsValidAfter) {
		return nil, jwt.ErrExpiredToken // the password changed since
	}
	newAccess, newRefresh, err := s.jwtSvc.GenerateToken(s.cfg, claims.UserID)
	if err != nil {
		return nil, err
	}
	resp := mapToTokenResponse(newAccess, newRefresh)
	return &resp, nil
}

func (s *service) upsertFirebaseUser(ctx context.Context, params FirebaseUserParams) (*AuthUser, error) {
	params = normalizeFirebaseUserParams(params)
	if params.FirebaseUID == "" {
		return nil, ErrInvalidFirebaseToken
	}

	updated, err := s.repo.UpdateFirebaseUser(ctx, params)
	if err == nil {
		return updated, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if params.Email != "" {
		if user, err := s.claimByEmail(ctx, params); err != nil || user != nil {
			return user, err
		}
	}
	if s.policy != nil {
		if err := s.policy.CheckSignup(ctx, params.Email, params.EmailVerified); err != nil {
			return nil, err
		}
	}

	for _, alias := range aliasCandidates(params) {
		user, insertErr := s.repo.InsertFirebaseUser(ctx, params, alias)
		if insertErr == nil {
			return user, nil
		}
		if !errors.Is(insertErr, ErrAliasAlreadyExists) {
			return nil, insertErr
		}
	}
	return nil, ErrAliasAlreadyExists
}

// claimByEmail handles a new Firebase identity whose email already has a Kairso account. Only a
// verified email may sign in to it; (nil, nil) means no such account.
func (s *service) claimByEmail(ctx context.Context, params FirebaseUserParams) (*AuthUser, error) {
	user, err := s.repo.UserByEmail(ctx, params.Email)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !params.EmailVerified || user.FirebaseUID != "" {
		return nil, httpx.Forbidden("Email này đã có tài khoản Kairso. Hãy đăng nhập bằng cách bạn dùng trước đây")
	}
	var linked *AuthUser
	err = s.repo.ExecTx(ctx, func(r Repository) error {
		// Nobody proved this address when the account was made, so its password may be someone
		// else's: the proven owner takes over and that access ends.
		if !user.EmailVerified {
			if err := r.SetPassword(ctx, user.ID, ""); err != nil {
				return err
			}
			if err := r.RevokeAPIKeys(ctx, user.ID); err != nil {
				return err
			}
		}
		var err error
		linked, err = r.LinkFirebase(ctx, user.ID, params)
		return err
	})
	return linked, err
}
