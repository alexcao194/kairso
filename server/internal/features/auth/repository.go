package auth

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/alexcao194/kairso/internal/database"
	"github.com/alexcao194/kairso/internal/i18n"
	"github.com/alexcao194/kairso/pkg/pgutil"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrAliasAlreadyExists = errors.New("Alias đã tồn tại")

type Repository interface {
	ExecTx(ctx context.Context, fn func(Repository) error) error
	UpdateFirebaseUser(ctx context.Context, params FirebaseUserParams) (*AuthUser, error)
	InsertFirebaseUser(ctx context.Context, params FirebaseUserParams, alias string) (*AuthUser, error)
	LinkFirebase(ctx context.Context, userID string, params FirebaseUserParams) (*AuthUser, error)

	UserByID(ctx context.Context, userID string) (*AuthUser, error)
	UserByEmail(ctx context.Context, email string) (*AuthUser, error)
	AliasTaken(ctx context.Context, alias string) (bool, error)
	InsertPasswordUser(ctx context.Context, name, alias, email string, verified bool) (*AuthUser, error)
	TouchSignIn(ctx context.Context, userID string) error
	MarkEmailVerified(ctx context.Context, userID, email string) error

	// Credentials is empty when the account has no password.
	Credentials(ctx context.Context, userID string) (Credentials, error)
	// SetPassword stores the hash ("" removes the password), ends older sessions and drops the
	// user's other setup and reset tokens.
	SetPassword(ctx context.Context, userID, hash string) error
	RevokeAPIKeys(ctx context.Context, userID string) error

	InsertToken(ctx context.Context, tokenHash string, t AuthToken, expiresAt time.Time) error
	Token(ctx context.Context, tokenHash string) (AuthToken, error)
	ConsumeToken(ctx context.Context, tokenHash string) error
}

type repository struct {
	queries *database.Queries
	db      *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) Repository {
	return &repository{queries: database.New(pool), db: pool}
}

func (r *repository) ExecTx(ctx context.Context, fn func(Repository) error) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	txRepo := &repository{
		queries: r.queries.WithTx(tx),
		db:      r.db,
	}
	if err := fn(txRepo); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	return tx.Commit(ctx)
}

func (r *repository) UpdateFirebaseUser(ctx context.Context, params FirebaseUserParams) (*AuthUser, error) {
	row, err := r.queries.UpdateFirebaseUser(ctx, database.UpdateFirebaseUserParams{
		FirebaseUid:   pgutil.TextOrNull(params.FirebaseUID),
		Name:          params.Name,
		Avatar:        params.Avatar,
		Email:         params.Email,
		EmailVerified: params.EmailVerified,
		Provider:      params.Provider,
	})
	if err != nil {
		return nil, mapUniqueViolation(err)
	}
	return authUserFromDatabaseUser(row), nil
}

func (r *repository) InsertFirebaseUser(ctx context.Context, params FirebaseUserParams, alias string) (*AuthUser, error) {
	name := params.Name
	if name == "" {
		if params.Email != "" {
			name = strings.Split(params.Email, "@")[0]
		} else {
			name = params.FirebaseUID
		}
	}

	row, err := r.queries.InsertFirebaseUser(ctx, database.InsertFirebaseUserParams{
		Name:             name,
		Alias:            alias,
		Column3:          params.Avatar,
		FirebaseUid:      pgutil.TextOrNull(params.FirebaseUID),
		Column5:          params.Email,
		EmailVerified:    params.EmailVerified,
		FirebaseProvider: params.Provider,
		Locale:           i18n.FromContext(ctx),
	})
	if err != nil {
		return nil, mapUniqueViolation(err)
	}
	return authUserFromDatabaseUser(row), nil
}

func userOr(row database.User, err error) (*AuthUser, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, mapUniqueViolation(err)
	}
	return authUserFromDatabaseUser(row), nil
}

func (r *repository) LinkFirebase(ctx context.Context, userID string, params FirebaseUserParams) (*AuthUser, error) {
	id, err := pgutil.ParseUUID(userID)
	if err != nil {
		return nil, ErrNotFound
	}
	return userOr(r.queries.LinkFirebaseUser(ctx, database.LinkFirebaseUserParams{
		ID: id, FirebaseUid: pgutil.TextOrNull(params.FirebaseUID), Provider: params.Provider, Avatar: params.Avatar,
	}))
}

func (r *repository) UserByID(ctx context.Context, userID string) (*AuthUser, error) {
	id, err := pgutil.ParseUUID(userID)
	if err != nil {
		return nil, ErrNotFound
	}
	return userOr(r.queries.GetUserByID(ctx, id))
}

func (r *repository) UserByEmail(ctx context.Context, email string) (*AuthUser, error) {
	return userOr(r.queries.GetUserByEmail(ctx, email))
}

func (r *repository) AliasTaken(ctx context.Context, alias string) (bool, error) {
	_, err := r.queries.GetUserByAlias(ctx, alias)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func (r *repository) InsertPasswordUser(ctx context.Context, name, alias, email string, verified bool) (*AuthUser, error) {
	return userOr(r.queries.InsertPasswordUser(ctx, database.InsertPasswordUserParams{
		Name: name, Alias: alias, Email: pgutil.TextOrNull(email), EmailVerified: verified, Locale: i18n.FromContext(ctx),
	}))
}

func (r *repository) TouchSignIn(ctx context.Context, userID string) error {
	id, err := pgutil.ParseUUID(userID)
	if err != nil {
		return err
	}
	return r.queries.TouchUserSignIn(ctx, id)
}

func (r *repository) MarkEmailVerified(ctx context.Context, userID, email string) error {
	id, err := pgutil.ParseUUID(userID)
	if err != nil {
		return err
	}
	return r.queries.MarkUserEmailVerified(ctx, database.MarkUserEmailVerifiedParams{ID: id, Email: email})
}

func (r *repository) Credentials(ctx context.Context, userID string) (Credentials, error) {
	id, err := pgutil.ParseUUID(userID)
	if err != nil {
		return Credentials{}, err
	}
	row, err := r.queries.GetUserCredentials(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Credentials{}, nil
	}
	return Credentials{Hash: pgutil.Text(row.PasswordHash), SessionsValidAfter: row.SessionsValidAfter.Time}, err
}

func (r *repository) SetPassword(ctx context.Context, userID, hash string) error {
	id, err := pgutil.ParseUUID(userID)
	if err != nil {
		return err
	}
	// JWT times are whole seconds: round down so the session issued right after this one counts.
	now := time.Now().Truncate(time.Second)
	if err := r.queries.UpsertUserPassword(ctx, database.UpsertUserPasswordParams{
		UserID: id, PasswordHash: pgutil.TextOrNull(hash), SessionsValidAfter: pgutil.Timestamptz(&now),
	}); err != nil {
		return err
	}
	return r.queries.DeleteUserPasswordTokens(ctx, id)
}

func (r *repository) RevokeAPIKeys(ctx context.Context, userID string) error {
	id, err := pgutil.ParseUUID(userID)
	if err != nil {
		return err
	}
	return r.queries.RevokeUserApiKeys(ctx, id)
}

func (r *repository) InsertToken(ctx context.Context, tokenHash string, t AuthToken, expiresAt time.Time) error {
	userID, err := pgutil.UUIDOrNull(t.UserID)
	if err != nil {
		return err
	}
	if err := r.queries.DeleteExpiredAuthTokens(ctx); err != nil {
		return err
	}
	return r.queries.InsertAuthToken(ctx, database.InsertAuthTokenParams{
		TokenHash: tokenHash, Purpose: t.Purpose, UserID: userID, Email: t.Email, Name: t.Name, ExpiresAt: pgutil.Timestamptz(&expiresAt),
	})
}

func (r *repository) Token(ctx context.Context, tokenHash string) (AuthToken, error) {
	row, err := r.queries.GetAuthToken(ctx, tokenHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return AuthToken{}, ErrInvalidLink
	}
	if err != nil {
		return AuthToken{}, err
	}
	t := AuthToken{Purpose: row.Purpose, Email: row.Email, Name: row.Name}
	if row.UserID.Valid {
		t.UserID = pgutil.UUIDToString(row.UserID)
	}
	return t, nil
}

func (r *repository) ConsumeToken(ctx context.Context, tokenHash string) error {
	_, err := r.queries.ConsumeAuthToken(ctx, tokenHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrInvalidLink
	}
	return err
}
