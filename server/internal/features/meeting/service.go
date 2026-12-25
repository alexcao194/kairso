package meeting

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/alexcao194/kairso/internal/features/access"

	"github.com/alexcao194/kairso/internal/api/rest/middleware"
	"github.com/alexcao194/kairso/internal/features/docsign"
	"github.com/alexcao194/kairso/pkg/pagination"
	"github.com/alexcao194/kairso/pkg/pgutil"
	"github.com/alexcao194/kairso/pkg/realtime"
	"github.com/google/uuid"
)

var (
	ErrForbidden = errors.New("Bạn không có quyền thực hiện thao tác này")
	ErrNotFound  = errors.New("Không tìm thấy biên bản họp")
	ErrInvalid   = errors.New("Dữ liệu biên bản họp không hợp lệ")
	// ErrItemNotFound wraps ErrNotFound, so it answers 404 too.
	ErrItemNotFound = fmt.Errorf("%w chứa mục này", ErrNotFound)
)

const (
	maxItems        = 500
	maxParticipants = 100
	maxTasksPerItem = 50
)

type Service interface {
	TaskDueDates(ctx context.Context, ids []string) (map[string]time.Time, error)
	Create(ctx context.Context, workspaceID, callerID string, req CreateMeetingMinutesRequest) (*MeetingMinutesResponse, error)
	Get(ctx context.Context, id, callerID string) (*MeetingMinutesResponse, error)
	List(ctx context.Context, workspaceID, callerID string, filter ListMeetingMinutesFilter, params pagination.Params) (pagination.Response[MeetingMinutesResponse], error)
	Update(ctx context.Context, id, callerID string, req UpdateMeetingMinutesRequest) (*MeetingMinutesResponse, error)
	Delete(ctx context.Context, id, callerID string) error
	GetItem(ctx context.Context, itemID, callerID string) (*MeetingItemResponse, error)
	LinkItemTasks(ctx context.Context, itemID, callerID string, req LinkMeetingItemTasksRequest) (*MeetingItemResponse, error)
	Sign(ctx context.Context, id, callerID, role string) (*MeetingMinutesResponse, error)
	Unsign(ctx context.Context, id, callerID, role string) (*MeetingMinutesResponse, error)
	Export(ctx context.Context, id, callerID string) (*ExportFile, error)
}

type service struct {
	repo     Repository
	realtime realtime.Broadcaster
}

func NewService(repo Repository) *service {
	return &service{repo: repo}
}

func (s *service) SetRealtime(rt realtime.Broadcaster) {
	s.realtime = rt
}

func (s *service) broadcast(ctx context.Context, workspaceID, eventType, entityID, actorID string, entity any) {
	if s.realtime == nil || workspaceID == "" {
		return
	}
	s.realtime.Broadcast(realtime.Event{
		Type:        eventType,
		WorkspaceID: workspaceID,
		EntityID:    entityID,
		ActorID:     actorID,
		ActorConnID: middleware.GetConnIDFromContext(ctx),
		Entity:      entity,
	})
}

func (s *service) callerRole(ctx context.Context, workspaceID, callerID string) (access.Grant, error) {
	g, err := s.repo.GetCallerAccess(ctx, workspaceID, callerID)
	if err != nil {
		return access.Grant{}, err
	}
	if !g.IsMember() {
		return access.Grant{}, ErrForbidden
	}
	return g, nil
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}

func validDate(v string) bool {
	_, err := time.Parse(time.DateOnly, v)
	return err == nil
}

func normalizeItems(in []MeetingItem) ([]MeetingItem, error) {
	if len(in) > maxItems {
		return nil, invalid("tối đa %d dòng", maxItems)
	}
	out := make([]MeetingItem, 0, len(in))
	for i, it := range in {
		it.Module = strings.TrimSpace(it.Module)
		it.Content = strings.TrimSpace(it.Content)
		it.Note = strings.TrimSpace(it.Note)
		if it.Content == "" && it.Module == "" && it.Note == "" && len(it.Tasks) == 0 {
			continue
		}
		if !it.Section.Valid() {
			return nil, invalid("dòng %d có mục không hợp lệ", i+1)
		}
		if it.Content == "" {
			return nil, invalid("dòng %d chưa có nội dung", i+1)
		}
		if it.Status != ItemStatusDone {
			it.Status = ItemStatusOpen
		}
		if it.ID == "" {
			it.ID = uuid.NewString()
		}
		tasks := make([]MeetingTaskRef, 0, len(it.Tasks))
		seen := map[string]bool{}
		for _, t := range it.Tasks {
			t.ID = strings.TrimSpace(t.ID)
			if t.ID == "" || seen[t.ID] {
				continue
			}
			seen[t.ID] = true
			tasks = append(tasks, MeetingTaskRef{ID: t.ID, Code: strings.TrimSpace(t.Code)})
		}
		if len(tasks) > maxTasksPerItem {
			return nil, invalid("dòng %d gắn quá %d task", i+1, maxTasksPerItem)
		}
		it.Tasks = tasks
		out = append(out, it)
	}
	return out, nil
}

func normalizeParticipants(in []MeetingParticipant) ([]MeetingParticipant, error) {
	if len(in) > maxParticipants {
		return nil, invalid("tối đa %d người/bộ phận", maxParticipants)
	}
	out := make([]MeetingParticipant, 0, len(in))
	seen := map[string]bool{}
	for _, p := range in {
		p.Name = strings.TrimSpace(p.Name)
		p.UserID = strings.TrimSpace(p.UserID)
		if p.Name == "" {
			continue
		}
		p.Kind = ParticipantGroup
		key := "g:" + strings.ToLower(p.Name)
		if p.UserID != "" {
			p.Kind = ParticipantUser
			key = "u:" + p.UserID
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, p)
	}
	return out, nil
}

func normalizeNotes(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		if v = strings.TrimSpace(v); v != "" && MeetingSection(k).Valid() {
			out[k] = v
		}
	}
	return out
}

func trimPtr(v *string) {
	if v != nil {
		*v = strings.TrimSpace(*v)
	}
}

func (s *service) Create(ctx context.Context, workspaceID, callerID string, req CreateMeetingMinutesRequest) (*MeetingMinutesResponse, error) {
	if _, err := s.callerRole(ctx, workspaceID, callerID); err != nil {
		return nil, err
	}
	req.Title = strings.TrimSpace(req.Title)
	req.ProjectID = strings.TrimSpace(req.ProjectID)
	if req.Title == "" {
		return nil, invalid("tiêu đề là bắt buộc")
	}
	if !validDate(req.MeetingDate) {
		return nil, invalid("ngày họp phải theo định dạng YYYY-MM-DD")
	}
	if req.ProjectID != "" {
		ok, err := s.repo.ProjectBelongsToWorkspace(ctx, req.ProjectID, workspaceID)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, ErrNotFound
		}
	}
	items, err := normalizeItems(req.Items)
	if err != nil {
		return nil, err
	}
	req.Items = items
	if req.Attendees, err = normalizeParticipants(req.Attendees); err != nil {
		return nil, err
	}
	if req.Recorders, err = normalizeParticipants(req.Recorders); err != nil {
		return nil, err
	}
	req.SectionNotes = normalizeNotes(req.SectionNotes)
	req.Location = strings.TrimSpace(req.Location)
	req.Summary = strings.TrimSpace(req.Summary)

	resp, err := s.repo.Create(ctx, workspaceID, callerID, req)
	if err != nil {
		return nil, err
	}
	s.broadcast(ctx, resp.WorkspaceID, "meeting.created", resp.ID, callerID, resp)
	return resp, nil
}

func (s *service) Get(ctx context.Context, id, callerID string) (*MeetingMinutesResponse, error) {
	m, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if _, err := s.callerRole(ctx, m.WorkspaceID, callerID); err != nil {
		return nil, err
	}
	if err := s.attachSignatures(ctx, m); err != nil {
		return nil, err
	}
	return m, nil
}

func (s *service) List(ctx context.Context, workspaceID, callerID string, filter ListMeetingMinutesFilter, params pagination.Params) (pagination.Response[MeetingMinutesResponse], error) {
	if _, err := s.callerRole(ctx, workspaceID, callerID); err != nil {
		return pagination.Response[MeetingMinutesResponse]{}, err
	}
	filter.Query = strings.TrimSpace(filter.Query)
	filter.Module = strings.TrimSpace(filter.Module)
	for _, d := range []string{filter.DateFrom, filter.DateTo} {
		if d != "" && !validDate(d) {
			return pagination.Response[MeetingMinutesResponse]{}, invalid("ngày phải theo định dạng YYYY-MM-DD")
		}
	}
	return s.repo.List(ctx, workspaceID, filter, params)
}

func (s *service) Update(ctx context.Context, id, callerID string, req UpdateMeetingMinutesRequest) (*MeetingMinutesResponse, error) {
	m, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if _, err := s.callerRole(ctx, m.WorkspaceID, callerID); err != nil {
		return nil, err
	}
	trimPtr(req.ProjectID)
	if req.ProjectID != nil && *req.ProjectID != "" {
		ok, err := s.repo.ProjectBelongsToWorkspace(ctx, *req.ProjectID, m.WorkspaceID)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, ErrNotFound
		}
	}
	trimPtr(req.Title)
	trimPtr(req.Location)
	trimPtr(req.Summary)
	if req.Title != nil && *req.Title == "" {
		return nil, invalid("tiêu đề là bắt buộc")
	}
	if req.MeetingDate != nil && !validDate(*req.MeetingDate) {
		return nil, invalid("ngày họp phải theo định dạng YYYY-MM-DD")
	}
	if req.Items != nil {
		items, err := normalizeItems(*req.Items)
		if err != nil {
			return nil, err
		}
		req.Items = &items
	}
	for _, ps := range []*[]MeetingParticipant{req.Attendees, req.Recorders} {
		if ps == nil {
			continue
		}
		norm, err := normalizeParticipants(*ps)
		if err != nil {
			return nil, err
		}
		*ps = norm
	}
	if req.SectionNotes != nil {
		notes := normalizeNotes(*req.SectionNotes)
		req.SectionNotes = &notes
	}
	resp, err := s.repo.Update(ctx, id, req)
	if err != nil {
		return nil, err
	}
	if err := s.attachSignatures(ctx, resp); err != nil {
		return nil, err
	}
	s.broadcast(ctx, resp.WorkspaceID, "meeting.updated", resp.ID, callerID, resp)
	return resp, nil
}

func itemResponse(m *MeetingMinutesResponse, itemID string) (*MeetingItemResponse, error) {
	for _, it := range m.Items {
		if it.ID == itemID {
			return &MeetingItemResponse{
				MeetingID: m.ID, MeetingTitle: m.Title, MeetingDate: m.MeetingDate,
				WorkspaceID: m.WorkspaceID, ProjectID: m.ProjectID, Item: it,
			}, nil
		}
	}
	return nil, ErrItemNotFound
}

func (s *service) GetItem(ctx context.Context, itemID, callerID string) (*MeetingItemResponse, error) {
	id, err := s.repo.FindByItem(ctx, itemID, callerID)
	if err != nil {
		return nil, err
	}
	m, err := s.Get(ctx, id, callerID)
	if err != nil {
		return nil, err
	}
	return itemResponse(m, itemID)
}

// LinkItemTasks adds and removes the tasks linked to one item and touches nothing else, so it is
// safe on signed minutes and while someone edits the other items.
func (s *service) LinkItemTasks(ctx context.Context, itemID, callerID string, req LinkMeetingItemTasksRequest) (*MeetingItemResponse, error) {
	if len(req.Add)+len(req.Remove) == 0 {
		return nil, invalid("chưa có task nào để gắn hoặc gỡ")
	}
	found, err := s.GetItem(ctx, itemID, callerID)
	if err != nil {
		return nil, err
	}
	refs, err := s.repo.TaskRefs(ctx, found.WorkspaceID, req.Add)
	if err != nil {
		return nil, err
	}
	for _, id := range req.Add {
		if _, ok := refs[id]; !ok {
			return nil, invalid("không có task %s trong workspace này", id)
		}
	}
	m, err := s.repo.EditItems(ctx, found.MeetingID, func(items []MeetingItem) ([]MeetingItem, error) {
		i := slices.IndexFunc(items, func(it MeetingItem) bool { return it.ID == itemID })
		if i < 0 {
			return nil, ErrItemNotFound
		}
		tasks := []MeetingTaskRef{}
		for _, t := range items[i].Tasks {
			if !slices.Contains(req.Remove, t.ID) {
				tasks = append(tasks, t)
			}
		}
		for _, id := range req.Add {
			if !slices.ContainsFunc(tasks, func(t MeetingTaskRef) bool { return t.ID == id }) {
				tasks = append(tasks, refs[id])
			}
		}
		if len(tasks) > maxTasksPerItem {
			return nil, invalid("một mục gắn tối đa %d task", maxTasksPerItem)
		}
		items[i].Tasks = tasks
		return items, nil
	})
	if err != nil {
		return nil, err
	}
	if err := s.attachSignatures(ctx, m); err != nil {
		return nil, err
	}
	s.broadcast(ctx, m.WorkspaceID, "meeting.updated", m.ID, callerID, m)
	return itemResponse(m, itemID)
}

func (s *service) Delete(ctx context.Context, id, callerID string) error {
	m, err := s.repo.Get(ctx, id)
	if err != nil {
		return err
	}
	role, err := s.callerRole(ctx, m.WorkspaceID, callerID)
	if err != nil {
		return err
	}
	if m.CreatedBy.ID != callerID && !role.Can(access.MeetingsManage) {
		return fmt.Errorf("%w: chỉ người tạo hoặc người có quyền quản lý biên bản mới được xoá", ErrForbidden)
	}
	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}
	if mid, err := pgutil.ParseUUID(id); err == nil {
		_ = s.repo.Signatures().Clear(ctx, docsign.TypeMeeting, mid)
	}
	s.broadcast(ctx, m.WorkspaceID, "meeting.deleted", id, callerID, nil)
	return nil
}
