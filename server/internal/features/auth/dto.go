package auth

import (
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/alexcao194/kairso/internal/database"
	"github.com/alexcao194/kairso/pkg/firebase"
	"github.com/alexcao194/kairso/pkg/pgutil"
)

type FirebaseLoginRequest struct {
	IDToken string `json:"idToken"`
	// PasswordSetup: the client can handle passwordToken in the answer. Accounts that signed in
	// with a Firebase email password must then choose a new Kairso password before they get a session.
	PasswordSetup bool `json:"passwordSetup,omitempty"`
}

type PasswordLoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type SignUpRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Name     string `json:"name,omitempty"`
	// SetupCode is needed for the first account of a server (setupRequired); it is in the server log.
	SetupCode string `json:"setupCode,omitempty"`
}

type ForgotPasswordRequest struct {
	Email string `json:"email"`
}

type SetPasswordRequest struct {
	Token       string `json:"token"`
	NewPassword string `json:"newPassword"`
}

type ChangePasswordRequest struct {
	// CurrentPassword is required when the account already has a password.
	CurrentPassword string `json:"currentPassword,omitempty"`
	NewPassword     string `json:"newPassword"`
}

type VerifyEmailRequest struct {
	Token string `json:"token"`
}

// MethodsResponse tells the sign-in screen what this server offers. Email + password always works.
type MethodsResponse struct {
	Firebase          bool `json:"firebase"`
	EmailReset        bool `json:"emailReset"`
	SetupRequired     bool `json:"setupRequired"`
	MinPasswordLength int  `json:"minPasswordLength"`
}

type AccountResponse struct {
	Email         string `json:"email,omitempty"`
	EmailVerified bool   `json:"emailVerified"`
	HasPassword   bool   `json:"hasPassword"`
	HasFirebase   bool   `json:"hasFirebase"`
}

// AuthToken is a one-time token. Email is set when the token was sent to that address.
type AuthToken struct {
	Purpose, UserID, Email, Name string
}

type Credentials struct {
	Hash               string
	SessionsValidAfter time.Time
}

var ErrInvalidAlias = errors.New("Alias phải gồm 3–32 ký tự: chữ thường, chữ số hoặc dấu gạch ngang")

type RefreshRequest struct {
	RefreshToken string `json:"refreshToken"`
}

type TokenResponse struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
}

// LoginResponse is a session, or the step that has to come first: PasswordToken (choose a new
// password with POST /v1/auth/password/set) or EmailSent (finish from the link in the email).
type LoginResponse struct {
	AccessToken   string            `json:"accessToken,omitempty"`
	RefreshToken  string            `json:"refreshToken,omitempty"`
	User          *AuthUserResponse `json:"user,omitempty"`
	PasswordToken string            `json:"passwordToken,omitempty"`
	EmailSent     bool              `json:"emailSent,omitempty"`
}

type FirebaseToken struct {
	UID            string
	Email          string
	EmailVerified  bool
	Name           string
	Picture        string
	SignInProvider string
}

type FirebaseUserParams struct {
	FirebaseUID   string
	Email         string
	EmailVerified bool
	Name          string
	Avatar        string
	Provider      string
}

type AuthUser struct {
	ID            string
	CreatedAt     time.Time `swaggertype:"string" format:"date-time"`
	UpdatedAt     time.Time `swaggertype:"string" format:"date-time"`
	Name          string
	Alias         string
	Avatar        string
	FirebaseUID   string
	Email         string
	EmailVerified bool
	Provider      string
	Locale        string
	LastSignInAt  *time.Time `swaggertype:"string" format:"date-time"`
}

type AuthUserResponse struct {
	ID            string    `json:"id"`
	CreatedAt     time.Time `json:"createdAt" swaggertype:"string" format:"date-time"`
	UpdatedAt     time.Time `json:"updatedAt" swaggertype:"string" format:"date-time"`
	Name          string    `json:"name"`
	Alias         string    `json:"alias"`
	Avatar        string    `json:"avatar,omitempty"`
	Email         string    `json:"email,omitempty"`
	EmailVerified bool      `json:"emailVerified"`
}

type authUserRow struct {
	ID            pgtype.UUID
	CreatedAt     time.Time
	UpdatedAt     time.Time
	Name          string
	Alias         string
	Avatar        pgtype.Text
	FirebaseUID   string
	Email         pgtype.Text
	EmailVerified bool
	Provider      string
	Locale        string
	LastSignInAt  pgtype.Timestamptz
}

func mapToTokenResponse(accessToken, refreshToken string) TokenResponse {
	return TokenResponse{AccessToken: accessToken, RefreshToken: refreshToken}
}

func mapToLoginResponse(accessToken, refreshToken string, user *AuthUser) LoginResponse {
	u := AuthUserResponseFromModel(user)
	return LoginResponse{AccessToken: accessToken, RefreshToken: refreshToken, User: &u}
}

func AuthUserResponseFromModel(user *AuthUser) AuthUserResponse {
	if user == nil {
		return AuthUserResponse{}
	}
	return AuthUserResponse{
		ID:            user.ID,
		CreatedAt:     user.CreatedAt,
		UpdatedAt:     user.UpdatedAt,
		Name:          user.Name,
		Alias:         user.Alias,
		Avatar:        user.Avatar,
		Email:         user.Email,
		EmailVerified: user.EmailVerified,
	}
}

func authUserFromRow(row authUserRow) *AuthUser {
	userID := ""
	if row.ID.Valid {
		userID = uuid.UUID(row.ID.Bytes).String()
	}
	return &AuthUser{
		ID:            userID,
		CreatedAt:     row.CreatedAt,
		UpdatedAt:     row.UpdatedAt,
		Name:          row.Name,
		Alias:         row.Alias,
		Avatar:        pgutil.Text(row.Avatar),
		FirebaseUID:   row.FirebaseUID,
		Email:         pgutil.Text(row.Email),
		EmailVerified: row.EmailVerified,
		Provider:      row.Provider,
		Locale:        row.Locale,
		LastSignInAt:  pgutil.TimePtr(row.LastSignInAt),
	}
}

func authUserFromDatabaseUser(row database.User) *AuthUser {
	return authUserFromRow(authUserRow{
		ID:            row.ID,
		CreatedAt:     row.CreatedAt.Time,
		UpdatedAt:     row.UpdatedAt.Time,
		Name:          row.Name,
		Alias:         row.Alias,
		Avatar:        row.Avatar,
		FirebaseUID:   pgutil.Text(row.FirebaseUid),
		Email:         row.Email,
		EmailVerified: row.EmailVerified,
		Provider:      row.FirebaseProvider,
		Locale:        row.Locale,
		LastSignInAt:  row.LastSignInAt,
	})
}

func firebaseParamsFromToken(token *FirebaseToken) FirebaseUserParams {
	if token == nil {
		return FirebaseUserParams{}
	}
	provider := strings.TrimSpace(token.SignInProvider)
	if provider == "" {
		provider = "firebase"
	}
	return FirebaseUserParams{
		FirebaseUID:   strings.TrimSpace(token.UID),
		Email:         strings.TrimSpace(strings.ToLower(token.Email)),
		EmailVerified: token.EmailVerified,
		Name:          strings.TrimSpace(token.Name),
		Avatar:        strings.TrimSpace(token.Picture),
		Provider:      provider,
	}
}

func aliasBaseFromFirebaseToken(params FirebaseUserParams) string {
	base := ""
	if params.Email != "" {
		base = strings.Split(params.Email, "@")[0]
	}
	if base == "" {
		base = params.Name
	}
	if base == "" {
		base = params.FirebaseUID
	}
	return slugifyAlias(base)
}

func slugifyAlias(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	re := regexp.MustCompile(`[^a-z0-9]+`)
	value = re.ReplaceAllString(value, "-")
	value = strings.Trim(value, "-")
	return value
}

func mapFirebaseToken(token *firebase.Token) *FirebaseToken {
	if token == nil {
		return nil
	}
	return &FirebaseToken{
		UID:            token.UID,
		Email:          token.Email,
		EmailVerified:  token.EmailVerified,
		Name:           token.Name,
		Picture:        token.Picture,
		SignInProvider: token.SignInProvider,
	}
}

func normalizeFirebaseUserParams(params FirebaseUserParams) FirebaseUserParams {
	params.FirebaseUID = strings.TrimSpace(params.FirebaseUID)
	params.Email = strings.ToLower(strings.TrimSpace(params.Email))
	params.Name = strings.TrimSpace(params.Name)
	params.Avatar = strings.TrimSpace(params.Avatar)
	params.Provider = strings.TrimSpace(params.Provider)
	if params.Provider == "" {
		params.Provider = "firebase"
	}
	return params
}

func aliasCandidates(params FirebaseUserParams) []string {
	base := normalizeGeneratedAlias(aliasBaseFromFirebaseToken(params))
	suffix := aliasSuffix(params.FirebaseUID)
	if suffix == "" {
		return []string{base}
	}
	prefix := strings.Trim(base, "-")
	maxPrefixLen := 32 - len(suffix) - 1
	if len(prefix) > maxPrefixLen {
		prefix = strings.Trim(prefix[:maxPrefixLen], "-")
	}
	if len(prefix) < 3 {
		prefix = "user"
	}
	return []string{base, normalizeGeneratedAlias(prefix + "-" + suffix)}
}

func normalizeGeneratedAlias(alias string) string {
	alias = strings.Trim(strings.ToLower(strings.TrimSpace(alias)), "-")
	if len(alias) > 32 {
		alias = strings.Trim(alias[:32], "-")
	}
	if len(alias) < 3 {
		alias = "user"
	}
	if len(alias) > 32 {
		alias = alias[:32]
	}
	return alias
}

func aliasSuffix(firebaseUID string) string {
	firebaseUID = strings.TrimSpace(firebaseUID)
	if firebaseUID == "" {
		return ""
	}
	sum := sha1.Sum([]byte(firebaseUID))
	return hex.EncodeToString(sum[:])[:8]
}

func mapUniqueViolation(err error) error {
	if pgutil.IsAliasConflict(err) {
		return ErrAliasAlreadyExists
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "users_email_key" {
		return ErrEmailTaken
	}
	return err
}
