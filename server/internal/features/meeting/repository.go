package meeting

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/alexcao194/kairso/internal/features/access"

	"github.com/alexcao194/kairso/internal/database"
	"github.com/alexcao194/kairso/internal/features/docsign"
	"github.com/alexcao194/kairso/internal/features/task"
	"github.com/alexcao194/kairso/pkg/pagination"
	"github.com/alexcao194/kairso/pkg/pgutil"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository interface {
	GetCallerRole(ctx context.Context, workspaceID, callerID string) (string, error)
	GetCallerAccess(ctx context.Context, workspaceID, callerID string) (access.Grant, error)
	TaskDueDates(ctx context.Context, ids []string) (map[string]time.Time, error)
	Signatures() *docsign.Store
	ProjectBelongsToWorkspace(ctx context.Context, projectID, workspaceID string) (bool, error)
	Create(ctx context.Context, workspaceID, callerID string, req CreateMeetingMinutesRequest) (*MeetingMinutesResponse, error)
	Get(ctx context.Context, id string) (*MeetingMinutesResponse, error)
	List(ctx context.Context, workspaceID string, filter ListMeetingMinutesFilter, params pagination.Params) (pagination.Response[MeetingMinutesResponse], error)
	Update(ctx context.Context, id string, req UpdateMeetingMinutesRequest) (*MeetingMinutesResponse, error)
	Delete(ctx context.Context, id string) error
	FindByItem(ctx context.Context, itemID, callerID string) (string, error)
	TaskRefs(ctx context.Context, workspaceID string, ids []string) (map[string]MeetingTaskRef, error)
	EditItems(ctx context.Context, id string, edit func([]MeetingItem) ([]MeetingItem, error)) (*MeetingMinutesResponse, error)
}

type repository struct {
	queries *database.Queries
	db      *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) Repository {
	return &repository{queries: database.New(pool), db: pool}
}

func (r *repository) Signatures() *docsign.Store { return docsign.NewStore(r.queries) }

func (r *repository) GetCallerRole(ctx context.Context, workspaceID, callerID string) (string, error) {
	wid, err := pgutil.ParseUUID(workspaceID)
	if err != nil {
		return "", err
	}
	uid, err := pgutil.ParseUUID(callerID)
	if err != nil {
		return "", err
	}
	role, err := r.queries.GetCallerWorkspaceRole(ctx, database.GetCallerWorkspaceRoleParams{WorkspaceID: wid, UserID: uid})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil
		}
		return "", err
	}
	s := string(role)
	return s, nil
}

func (r *repository) ProjectBelongsToWorkspace(ctx context.Context, projectID, workspaceID string) (bool, error) {
	pid, err := pgutil.ParseUUID(projectID)
	if err != nil {
		return false, nil
	}
	wid, err := pgutil.ParseUUID(workspaceID)
	if err != nil {
		return false, err
	}
	return r.queries.ProjectBelongsToWorkspace(ctx, database.ProjectBelongsToWorkspaceParams{ProjectID: pid, WorkspaceID: wid})
}

func (r *repository) Create(ctx context.Context, workspaceID, callerID string, req CreateMeetingMinutesRequest) (*MeetingMinutesResponse, error) {
	wid, err := pgutil.ParseUUID(workspaceID)
	if err != nil {
		return nil, err
	}
	uid, err := pgutil.ParseUUID(callerID)
	if err != nil {
		return nil, err
	}
	var pid pgtype.UUID
	if req.ProjectID != "" {
		if pid, err = pgutil.ParseUUID(req.ProjectID); err != nil {
			return nil, err
		}
	}
	date, err := parseDate(req.MeetingDate)
	if err != nil {
		return nil, err
	}
	items, err := json.Marshal(req.Items)
	if err != nil {
		return nil, err
	}
	notes, err := json.Marshal(req.SectionNotes)
	if err != nil {
		return nil, err
	}
	attendees, err := json.Marshal(req.Attendees)
	if err != nil {
		return nil, err
	}
	recorders, err := json.Marshal(req.Recorders)
	if err != nil {
		return nil, err
	}
	row, err := r.queries.CreateMeetingMinutes(ctx, database.CreateMeetingMinutesParams{
		WorkspaceID:  wid,
		ProjectID:    pid,
		Title:        req.Title,
		MeetingDate:  date,
		Location:     req.Location,
		Attendees:    attendees,
		Recorders:    recorders,
		Summary:      req.Summary,
		Items:        items,
		SectionNotes: notes,
		CreatedByID:  uid,
	})
	if err != nil {
		return nil, err
	}
	resp := meetingResponseFromCreateRow(row)
	return &resp, nil
}

func (r *repository) Get(ctx context.Context, id string) (*MeetingMinutesResponse, error) {
	mid, err := pgutil.ParseUUID(id)
	if err != nil {
		return nil, ErrNotFound
	}
	row, err := r.queries.GetMeetingMinutes(ctx, mid)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	resp := meetingResponseFromRow(row)
	return &resp, nil
}

func (r *repository) List(ctx context.Context, workspaceID string, filter ListMeetingMinutesFilter, params pagination.Params) (pagination.Response[MeetingMinutesResponse], error) {
	var empty pagination.Response[MeetingMinutesResponse]
	wid, err := pgutil.ParseUUID(workspaceID)
	if err != nil {
		return empty, err
	}
	var pid pgtype.UUID
	if filter.ProjectID != "" {
		if pid, err = pgutil.ParseUUID(filter.ProjectID); err != nil {
			return empty, err
		}
	}
	q := pgtype.Text{}
	if filter.Query != "" {
		q = pgtype.Text{String: filter.Query, Valid: true}
	}
	arg := database.ListMeetingMinutesParams{
		WorkspaceID:  wid,
		ProjectID:    pid,
		AnyProject:   filter.AllProjects,
		Q:            q,
		Module:       pgtype.Text{String: filter.Module, Valid: filter.Module != ""},
		UnlinkedOnly: filter.UnlinkedOnly,
		RowLimit:     int32(params.LimitWithMore()),
		RowOffset:    int32(params.Offset()),
	}
	if filter.DateFrom != "" {
		if arg.DateFrom, err = parseDate(filter.DateFrom); err != nil {
			return empty, err
		}
	}
	if filter.DateTo != "" {
		if arg.DateTo, err = parseDate(filter.DateTo); err != nil {
			return empty, err
		}
	}
	rows, err := r.queries.ListMeetingMinutes(ctx, arg)
	if err != nil {
		return empty, err
	}
	items := make([]MeetingMinutesResponse, 0, len(rows))
	for _, row := range rows {
		items = append(items, meetingResponseFromListRow(row))
	}
	hasMore := pagination.Process(&items, params.Limit)
	return pagination.NewResponse(items, hasMore, params.Page, params.Limit), nil
}

// FindByItem returns the minutes holding an item, among the caller's workspaces.
func (r *repository) FindByItem(ctx context.Context, itemID, callerID string) (string, error) {
	uid, err := pgutil.ParseUUID(callerID)
	if err != nil {
		return "", err
	}
	id, err := r.queries.FindMeetingByItem(ctx, database.FindMeetingByItemParams{UserID: uid, ItemID: itemID})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrItemNotFound
	}
	return pgutil.UUIDToString(id), err
}

// TaskRefs returns the tasks among ids that belong to the workspace, by ID.
func (r *repository) TaskRefs(ctx context.Context, workspaceID string, ids []string) (map[string]MeetingTaskRef, error) {
	wid, err := pgutil.ParseUUID(workspaceID)
	if err != nil {
		return nil, err
	}
	uids := make([]pgtype.UUID, 0, len(ids))
	for _, id := range ids {
		if u, err := pgutil.ParseUUID(id); err == nil {
			uids = append(uids, u)
		}
	}
	rows, err := r.queries.ListTaskRefs(ctx, database.ListTaskRefsParams{Ids: uids, WorkspaceID: wid})
	if err != nil {
		return nil, err
	}
	out := make(map[string]MeetingTaskRef, len(rows))
	for _, t := range rows {
		id := pgutil.UUIDToString(t.ID)
		out[id] = MeetingTaskRef{ID: id, Code: task.Code(t.ProjectName, int(t.SequenceNo))}
	}
	return out, nil
}

// EditItems changes the items of the minutes with the row locked, so two edits never lose each other.
func (r *repository) EditItems(ctx context.Context, id string, edit func([]MeetingItem) ([]MeetingItem, error)) (*MeetingMinutesResponse, error) {
	mid, err := pgutil.ParseUUID(id)
	if err != nil {
		return nil, ErrNotFound
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := r.queries.WithTx(tx)
	raw, err := q.LockMeetingItems(ctx, mid)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	var items []MeetingItem
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, err
	}
	if items, err = edit(items); err != nil {
		return nil, err
	}
	out, err := json.Marshal(items)
	if err != nil {
		return nil, err
	}
	row, err := q.UpdateMeetingMinutes(ctx, database.UpdateMeetingMinutesParams{ID: mid, Items: out})
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	resp := meetingResponseFromUpdateRow(row)
	return &resp, nil
}

func (r *repository) Update(ctx context.Context, id string, req UpdateMeetingMinutesRequest) (*MeetingMinutesResponse, error) {
	mid, err := pgutil.ParseUUID(id)
	if err != nil {
		return nil, ErrNotFound
	}
	params := database.UpdateMeetingMinutesParams{
		ID:       mid,
		Title:    textPtr(req.Title),
		Location: textPtr(req.Location),
		Summary:  textPtr(req.Summary),
	}
	if req.ProjectID != nil {
		params.SetProject = true
		if *req.ProjectID != "" {
			if params.ProjectID, err = pgutil.ParseUUID(*req.ProjectID); err != nil {
				return nil, ErrNotFound
			}
		}
	}
	if req.MeetingDate != nil {
		if params.MeetingDate, err = parseDate(*req.MeetingDate); err != nil {
			return nil, err
		}
	}
	if req.Items != nil {
		if params.Items, err = json.Marshal(*req.Items); err != nil {
			return nil, err
		}
	}
	if req.Attendees != nil {
		if params.Attendees, err = json.Marshal(*req.Attendees); err != nil {
			return nil, err
		}
	}
	if req.Recorders != nil {
		if params.Recorders, err = json.Marshal(*req.Recorders); err != nil {
			return nil, err
		}
	}
	if req.SectionNotes != nil {
		if params.SectionNotes, err = json.Marshal(*req.SectionNotes); err != nil {
			return nil, err
		}
	}
	row, err := r.queries.UpdateMeetingMinutes(ctx, params)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	resp := meetingResponseFromUpdateRow(row)
	return &resp, nil
}

func (r *repository) Delete(ctx context.Context, id string) error {
	mid, err := pgutil.ParseUUID(id)
	if err != nil {
		return ErrNotFound
	}
	return r.queries.DeleteMeetingMinutes(ctx, mid)
}

// GetCallerAccess returns what the caller may do in the workspace (zero Grant for a non-member).
func (r *repository) GetCallerAccess(ctx context.Context, workspaceID, callerID string) (access.Grant, error) {
	return access.Load(ctx, r.queries, workspaceID, callerID)
}

// TaskDueDates maps task IDs to their due dates (tasks without one are left out).
func (r *repository) TaskDueDates(ctx context.Context, ids []string) (map[string]time.Time, error) {
	out := map[string]time.Time{}
	uuids := make([]pgtype.UUID, 0, len(ids))
	for _, id := range ids {
		if u, err := pgutil.ParseUUID(id); err == nil {
			uuids = append(uuids, u)
		}
	}
	if len(uuids) == 0 {
		return out, nil
	}
	rows, err := r.queries.ListTaskEndDates(ctx, uuids)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if row.EndDate.Valid {
			out[pgutil.UUIDToString(row.ID)] = row.EndDate.Time
		}
	}
	return out, nil
}
