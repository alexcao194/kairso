package gitint

import (
	"context"

	"github.com/alexcao194/kairso/internal/database"
	"github.com/alexcao194/kairso/pkg/pgutil"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository interface {
	GetProject(ctx context.Context, projectID pgtype.UUID) (database.GetProjectForGitRow, bool, error)
	IsProjectMember(ctx context.Context, projectID, userID pgtype.UUID) (bool, error)
	CanManageProject(ctx context.Context, projectID, userID pgtype.UUID) (bool, error)
	IsWorkspaceMember(ctx context.Context, workspaceID, userID pgtype.UUID) (bool, error)
	FindMemberByEmail(ctx context.Context, projectID pgtype.UUID, email string) (pgtype.UUID, bool, error)
	GetTaskProject(ctx context.Context, taskID pgtype.UUID) (pgtype.UUID, bool, error)

	GetConnection(ctx context.Context, id pgtype.UUID) (database.GitConnection, bool, error)
	GetConnectionByProject(ctx context.Context, projectID pgtype.UUID) (database.GitConnection, bool, error)
	ListConnections(ctx context.Context, workspaceID pgtype.UUID) ([]database.ListGitConnectionsRow, error)
	UpsertConnection(ctx context.Context, arg database.UpsertGitConnectionParams) (database.GitConnection, error)
	UpdateSecret(ctx context.Context, projectID pgtype.UUID, secret string) (database.GitConnection, bool, error)
	DeleteConnection(ctx context.Context, projectID pgtype.UUID) (int64, error)
	Touch(ctx context.Context, id pgtype.UUID, lastError string) error
	InsertDelivery(ctx context.Context, arg database.InsertGitDeliveryParams) error
	ListDeliveries(ctx context.Context, connectionID pgtype.UUID) ([]database.ListGitDeliveriesRow, error)

	FindTasks(ctx context.Context, projectID pgtype.UUID, seq []int32) ([]database.FindTasksBySequenceRow, error)
	BranchTaskNumbers(ctx context.Context, projectID pgtype.UUID, branch string) ([]int32, error)
	InsertEvent(ctx context.Context, arg database.InsertGitEventParams) (database.GitEvent, error)
	ListEvents(ctx context.Context, arg database.ListGitEventsParams) ([]database.GitEvent, error)
	EventSummary(ctx context.Context, projectID pgtype.UUID) (database.GitEventSummaryRow, error)
	EventFilters(ctx context.Context, projectID pgtype.UUID) ([]database.ListGitEventFiltersRow, error)
	UpsertLink(ctx context.Context, arg database.UpsertTaskGitLinkParams) (database.TaskGitLink, error)
	ListLinks(ctx context.Context, taskID pgtype.UUID) ([]database.TaskGitLink, error)
	UpdatePipeline(ctx context.Context, arg database.UpdateTaskGitLinkPipelineParams) ([]pgtype.UUID, error)
}

type repository struct {
	queries *database.Queries
}

func NewRepository(pool *pgxpool.Pool) Repository {
	return &repository{queries: database.New(pool)}
}

func (r *repository) GetProject(ctx context.Context, projectID pgtype.UUID) (database.GetProjectForGitRow, bool, error) {
	return pgutil.Found(r.queries.GetProjectForGit(ctx, projectID))
}

func (r *repository) IsProjectMember(ctx context.Context, projectID, userID pgtype.UUID) (bool, error) {
	return r.queries.CheckProjectMembership(ctx, database.CheckProjectMembershipParams{UserID: userID, ProjectID: projectID})
}

func (r *repository) CanManageProject(ctx context.Context, projectID, userID pgtype.UUID) (bool, error) {
	return r.queries.CheckProjectManageAuth(ctx, database.CheckProjectManageAuthParams{UserID: userID, ProjectID: projectID})
}

func (r *repository) IsWorkspaceMember(ctx context.Context, workspaceID, userID pgtype.UUID) (bool, error) {
	_, ok, err := pgutil.Found(r.queries.GetCallerWorkspaceRole(ctx, database.GetCallerWorkspaceRoleParams{WorkspaceID: workspaceID, UserID: userID}))
	return ok, err
}

func (r *repository) FindMemberByEmail(ctx context.Context, projectID pgtype.UUID, email string) (pgtype.UUID, bool, error) {
	return pgutil.Found(r.queries.FindProjectMemberByEmail(ctx, database.FindProjectMemberByEmailParams{ProjectID: projectID, Email: email}))
}

func (r *repository) GetTaskProject(ctx context.Context, taskID pgtype.UUID) (pgtype.UUID, bool, error) {
	return pgutil.Found(r.queries.GetTaskProjectForGit(ctx, taskID))
}

func (r *repository) GetConnection(ctx context.Context, id pgtype.UUID) (database.GitConnection, bool, error) {
	return pgutil.Found(r.queries.GetGitConnection(ctx, id))
}

func (r *repository) GetConnectionByProject(ctx context.Context, projectID pgtype.UUID) (database.GitConnection, bool, error) {
	return pgutil.Found(r.queries.GetGitConnectionByProject(ctx, projectID))
}

func (r *repository) ListConnections(ctx context.Context, workspaceID pgtype.UUID) ([]database.ListGitConnectionsRow, error) {
	return r.queries.ListGitConnections(ctx, workspaceID)
}

func (r *repository) UpsertConnection(ctx context.Context, arg database.UpsertGitConnectionParams) (database.GitConnection, error) {
	return r.queries.UpsertGitConnection(ctx, arg)
}

func (r *repository) UpdateSecret(ctx context.Context, projectID pgtype.UUID, secret string) (database.GitConnection, bool, error) {
	return pgutil.Found(r.queries.UpdateGitConnectionSecret(ctx, database.UpdateGitConnectionSecretParams{ProjectID: projectID, Secret: secret}))
}

func (r *repository) DeleteConnection(ctx context.Context, projectID pgtype.UUID) (int64, error) {
	return r.queries.DeleteGitConnection(ctx, projectID)
}

func (r *repository) Touch(ctx context.Context, id pgtype.UUID, lastError string) error {
	return r.queries.TouchGitConnection(ctx, database.TouchGitConnectionParams{ID: id, LastError: lastError})
}

func (r *repository) InsertDelivery(ctx context.Context, arg database.InsertGitDeliveryParams) error {
	if err := r.queries.InsertGitDelivery(ctx, arg); err != nil {
		return err
	}
	return r.queries.PruneGitDeliveries(ctx, arg.ConnectionID)
}

func (r *repository) ListDeliveries(ctx context.Context, connectionID pgtype.UUID) ([]database.ListGitDeliveriesRow, error) {
	return r.queries.ListGitDeliveries(ctx, connectionID)
}

func (r *repository) FindTasks(ctx context.Context, projectID pgtype.UUID, seq []int32) ([]database.FindTasksBySequenceRow, error) {
	if len(seq) == 0 {
		return nil, nil
	}
	return r.queries.FindTasksBySequence(ctx, database.FindTasksBySequenceParams{ProjectID: projectID, SequenceNos: seq})
}

func (r *repository) BranchTaskNumbers(ctx context.Context, projectID pgtype.UUID, branch string) ([]int32, error) {
	if branch == "" {
		return nil, nil
	}
	return r.queries.ListBranchCommitTaskNumbers(ctx, database.ListBranchCommitTaskNumbersParams{ProjectID: projectID, Ref: branch})
}

func (r *repository) InsertEvent(ctx context.Context, arg database.InsertGitEventParams) (database.GitEvent, error) {
	if arg.TaskIds == nil {
		arg.TaskIds = []pgtype.UUID{}
	}
	return r.queries.InsertGitEvent(ctx, arg)
}

func (r *repository) ListEvents(ctx context.Context, arg database.ListGitEventsParams) ([]database.GitEvent, error) {
	return r.queries.ListGitEvents(ctx, arg)
}

func (r *repository) EventSummary(ctx context.Context, projectID pgtype.UUID) (database.GitEventSummaryRow, error) {
	return r.queries.GitEventSummary(ctx, projectID)
}

func (r *repository) EventFilters(ctx context.Context, projectID pgtype.UUID) ([]database.ListGitEventFiltersRow, error) {
	return r.queries.ListGitEventFilters(ctx, projectID)
}

func (r *repository) UpsertLink(ctx context.Context, arg database.UpsertTaskGitLinkParams) (database.TaskGitLink, error) {
	return r.queries.UpsertTaskGitLink(ctx, arg)
}

func (r *repository) ListLinks(ctx context.Context, taskID pgtype.UUID) ([]database.TaskGitLink, error) {
	return r.queries.ListTaskGitLinks(ctx, taskID)
}

func (r *repository) UpdatePipeline(ctx context.Context, arg database.UpdateTaskGitLinkPipelineParams) ([]pgtype.UUID, error) {
	return r.queries.UpdateTaskGitLinkPipeline(ctx, arg)
}
