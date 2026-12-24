package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/alexcao194/kairso/pkg/httpx"
	"github.com/alexcao194/kairso/pkg/password"
)

const (
	purposeSetup  = "setup"
	purposeReset  = "reset"
	purposeVerify = "verify"
	purposeSignup = "signup"
)

var tokenTTL = map[string]time.Duration{
	purposeSetup:  15 * time.Minute,
	purposeReset:  2 * time.Hour,
	purposeVerify: 48 * time.Hour,
	purposeSignup: 24 * time.Hour,
}

// adminLinkTTL is for links an admin copies and sends by hand.
const adminLinkTTL = 72 * time.Hour

var (
	ErrBadCredentials  = errors.New("Email hoặc mật khẩu không đúng")
	ErrTooManyAttempts = errors.New("Bạn thử quá nhiều lần, hãy đợi 15 phút rồi thử lại")
	ErrInvalidEmail    = errors.New("Email không hợp lệ")
	ErrEmailTaken      = errors.New("Email này đã được dùng cho một tài khoản khác")
	ErrInvalidLink     = errors.New("Liên kết không hợp lệ, đã được dùng hoặc đã hết hạn")
	ErrSamePassword    = errors.New("Mật khẩu mới phải khác mật khẩu cũ")
	ErrWrongPassword   = errors.New("Mật khẩu hiện tại không đúng")
	ErrSetupCode       = errors.New("Mã thiết lập không đúng. Mã được in trong log của máy chủ khi khởi động")
	ErrNotFound        = errors.New("Không tìm thấy tài khoản")
)

func normalizeEmail(raw string) (string, error) {
	raw = strings.ToLower(strings.TrimSpace(raw))
	a, err := mail.ParseAddress(raw)
	if err != nil || a.Address != raw || len(raw) > 320 {
		return "", ErrInvalidEmail
	}
	return raw, nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (s *service) newToken(ctx context.Context, t AuthToken, ttl time.Duration) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	return token, s.repo.InsertToken(ctx, hashToken(token), t, time.Now().Add(ttl))
}

// setupCode proves access to the server's log, for creating the first admin with a password. It is
// derived from the JWT secret, so it survives restarts and needs no storage.
func (s *service) setupCode() string {
	mac := hmac.New(sha256.New, []byte(s.cfg.JWTSecret))
	mac.Write([]byte("kairso first admin setup code"))
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(mac.Sum(nil))[:12]
}

func (s *service) needsAdmin(ctx context.Context) (bool, error) {
	if s.policy == nil {
		return false, nil
	}
	return s.policy.NeedsAdmin(ctx)
}

// AnnounceSetup prints the setup code while the server has no admin. It goes to stdout, which
// `docker compose logs` shows; slog writes to files inside the container.
func (s *service) AnnounceSetup(ctx context.Context) {
	if needs, err := s.needsAdmin(ctx); err == nil && needs {
		fmt.Printf("[kairso] This server has no admin yet. Create the first account with setup_code=%s\n", s.setupCode())
	}
}

func (s *service) Methods(ctx context.Context) (*MethodsResponse, error) {
	needs, err := s.needsAdmin(ctx)
	if err != nil {
		return nil, err
	}
	return &MethodsResponse{
		Firebase: s.verifier != nil, EmailReset: s.canMail(), SetupRequired: needs, MinPasswordLength: password.MinLength,
	}, nil
}

// session finishes a sign-in: policy, tokens, last sign-in time.
func (s *service) session(ctx context.Context, user *AuthUser, bootstrap bool) (*LoginResponse, error) {
	if s.policy != nil {
		if err := s.policy.AfterLogin(ctx, user.ID, user.Email, user.EmailVerified, bootstrap); err != nil {
			return nil, err
		}
	}
	access, refresh, err := s.jwtSvc.GenerateToken(s.cfg, user.ID)
	if err != nil {
		return nil, err
	}
	if err := s.repo.TouchSignIn(ctx, user.ID); err != nil {
		slog.Warn("auth: cannot record sign-in", "error", err)
	}
	resp := mapToLoginResponse(access, refresh, user)
	return &resp, nil
}

func (s *service) Login(ctx context.Context, req PasswordLoginRequest) (*LoginResponse, error) {
	email, err := normalizeEmail(req.Email)
	if err != nil {
		return nil, ErrBadCredentials
	}
	if !s.logins.take(email) {
		return nil, ErrTooManyAttempts
	}
	user, err := s.repo.UserByEmail(ctx, email)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	hash := ""
	if user != nil {
		cred, err := s.repo.Credentials(ctx, user.ID)
		if err != nil {
			return nil, err
		}
		hash = cred.Hash
	}
	ok, err := password.Verify(ctx, req.Password, hash)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrBadCredentials
	}
	s.logins.reset(email)
	return s.session(ctx, user, false)
}

func (s *service) Register(ctx context.Context, req SignUpRequest, locale string) (*LoginResponse, error) {
	email, err := normalizeEmail(req.Email)
	if err != nil {
		return nil, err
	}
	if err := password.Check(req.Password); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(req.Name)
	if len([]rune(name)) > 255 {
		return nil, httpx.Forbidden("Tên quá dài")
	}
	if !s.signups.take(email) {
		return nil, ErrTooManyAttempts
	}

	bootstrap, err := s.needsAdmin(ctx)
	if err != nil {
		return nil, err
	}
	if bootstrap {
		code := strings.ToUpper(strings.TrimSpace(req.SetupCode))
		if !hmac.Equal([]byte(code), []byte(s.setupCode())) {
			return nil, ErrSetupCode
		}
	} else if s.policy != nil {
		if err := s.policy.CheckSignup(ctx, email, false); err != nil {
			// An allow list only trusts verified emails: prove the address first, by email.
			if !s.canMail() || s.policy.CheckSignup(ctx, email, true) != nil {
				return nil, err
			}
			token, err := s.newToken(ctx, AuthToken{Purpose: purposeSignup, Email: email, Name: name}, tokenTTL[purposeSignup])
			if err != nil {
				return nil, err
			}
			s.mail(purposeSignup, email, name, locale, token)
			return &LoginResponse{EmailSent: true}, nil
		}
	}

	hash, err := password.Hash(ctx, req.Password)
	if err != nil {
		return nil, err
	}
	var user *AuthUser
	err = s.repo.ExecTx(ctx, func(r Repository) error {
		if user, err = s.insertUser(ctx, r, name, email, false); err != nil {
			return err
		}
		return r.SetPassword(ctx, user.ID, hash)
	})
	if err != nil {
		return nil, err
	}
	resp, err := s.session(ctx, user, bootstrap)
	if err != nil {
		return nil, err
	}
	if s.canMail() {
		if token, err := s.newToken(ctx, AuthToken{Purpose: purposeVerify, UserID: user.ID, Email: email}, tokenTTL[purposeVerify]); err == nil {
			s.mail(purposeVerify, email, name, locale, token)
		}
	}
	return resp, nil
}

// insertUser creates an account without a Firebase identity. A savepoint per alias isn't needed:
// free aliases are looked up first, and a lost race surfaces as ErrAliasAlreadyExists.
func (s *service) insertUser(ctx context.Context, r Repository, name, email string, verified bool) (*AuthUser, error) {
	if name == "" {
		name = strings.Split(email, "@")[0]
	}
	if _, err := r.UserByEmail(ctx, email); err == nil {
		return nil, ErrEmailTaken
	} else if !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	for _, alias := range aliasCandidates(FirebaseUserParams{Email: email, Name: name, FirebaseUID: uuid.NewString()}) {
		taken, err := r.AliasTaken(ctx, alias)
		if err != nil {
			return nil, err
		}
		if !taken {
			return r.InsertPasswordUser(ctx, name, alias, email, verified)
		}
	}
	return nil, ErrAliasAlreadyExists
}

func (s *service) Forgot(ctx context.Context, rawEmail string) error {
	if !s.canMail() {
		return httpx.Forbidden("Máy chủ này chưa cấu hình gửi email. Hãy nhờ quản trị viên tạo liên kết đặt mật khẩu")
	}
	email, err := normalizeEmail(rawEmail)
	if err != nil {
		return err
	}
	if !s.resets.take(email) {
		return ErrTooManyAttempts
	}
	user, err := s.repo.UserByEmail(ctx, email)
	if errors.Is(err, ErrNotFound) {
		return nil // same answer as for a real account
	}
	if err != nil {
		return err
	}
	token, err := s.newToken(ctx, AuthToken{Purpose: purposeReset, UserID: user.ID, Email: email}, tokenTTL[purposeReset])
	if err != nil {
		return err
	}
	s.mail(purposeReset, email, user.Name, user.Locale, token)
	return nil
}

// SetPassword finishes a setup, reset or sign-up token with a new password and signs in.
func (s *service) SetPassword(ctx context.Context, token, newPassword string) (*LoginResponse, error) {
	if err := password.Check(newPassword); err != nil {
		return nil, err
	}
	tokenHash := hashToken(strings.TrimSpace(token))
	t, err := s.repo.Token(ctx, tokenHash)
	if err != nil {
		return nil, err
	}
	if t.Purpose == purposeVerify {
		return nil, ErrInvalidLink
	}
	if t.UserID != "" {
		cred, err := s.repo.Credentials(ctx, t.UserID)
		if err != nil {
			return nil, err
		}
		if cred.Hash != "" {
			if same, err := password.Verify(ctx, newPassword, cred.Hash); err != nil {
				return nil, err
			} else if same {
				return nil, ErrSamePassword
			}
		}
	}
	hash, err := password.Hash(ctx, newPassword)
	if err != nil {
		return nil, err
	}

	var user *AuthUser
	err = s.repo.ExecTx(ctx, func(r Repository) error {
		// Deleting the token is what makes it work once, even for two requests at a time.
		if err := r.ConsumeToken(ctx, tokenHash); err != nil {
			return err
		}
		if t.Purpose == purposeSignup {
			if s.policy != nil {
				if err := s.policy.CheckSignup(ctx, t.Email, true); err != nil {
					return err
				}
			}
			user, err = s.insertUser(ctx, r, t.Name, t.Email, true)
		} else {
			user, err = r.UserByID(ctx, t.UserID)
		}
		if err != nil {
			return err
		}
		// The link reached the mailbox (Email is only set on links sent by email).
		if t.Purpose == purposeReset && t.Email != "" && strings.EqualFold(t.Email, user.Email) && !user.EmailVerified {
			if err := r.MarkEmailVerified(ctx, user.ID, t.Email); err != nil {
				return err
			}
			// Someone else may have registered this address before its owner: end their access.
			if err := r.RevokeAPIKeys(ctx, user.ID); err != nil {
				return err
			}
			user.EmailVerified = true
		}
		return r.SetPassword(ctx, user.ID, hash)
	})
	if err != nil {
		return nil, err
	}
	if user.Email != "" {
		s.logins.reset(strings.ToLower(user.Email))
	}
	return s.session(ctx, user, false)
}

func (s *service) ChangePassword(ctx context.Context, userID, current, newPassword string) (*LoginResponse, error) {
	if err := password.Check(newPassword); err != nil {
		return nil, err
	}
	user, err := s.repo.UserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if user.Email == "" {
		return nil, httpx.Forbidden("Tài khoản chưa có email nên chưa đặt được mật khẩu")
	}
	cred, err := s.repo.Credentials(ctx, userID)
	if err != nil {
		return nil, err
	}
	if cred.Hash != "" {
		if !s.logins.take(userID) {
			return nil, ErrTooManyAttempts
		}
		ok, err := password.Verify(ctx, current, cred.Hash)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, ErrWrongPassword
		}
		s.logins.reset(userID)
		if current == newPassword {
			return nil, ErrSamePassword
		}
	}
	hash, err := password.Hash(ctx, newPassword)
	if err != nil {
		return nil, err
	}
	if err := s.repo.ExecTx(ctx, func(r Repository) error { return r.SetPassword(ctx, userID, hash) }); err != nil {
		return nil, err
	}
	return s.session(ctx, user, false)
}

func (s *service) VerifyEmail(ctx context.Context, token string) error {
	tokenHash := hashToken(strings.TrimSpace(token))
	t, err := s.repo.Token(ctx, tokenHash)
	if err != nil {
		return err
	}
	if t.Purpose != purposeVerify {
		return ErrInvalidLink
	}
	return s.repo.ExecTx(ctx, func(r Repository) error {
		if err := r.ConsumeToken(ctx, tokenHash); err != nil {
			return err
		}
		return r.MarkEmailVerified(ctx, t.UserID, t.Email)
	})
}

func (s *service) Account(ctx context.Context, userID string) (*AccountResponse, error) {
	user, err := s.repo.UserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	cred, err := s.repo.Credentials(ctx, userID)
	if err != nil {
		return nil, err
	}
	return &AccountResponse{Email: user.Email, EmailVerified: user.EmailVerified, HasPassword: cred.Hash != "", HasFirebase: user.FirebaseUID != ""}, nil
}

// ---------- used by the admin console ----------

// CreateManagedUser creates an account without a password; the person sets one through a link.
func (s *service) CreateManagedUser(ctx context.Context, name, rawEmail string) (string, error) {
	email, err := normalizeEmail(rawEmail)
	if err != nil {
		return "", err
	}
	user, err := s.insertUser(ctx, s.repo, strings.TrimSpace(name), email, false)
	if err != nil {
		return "", err
	}
	return user.ID, nil
}

// IssuePasswordLink returns a one-time token for the set-password page and also emails it when the
// server can. The copy handed to the admin doesn't prove the mailbox, so it carries no email.
func (s *service) IssuePasswordLink(ctx context.Context, userID string) (token string, emailed bool, err error) {
	user, err := s.repo.UserByID(ctx, userID)
	if err != nil {
		return "", false, err
	}
	if user.Email == "" {
		return "", false, httpx.Forbidden("Tài khoản chưa có email, hãy thêm email trước")
	}
	if token, err = s.newToken(ctx, AuthToken{Purpose: purposeReset, UserID: userID}, adminLinkTTL); err != nil {
		return "", false, err
	}
	if s.canMail() {
		mailed, err := s.newToken(ctx, AuthToken{Purpose: purposeReset, UserID: userID, Email: user.Email}, tokenTTL[purposeReset])
		if err != nil {
			return "", false, err
		}
		s.mail(purposeReset, user.Email, user.Name, user.Locale, mailed)
		emailed = true
	}
	return token, emailed, nil
}
