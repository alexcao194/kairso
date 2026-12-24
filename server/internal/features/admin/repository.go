package admin

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/alexcao194/kairso/internal/database"
	"github.com/alexcao194/kairso/pkg/pgutil"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository is the data access for instance administration.
type Repository interface {
	ExecTx(ctx context.Context, fn func(Repository) error) error

	Settings(ctx context.Context) (database.InstanceSetting, error)
	UpdateSettings(ctx context.Context, actorID string, req AdminUpdateSettingsRequest) (database.InstanceSetting, error)

	UserState(ctx context.Context, userID string) (database.GetUserAdminStateRow, error)
	CountAdmins(ctx context.Context) (int, error)
	SetAdmin(ctx context.Context, userID string, isAdmin bool) error
	SetUserDisabled(ctx context.Context, userID string, disabled bool) error
	RevokeAPIKeys(ctx context.Context, userID string) error
	// UpdateProfile returns ErrAliasTaken or ErrEmailTaken when another account has them.
	UpdateProfile(ctx context.Context, userID, name, alias, email string) error
	DeleteAuthTokens(ctx context.Context, userID string) error
	EmailTaken(ctx context.Context, email string) (bool, error)
	SoftDeleteUser(ctx context.Context, userID string) error
	CountWorkspacesHeld(ctx context.Context, userID string) (int, error)

	Counts(ctx context.Context) (database.AdminCountsRow, error)
	WeeklyGrowth(ctx context.Context, weeks int) ([]database.AdminWeeklyGrowthRow, error)
	WebhookFailures(ctx context.Context) (database.AdminWebhookFailuresRow, error)

	ListUsers(ctx context.Context, q, status string, limit, offset int) ([]database.AdminListUsersRow, error)
	GetUser(ctx context.Context, userID string) (database.AdminListUsersRow, error)
	UserWorkspaces(ctx context.Context, userID string) ([]database.AdminUserWorkspacesRow, error)

	ListWorkspaces(ctx context.Context, q string, limit, offset int) ([]database.AdminListWorkspacesRow, error)
	GetWorkspace(ctx context.Context, workspaceID string) (database.AdminGetWorkspaceRow, error)
	SetWorkspaceDisabled(ctx context.Context, workspaceID string, disabled bool) error
	RenameWorkspace(ctx context.Context, workspaceID, name string) error
	SoftDeleteWorkspace(ctx context.Context, workspaceID string) error
	TransferWorkspace(ctx context.Context, workspaceID, userID string) error

	Audit(ctx context.Context, actorID, action, targetType, targetID string, detail map[string]any) error
	ListAudit(ctx context.Context, limit, offset int) ([]database.AdminListAuditRow, error)

	Ping(ctx context.Context) error
	MigrationVersion(ctx context.Context) (int64, error)
}

// ErrNotFound means the user or workspace does not exist (or was deleted).
var ErrNotFound = errors.New("Không tìm thấy dữ liệu")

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
	txRepo := &repository{queries: r.queries.WithTx(tx), db: r.db}
	if err := fn(txRepo); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	return tx.Commit(ctx)
}

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func uuidArg(id string) (pgtype.UUID, error) {
	u, err := pgutil.ParseUUID(id)
	if err != nil {
		return pgtype.UUID{}, ErrNotFound
	}
	return u, nil
}

func textOrNull(s string) pgtype.Text {
	if s == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: s, Valid: true}
}

func (r *repository) Settings(ctx context.Context) (database.InstanceSetting, error) {
	return r.queries.GetInstanceSettings(ctx)
}

func (r *repository) UpdateSettings(ctx context.Context, actorID string, req AdminUpdateSettingsRequest) (database.InstanceSetting, error) {
	actor, _ := pgutil.ParseUUID(actorID)
	return r.queries.UpdateInstanceSettings(ctx, database.UpdateInstanceSettingsParams{
		InstanceName:         req.InstanceName,
		SignupMode:           req.SignupMode,
		AllowedDomains:       nonNil(req.AllowedDomains),
		AllowedEmails:        nonNil(req.AllowedEmails),
		MaxWorkspacesPerUser: int32(req.MaxWorkspacesPerUser),
		Announcement:         req.Announcement,
		AnnouncementLevel:    req.AnnouncementLevel,
		UpdatedBy:            actor,
	})
}

func (r *repository) UserState(ctx context.Context, userID string) (database.GetUserAdminStateRow, error) {
	id, err := uuidArg(userID)
	if err != nil {
		return database.GetUserAdminStateRow{}, err
	}
	row, err := r.queries.GetUserAdminState(ctx, id)
	return row, notFound(err)
}

func (r *repository) CountAdmins(ctx context.Context) (int, error) {
	n, err := r.queries.CountInstanceAdmins(ctx)
	return int(n), err
}

func (r *repository) SetAdmin(ctx context.Context, userID string, isAdmin bool) error {
	id, err := uuidArg(userID)
	if err != nil {
		return err
	}
	return r.queries.SetUserInstanceAdmin(ctx, database.SetUserInstanceAdminParams{IsAdmin: isAdmin, ID: id})
}

func (r *repository) SetUserDisabled(ctx context.Context, userID string, disabled bool) error {
	id, err := uuidArg(userID)
	if err != nil {
		return err
	}
	return r.queries.SetUserDisabled(ctx, database.SetUserDisabledParams{Disabled: disabled, ID: id})
}

func (r *repository) RevokeAPIKeys(ctx context.Context, userID string) error {
	id, err := uuidArg(userID)
	if err != nil {
		return err
	}
	return r.queries.RevokeUserApiKeys(ctx, id)
}

func (r *repository) SoftDeleteUser(ctx context.Context, userID string) error {
	id, err := uuidArg(userID)
	if err != nil {
		return err
	}
	if err := r.queries.DeleteUserCredentials(ctx, id); err != nil {
		return err
	}
	if err := r.queries.DeleteUserAuthTokens(ctx, id); err != nil {
		return err
	}
	return r.queries.SoftDeleteUser(ctx, id)
}

func (r *repository) UpdateProfile(ctx context.Context, userID, name, alias, email string) error {
	id, err := uuidArg(userID)
	if err != nil {
		return err
	}
	err = r.queries.AdminUpdateUserProfile(ctx, database.AdminUpdateUserProfileParams{ID: id, Name: name, Alias: alias, Email: email})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		if pgutil.IsAliasConflict(err) {
			return ErrAliasTaken
		}
		return ErrEmailTaken
	}
	return err
}

func (r *repository) EmailTaken(ctx context.Context, email string) (bool, error) {
	_, err := r.queries.GetUserByEmail(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func (r *repository) DeleteAuthTokens(ctx context.Context, userID string) error {
	id, err := uuidArg(userID)
	if err != nil {
		return err
	}
	return r.queries.DeleteUserAuthTokens(ctx, id)
}

func (r *repository) CountWorkspacesHeld(ctx context.Context, userID string) (int, error) {
	id, err := uuidArg(userID)
	if err != nil {
		return 0, err
	}
	n, err := r.queries.CountUserWorkspacesHeld(ctx, id)
	return int(n), err
}

func (r *repository) Counts(ctx context.Context) (database.AdminCountsRow, error) {
	return r.queries.AdminCounts(ctx)
}

func (r *repository) WeeklyGrowth(ctx context.Context, weeks int) ([]database.AdminWeeklyGrowthRow, error) {
	return r.queries.AdminWeeklyGrowth(ctx, int32(weeks))
}

func (r *repository) WebhookFailures(ctx context.Context) (database.AdminWebhookFailuresRow, error) {
	return r.queries.AdminWebhookFailures(ctx)
}

func (r *repository) ListUsers(ctx context.Context, q, status string, limit, offset int) ([]database.AdminListUsersRow, error) {
	return r.queries.AdminListUsers(ctx, database.AdminListUsersParams{
		Q: textOrNull(q), Status: textOrNull(status), RowLimit: int32(limit), RowOffset: int32(offset),
	})
}

func (r *repository) GetUser(ctx context.Context, userID string) (database.AdminListUsersRow, error) {
	id, err := uuidArg(userID)
	if err != nil {
		return database.AdminListUsersRow{}, err
	}
	row, err := r.queries.AdminGetUser(ctx, id)
	return database.AdminListUsersRow(row), notFound(err)
}

func (r *repository) UserWorkspaces(ctx context.Context, userID string) ([]database.AdminUserWorkspacesRow, error) {
	id, err := uuidArg(userID)
	if err != nil {
		return nil, err
	}
	return r.queries.AdminUserWorkspaces(ctx, id)
}

func (r *repository) ListWorkspaces(ctx context.Context, q string, limit, offset int) ([]database.AdminListWorkspacesRow, error) {
	return r.queries.AdminListWorkspaces(ctx, database.AdminListWorkspacesParams{
		Q: textOrNull(q), RowLimit: int32(limit), RowOffset: int32(offset),
	})
}

func (r *repository) GetWorkspace(ctx context.Context, workspaceID string) (database.AdminGetWorkspaceRow, error) {
	id, err := uuidArg(workspaceID)
	if err != nil {
		return database.AdminGetWorkspaceRow{}, err
	}
	row, err := r.queries.AdminGetWorkspace(ctx, id)
	return row, notFound(err)
}

func (r *repository) SetWorkspaceDisabled(ctx context.Context, workspaceID string, disabled bool) error {
	id, err := uuidArg(workspaceID)
	if err != nil {
		return err
	}
	return r.queries.SetWorkspaceDisabled(ctx, database.SetWorkspaceDisabledParams{Disabled: disabled, ID: id})
}

func (r *repository) RenameWorkspace(ctx context.Context, workspaceID, name string) error {
	id, err := uuidArg(workspaceID)
	if err != nil {
		return err
	}
	return r.queries.AdminRenameWorkspace(ctx, database.AdminRenameWorkspaceParams{ID: id, Name: name})
}

func (r *repository) SoftDeleteWorkspace(ctx context.Context, workspaceID string) error {
	id, err := uuidArg(workspaceID)
	if err != nil {
		return err
	}
	return r.queries.AdminSoftDeleteWorkspace(ctx, id)
}

// TransferWorkspace makes userID the only holder; previous holders become admins. Run it in a tx.
func (r *repository) TransferWorkspace(ctx context.Context, workspaceID, userID string) error {
	ws, err := uuidArg(workspaceID)
	if err != nil {
		return err
	}
	user, err := uuidArg(userID)
	if err != nil {
		return err
	}
	if err := r.queries.DemoteWorkspaceHolders(ctx, ws); err != nil {
		return err
	}
	return r.queries.UpsertWorkspaceHolder(ctx, database.UpsertWorkspaceHolderParams{WorkspaceID: ws, UserID: user})
}

func (r *repository) Audit(ctx context.Context, actorID, action, targetType, targetID string, detail map[string]any) error {
	if detail == nil {
		detail = map[string]any{}
	}
	raw, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	actor, _ := pgutil.ParseUUID(actorID)
	target, _ := pgutil.ParseUUID(targetID)
	return r.queries.InsertAdminAudit(ctx, database.InsertAdminAuditParams{
		ActorID: actor, Action: action, TargetType: targetType, TargetID: target, Detail: raw,
	})
}

func (r *repository) ListAudit(ctx context.Context, limit, offset int) ([]database.AdminListAuditRow, error) {
	return r.queries.AdminListAudit(ctx, database.AdminListAuditParams{RowLimit: int32(limit), RowOffset: int32(offset)})
}

func (r *repository) Ping(ctx context.Context) error {
	return r.db.Ping(ctx)
}

// MigrationVersion reads goose's bookkeeping table, which sqlc does not know about.
func (r *repository) MigrationVersion(ctx context.Context) (int64, error) {
	var v pgtype.Int8
	err := r.db.QueryRow(ctx, `SELECT max(version_id) FROM goose_db_version WHERE is_applied`).Scan(&v)
	return v.Int64, err
}
