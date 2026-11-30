package auth

import (
	"context"
	"errors"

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
	LoginWithFirebase(ctx context.Context, idToken string) (*LoginResponse, error)
	Refresh(ctx context.Context, refreshToken string) (*TokenResponse, error)
}

// Policy is the instance admin's say over sign-in: who may sign up, who is disabled, who becomes admin.
type Policy interface {
	CheckSignup(ctx context.Context, email string, verified bool) error
	AfterLogin(ctx context.Context, userID, email string, verified bool) error
	Active(ctx context.Context, userID string) bool
}

type service struct {
	policy   Policy
	repo     Repository
	verifier FirebaseVerifier
	jwtSvc   jwt.TokenService
	cfg      *config.AppConfig
}

func NewService(repo Repository, verifier FirebaseVerifier, jwtSvc jwt.TokenService, cfg *config.AppConfig) *service {
	return &service{repo: repo, verifier: verifier, jwtSvc: jwtSvc, cfg: cfg}
}

func (s *service) SetPolicy(p Policy) { s.policy = p }

func (s *service) LoginWithFirebase(ctx context.Context, idToken string) (*LoginResponse, error) {
	if s.verifier == nil {
		return nil, ErrFirebaseNotConfigured
	}
	token, err := s.verifier.VerifyIDToken(ctx, idToken)
	if err != nil || token == nil || token.UID == "" {
		return nil, ErrInvalidFirebaseToken
	}
	params := firebaseParamsFromToken(token)
	user, err := s.upsertFirebaseUser(ctx, params)
	if err != nil {
		return nil, err
	}
	if s.policy != nil {
		if err := s.policy.AfterLogin(ctx, user.ID, user.Email, user.EmailVerified); err != nil {
			return nil, err
		}
	}
	accessToken, refreshToken, err := s.jwtSvc.GenerateToken(s.cfg, user.ID)
	if err != nil {
		return nil, err
	}
	resp := mapToLoginResponse(accessToken, refreshToken, user)
	return &resp, nil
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
