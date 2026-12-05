package jira

import (
	"context"

	"github.com/alexcao194/kairso/internal/database"
	"github.com/alexcao194/kairso/pkg/pgutil"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository interface {
	// WithTx runs fn on a repository bound to one transaction; the service decides when.
	WithTx(ctx context.Context, fn func(Repository) error) error

	GetProject(ctx context.Context, projectID pgtype.UUID) (database.GetProjectForGitRow, bool, error)
	IsProjectMember(ctx context.Context, projectID, userID pgtype.UUID) (bool, error)
	CanManageProject(ctx context.Context, projectID, userID pgtype.UUID) (bool, error)
	ListMembers(ctx context.Context, projectID pgtype.UUID) ([]database.ListJiraAssignableMembersRow, error)

	CreateImport(ctx context.Context, arg database.CreateJiraImportParams) (database.GetJiraImportRow, error)
	GetImport(ctx context.Context, id pgtype.UUID) (database.GetJiraImportRow, bool, error)
	ListImports(ctx context.Context, projectID pgtype.UUID) ([]database.GetJiraImportRow, error)
	GetImportIssues(ctx context.Context, id pgtype.UUID) ([]byte, error)
	SetFetched(ctx context.Context, arg database.SetJiraImportFetchedParams) error
	StartRun(ctx context.Context, id pgtype.UUID) (bool, error)
	SetProgress(ctx context.Context, id pgtype.UUID, progress, total int) error
	Finish(ctx context.Context, id pgtype.UUID, result []byte) error
	Fail(ctx context.Context, id pgtype.UUID, msg string) error
	FailInterrupted(ctx context.Context, msg string) error
	DeleteImport(ctx context.Context, id pgtype.UUID) error
	PurgeOld(ctx context.Context) error

	ListLinkedIssues(ctx context.Context, projectID pgtype.UUID) ([]database.ListJiraLinkedIssuesRow, error)
	UpsertIssueLink(ctx context.Context, arg database.UpsertJiraIssueLinkParams) error
	ListModules(ctx context.Context, projectID pgtype.UUID) ([]database.ListJiraProjectModulesRow, error)
	ListLabels(ctx context.Context, projectID pgtype.UUID) ([]database.ListJiraProjectLabelsRow, error)
	ReserveSequence(ctx context.Context, projectID pgtype.UUID, n int) (int32, error)
	InsertModule(ctx context.Context, arg database.InsertImportedModuleParams) (pgtype.UUID, error)
	InsertSprint(ctx context.Context, arg database.CreateModuleSprintParams) error
	InsertLabel(ctx context.Context, arg database.CreateTaskLabelParams) (pgtype.UUID, error)
	InsertTask(ctx context.Context, arg database.InsertImportedTaskParams) (pgtype.UUID, error)
	AttachLabel(ctx context.Context, taskID, labelID pgtype.UUID) error
	InsertWorker(ctx context.Context, taskID, userID pgtype.UUID) error
	InsertComment(ctx context.Context, arg database.InsertImportedTaskCommentParams) error
	InsertAttachment(ctx context.Context, arg database.CreateEntityAttachmentParams) error

	ExportTasks(ctx context.Context, projectID pgtype.UUID) ([]database.ListJiraExportTasksRow, error)
	ExportModules(ctx context.Context, projectID pgtype.UUID) ([]database.ListJiraExportModulesRow, error)
	ExportSprints(ctx context.Context, projectID pgtype.UUID) ([]database.ListJiraExportSprintsRow, error)
	ExportWorkers(ctx context.Context, projectID pgtype.UUID) ([]database.ListJiraExportWorkersRow, error)
	ExportLabels(ctx context.Context, projectID pgtype.UUID) ([]database.ListJiraExportLabelsRow, error)
	ExportComments(ctx context.Context, projectID pgtype.UUID) ([]database.ListJiraExportCommentsRow, error)
	ExportAttachments(ctx context.Context, projectID pgtype.UUID) ([]database.ListJiraExportAttachmentsRow, error)
	ExportIssueKeys(ctx context.Context, projectID pgtype.UUID) ([]database.ListJiraExportIssueKeysRow, error)
}

type repository struct {
	pool    *pgxpool.Pool
	queries *database.Queries
}

func NewRepository(pool *pgxpool.Pool) Repository {
	return &repository{pool: pool, queries: database.New(pool)}
}

func (r *repository) WithTx(ctx context.Context, fn func(Repository) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := fn(&repository{pool: r.pool, queries: r.queries.WithTx(tx)}); err != nil {
		return err
	}
	return tx.Commit(ctx)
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

func (r *repository) ListMembers(ctx context.Context, projectID pgtype.UUID) ([]database.ListJiraAssignableMembersRow, error) {
	return r.queries.ListJiraAssignableMembers(ctx, projectID)
}

func (r *repository) CreateImport(ctx context.Context, arg database.CreateJiraImportParams) (database.GetJiraImportRow, error) {
	row, err := r.queries.CreateJiraImport(ctx, arg)
	return database.GetJiraImportRow(row), err
}

func (r *repository) GetImport(ctx context.Context, id pgtype.UUID) (database.GetJiraImportRow, bool, error) {
	return pgutil.Found(r.queries.GetJiraImport(ctx, id))
}

func (r *repository) ListImports(ctx context.Context, projectID pgtype.UUID) ([]database.GetJiraImportRow, error) {
	rows, err := r.queries.ListJiraImports(ctx, projectID)
	if err != nil {
		return nil, err
	}
	out := make([]database.GetJiraImportRow, len(rows))
	for i, row := range rows {
		out[i] = database.GetJiraImportRow(row)
	}
	return out, nil
}

func (r *repository) GetImportIssues(ctx context.Context, id pgtype.UUID) ([]byte, error) {
	return r.queries.GetJiraImportIssues(ctx, id)
}

func (r *repository) SetFetched(ctx context.Context, arg database.SetJiraImportFetchedParams) error {
	return r.queries.SetJiraImportFetched(ctx, arg)
}

func (r *repository) StartRun(ctx context.Context, id pgtype.UUID) (bool, error) {
	return r.queries.StartJiraImportRun(ctx, id)
}

func (r *repository) SetProgress(ctx context.Context, id pgtype.UUID, progress, total int) error {
	return r.queries.SetJiraImportProgress(ctx, database.SetJiraImportProgressParams{ID: id, Progress: int32(progress), Total: int32(total)})
}

func (r *repository) Finish(ctx context.Context, id pgtype.UUID, result []byte) error {
	return r.queries.FinishJiraImport(ctx, database.FinishJiraImportParams{ID: id, Result: result})
}

func (r *repository) Fail(ctx context.Context, id pgtype.UUID, msg string) error {
	return r.queries.FailJiraImport(ctx, database.FailJiraImportParams{ID: id, Error: msg})
}

func (r *repository) FailInterrupted(ctx context.Context, msg string) error {
	return r.queries.FailInterruptedJiraImports(ctx, msg)
}

func (r *repository) DeleteImport(ctx context.Context, id pgtype.UUID) error {
	return r.queries.DeleteJiraImport(ctx, id)
}

func (r *repository) PurgeOld(ctx context.Context) error {
	return r.queries.PurgeOldJiraImports(ctx)
}

func (r *repository) ListLinkedIssues(ctx context.Context, projectID pgtype.UUID) ([]database.ListJiraLinkedIssuesRow, error) {
	return r.queries.ListJiraLinkedIssues(ctx, projectID)
}

func (r *repository) UpsertIssueLink(ctx context.Context, arg database.UpsertJiraIssueLinkParams) error {
	return r.queries.UpsertJiraIssueLink(ctx, arg)
}

func (r *repository) ListModules(ctx context.Context, projectID pgtype.UUID) ([]database.ListJiraProjectModulesRow, error) {
	return r.queries.ListJiraProjectModules(ctx, projectID)
}

func (r *repository) ListLabels(ctx context.Context, projectID pgtype.UUID) ([]database.ListJiraProjectLabelsRow, error) {
	return r.queries.ListJiraProjectLabels(ctx, projectID)
}

func (r *repository) ReserveSequence(ctx context.Context, projectID pgtype.UUID, n int) (int32, error) {
	return r.queries.ReserveProjectTaskSequence(ctx, database.ReserveProjectTaskSequenceParams{ID: projectID, N: int32(n)})
}

func (r *repository) InsertModule(ctx context.Context, arg database.InsertImportedModuleParams) (pgtype.UUID, error) {
	return r.queries.InsertImportedModule(ctx, arg)
}

func (r *repository) InsertSprint(ctx context.Context, arg database.CreateModuleSprintParams) error {
	_, err := r.queries.CreateModuleSprint(ctx, arg)
	return err
}

func (r *repository) InsertLabel(ctx context.Context, arg database.CreateTaskLabelParams) (pgtype.UUID, error) {
	row, err := r.queries.CreateTaskLabel(ctx, arg)
	return row.ID, err
}

func (r *repository) InsertTask(ctx context.Context, arg database.InsertImportedTaskParams) (pgtype.UUID, error) {
	return r.queries.InsertImportedTask(ctx, arg)
}

func (r *repository) AttachLabel(ctx context.Context, taskID, labelID pgtype.UUID) error {
	return r.queries.AttachTaskLabel(ctx, database.AttachTaskLabelParams{TaskID: taskID, LabelID: labelID})
}

func (r *repository) InsertWorker(ctx context.Context, taskID, userID pgtype.UUID) error {
	return r.queries.InsertImportedTaskWorker(ctx, database.InsertImportedTaskWorkerParams{TaskID: taskID, UserID: userID})
}

func (r *repository) InsertComment(ctx context.Context, arg database.InsertImportedTaskCommentParams) error {
	return r.queries.InsertImportedTaskComment(ctx, arg)
}

func (r *repository) InsertAttachment(ctx context.Context, arg database.CreateEntityAttachmentParams) error {
	_, err := r.queries.CreateEntityAttachment(ctx, arg)
	return err
}

func (r *repository) ExportTasks(ctx context.Context, projectID pgtype.UUID) ([]database.ListJiraExportTasksRow, error) {
	return r.queries.ListJiraExportTasks(ctx, projectID)
}

func (r *repository) ExportModules(ctx context.Context, projectID pgtype.UUID) ([]database.ListJiraExportModulesRow, error) {
	return r.queries.ListJiraExportModules(ctx, projectID)
}

func (r *repository) ExportSprints(ctx context.Context, projectID pgtype.UUID) ([]database.ListJiraExportSprintsRow, error) {
	return r.queries.ListJiraExportSprints(ctx, projectID)
}

func (r *repository) ExportWorkers(ctx context.Context, projectID pgtype.UUID) ([]database.ListJiraExportWorkersRow, error) {
	return r.queries.ListJiraExportWorkers(ctx, projectID)
}

func (r *repository) ExportLabels(ctx context.Context, projectID pgtype.UUID) ([]database.ListJiraExportLabelsRow, error) {
	return r.queries.ListJiraExportLabels(ctx, projectID)
}

func (r *repository) ExportComments(ctx context.Context, projectID pgtype.UUID) ([]database.ListJiraExportCommentsRow, error) {
	return r.queries.ListJiraExportComments(ctx, projectID)
}

func (r *repository) ExportAttachments(ctx context.Context, projectID pgtype.UUID) ([]database.ListJiraExportAttachmentsRow, error) {
	return r.queries.ListJiraExportAttachments(ctx, projectID)
}

func (r *repository) ExportIssueKeys(ctx context.Context, projectID pgtype.UUID) ([]database.ListJiraExportIssueKeysRow, error) {
	return r.queries.ListJiraExportIssueKeys(ctx, projectID)
}
