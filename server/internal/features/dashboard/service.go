// Package dashboard computes the monthly figures of a workspace, a project or one person.
package dashboard

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/alexcao194/kairso/internal/api/rest/middleware"
	"github.com/alexcao194/kairso/internal/database"
	"github.com/alexcao194/kairso/internal/features/access"
	"github.com/alexcao194/kairso/internal/features/attendance"
	"github.com/alexcao194/kairso/internal/features/performance"
	"github.com/alexcao194/kairso/pkg/httpx"
	"github.com/alexcao194/kairso/pkg/pgutil"
	"github.com/alexcao194/kairso/pkg/vntime"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrForbidden = errors.New("Bạn không có quyền xem số liệu này")
	ErrNotFound  = errors.New("Không tìm thấy dữ liệu")
	ErrMonth     = errors.New("Tháng phải theo định dạng YYYY-MM")
)

const trendMonths = 6

type KPISource interface {
	MonthKPIs(ctx context.Context, workspaceID, memberID, month string) (map[string]performance.MonthKPI, error)
}

type AttendanceSource interface {
	MonthAttendance(ctx context.Context, workspaceID, memberID, month string) (map[string]attendance.MonthAttendance, error)
}

type Service struct {
	q          *database.Queries
	kpi        KPISource
	attendance AttendanceSource
}

func NewService(db *pgxpool.Pool, kpi KPISource, att AttendanceSource) *Service {
	return &Service{q: database.New(db), kpi: kpi, attendance: att}
}

func optionalID(v string) (pgtype.UUID, error) {
	if v == "" {
		return pgtype.UUID{}, nil
	}
	id, err := pgutil.ParseUUID(v)
	if err != nil {
		return id, ErrNotFound
	}
	return id, nil
}

// view is what the caller gets to see.
type view struct {
	all                         bool // everyone's tasks, not only the caller's
	canAll                      bool
	members, attendance, kpiAll bool
}

func (s *Service) view(ctx context.Context, ws, uid, pid pgtype.UUID, scope string) (view, error) {
	g, err := access.LoadUUID(ctx, s.q, ws, uid)
	if err != nil {
		return view{}, err
	}
	if !g.IsMember() {
		return view{}, ErrNotFound
	}
	if !pid.Valid {
		can := g.Can(access.AttendanceViewAll)
		all := can && scope != "mine"
		return view{all: all, canAll: can, members: all, attendance: true, kpiAll: all && g.Can(access.PerformanceManage)}, nil
	}
	p, err := s.q.GetDashboardProject(ctx, database.GetDashboardProjectParams{ProjectID: pid, WorkspaceID: ws, UserID: uid})
	if errors.Is(err, pgx.ErrNoRows) {
		return view{}, ErrNotFound
	}
	if err != nil {
		return view{}, err
	}
	manage, err := s.q.CheckProjectManageAuth(ctx, database.CheckProjectManageAuthParams{ProjectID: pid, UserID: uid})
	if err != nil {
		return view{}, err
	}
	if !manage && !p.IsMember {
		return view{}, ErrForbidden
	}
	// Everyone in a project sees its tasks, so also its totals; people's figures are for managers.
	all := scope != "mine"
	return view{all: all, canAll: true, members: all && manage}, nil
}

func total(by map[string]attendance.MonthAttendance) *DashboardAttendance {
	var a DashboardAttendance
	for _, m := range by {
		a.RegisteredHours += m.RegisteredHours
		a.Hours += m.Hours
		a.LateDays += m.LateDays
		a.EarlyLeaveDays += m.EarlyLeaveDays
	}
	a.RegisteredHours, a.Hours = round1(a.RegisteredHours), round1(a.Hours)
	return &a
}

func mean(v map[string]performance.MonthKPI) *float64 {
	if len(v) == 0 {
		return nil
	}
	var sum float64
	for _, k := range v {
		sum += k.Real
	}
	m := round1(sum / float64(len(v)))
	return &m
}

func (s *Service) Get(ctx context.Context, workspaceID, callerID string, f Filter) (*DashboardResponse, error) {
	now := time.Now().In(vntime.Location)
	if f.Month == "" {
		f.Month = now.Format("2006-01")
	}
	from, err := time.ParseInLocation("2006-01", f.Month, vntime.Location)
	if err != nil {
		return nil, ErrMonth
	}
	ws, err := pgutil.ParseUUID(workspaceID)
	if err != nil {
		return nil, ErrNotFound
	}
	uid, err := pgutil.ParseUUID(callerID)
	if err != nil {
		return nil, ErrNotFound
	}
	pid, err := optionalID(f.ProjectID)
	if err != nil {
		return nil, err
	}
	modID, err := optionalID(f.ModuleID)
	if err != nil {
		return nil, err
	}
	v, err := s.view(ctx, ws, uid, pid, f.Scope)
	if err != nil {
		return nil, err
	}
	var only pgtype.UUID // the one person covered; none = everyone
	onlyStr := ""
	if !v.all {
		only, onlyStr = uid, callerID
	}

	first := from.AddDate(0, 1-trendMonths, 0)
	rows, err := s.q.ListDashboardTasks(ctx, database.ListDashboardTasksParams{
		WorkspaceID: ws, ProjectID: pid, ModuleID: modID, MemberID: only, Since: pgtype.Timestamptz{Time: first, Valid: true},
	})
	if err != nil {
		return nil, err
	}
	tasks := make([]task, 0, len(rows))
	for _, r := range rows {
		tasks = append(tasks, newTask(r))
	}

	cur, prev := monthSpan(from, now), monthSpan(from.AddDate(0, -1, 0), now)
	out := &DashboardResponse{Month: f.Month, Scope: "all", CanViewAll: v.canAll, AsOf: cur.asOf, Members: []DashboardMember{}, Trend: []DashboardMonthPoint{}}
	if !v.all {
		out.Scope = "mine"
	}
	// "Mine" counts the caller's share: faults on others' tasks are bugs, not their work.
	numbers := func(sp span) DashboardNumbers {
		if v.all {
			return numbersOf(tasks, sp)
		}
		return memberNumbers(tasks, sp)[callerID]
	}
	work := tasks
	if !v.all {
		work = slices.DeleteFunc(slices.Clone(tasks), func(t task) bool { return !slices.Contains(t.workers, callerID) })
	}
	out.Current, out.Previous = numbers(cur), numbers(prev)
	out.Days = daysOf(work, cur)
	out.Status, out.Priority = mixOf(work, cur)

	// KPI and attendance belong to people, not to a project.
	var monthKPI map[string]performance.MonthKPI
	var monthAtt map[string]attendance.MonthAttendance
	kpiOf := map[string]*float64{}
	features, err := s.q.GetWorkspaceFeatures(ctx, ws)
	if err != nil {
		return nil, err
	}
	seeKPI := features.KpiEnabled && !pid.Valid && (v.kpiAll || !v.all)
	if seeKPI {
		if !cur.from.After(now) {
			if monthKPI, err = s.kpi.MonthKPIs(ctx, workspaceID, onlyStr, f.Month); err != nil {
				return nil, err
			}
			kpiOf[f.Month] = mean(monthKPI)
		}
		closed, err := s.q.AverageClosedKPI(ctx, database.AverageClosedKPIParams{
			WorkspaceID: ws, FromMonth: pgtype.Date{Time: first, Valid: true}, ToMonth: pgtype.Date{Time: from, Valid: true}, MemberID: only,
		})
		if err != nil {
			return nil, err
		}
		for _, c := range closed {
			avg := round1(c.Average)
			kpiOf[c.Month.Time.Format("2006-01")] = &avg
		}
	}
	for m := first; !m.After(from); m = m.AddDate(0, 1, 0) {
		key := m.Format("2006-01")
		n := numbers(monthSpan(m, now))
		p := DashboardMonthPoint{Month: key, Created: n.Created, Completed: n.Completed, OnTime: n.OnTime, Late: n.Late, DoneHours: n.DoneHours, AvgKPI: kpiOf[key]}
		if !pid.Valid && v.attendance {
			att, err := s.attendance.MonthAttendance(ctx, workspaceID, onlyStr, key)
			if err != nil {
				return nil, err
			}
			sum := total(att)
			p.Hours = &sum.Hours
			if m.Equal(cur.from) {
				monthAtt, out.Current.Attendance = att, sum
			} else if m.Equal(prev.from) {
				out.Previous.Attendance = sum
			}
		}
		out.Trend = append(out.Trend, p)
	}
	out.Current.AvgKPI, out.Previous.AvgKPI = kpiOf[f.Month], kpiOf[prev.from.Format("2006-01")]

	names, err := s.groups(ctx, out, ws, pid, modID, work, cur, v.all)
	if err != nil {
		return nil, err
	}
	out.Overdue = briefs(work, names, func(t task) bool { return t.overdueAt(cur.asOf) })
	soon := cur.asOf.AddDate(0, 0, 7)
	out.Upcoming = briefs(work, names, func(t task) bool { return t.openAt(cur.asOf) && !t.due.Before(cur.asOf) && t.due.Before(soon) })

	if v.members {
		if err := s.members(ctx, out, ws, pid, tasks, cur, monthAtt, monthKPI); err != nil {
			return nil, err
		}
	}
	return out, s.counts(ctx, out, ws, pid, cur, prev, v.all)
}

// groups fills the projects or, for one project, its modules; it returns project names.
func (s *Service) groups(ctx context.Context, out *DashboardResponse, ws, pid, modID pgtype.UUID, tasks []task, cur span, all bool) (map[string]string, error) {
	rows, err := s.q.ListDashboardProgress(ctx, database.ListDashboardProgressParams{WorkspaceID: ws, ProjectID: pid})
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	key := func(t task) string { return t.projectID }
	if pid.Valid {
		key = func(t task) string { return t.moduleID }
	}
	month := groupsOf(tasks, cur, key)
	byID := map[string]*DashboardGroup{}
	out.Groups = []DashboardGroup{}
	for _, r := range rows {
		project := pgutil.UUIDToString(r.ProjectID)
		names[project] = r.ProjectName
		id, name := project, r.ProjectName
		if pid.Valid {
			id, name = "", ""
			if r.ModuleID.Valid {
				id, name = pgutil.UUIDToString(r.ModuleID), r.ModuleName
			}
			if modID.Valid && r.ModuleID != modID {
				continue
			}
		}
		g := byID[id]
		if g == nil {
			fresh := month[id]
			fresh.ID, fresh.Name = id, name
			g = &fresh
			byID[id] = g
		}
		g.Total += int(r.Total)
		g.Done += int(r.Done)
	}
	for _, g := range byID {
		// Projects the person has nothing in this month say nothing about them.
		idle := g.Planned+g.Completed+g.Open == 0
		if g.Total == 0 || (!all && idle) {
			continue
		}
		out.Groups = append(out.Groups, *g)
	}
	slices.SortFunc(out.Groups, func(a, b DashboardGroup) int {
		return cmp.Or(cmp.Compare(b.Planned+b.Completed, a.Planned+a.Completed), cmp.Compare(b.Open, a.Open), cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
	})
	return names, nil
}

func (s *Service) members(ctx context.Context, out *DashboardResponse, ws, pid pgtype.UUID, tasks []task, cur span, att map[string]attendance.MonthAttendance, kpis map[string]performance.MonthKPI) error {
	people, err := s.q.ListWorkspaceMembersForStatistics(ctx, database.ListWorkspaceMembersForStatisticsParams{WorkspaceID: ws})
	if err != nil {
		return err
	}
	by := memberNumbers(tasks, cur)
	for _, p := range people {
		id := pgutil.UUIDToString(p.MemberID)
		n, active := by[id]
		if pid.Valid && !active {
			continue
		}
		m := DashboardMember{
			ID: id, Name: cmp.Or(p.MemberName, p.MemberAlias), Avatar: pgutil.Text(p.MemberAvatar),
			Planned: n.Planned, PlannedDone: n.PlannedDone, Completed: n.Completed, OnTime: n.OnTime, Late: n.Late, Overdue: n.Overdue,
			Open: n.Open, Rework: n.Rework, Bugs: n.Bugs, PlannedHours: n.PlannedHours, DoneHours: n.DoneHours,
		}
		if !pid.Valid {
			m.Attendance = total(map[string]attendance.MonthAttendance{id: att[id]})
		}
		if k, ok := kpis[id]; ok {
			m.KPI = &k.Real
		}
		out.Members = append(out.Members, m)
	}
	slices.SortStableFunc(out.Members, func(a, b DashboardMember) int { return cmp.Compare(b.DoneHours, a.DoneHours) })
	return nil
}

func (s *Service) counts(ctx context.Context, out *DashboardResponse, ws, pid pgtype.UUID, cur, prev span, all bool) error {
	if !all {
		return nil
	}
	ts := func(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }
	f, err := s.q.CountDashboardFeedback(ctx, database.CountDashboardFeedbackParams{WorkspaceID: ws, ProjectID: pid, FromTime: ts(cur.from), ToTime: ts(cur.to)})
	if err != nil {
		return err
	}
	out.Feedback = &DashboardFeedback{Received: int(f.Received), Resolved: int(f.Resolved), Open: int(f.Open)}
	for n, sp := range map[*DashboardNumbers]span{&out.Current: cur, &out.Previous: prev} {
		c, err := s.q.CountDashboardMeetings(ctx, database.CountDashboardMeetingsParams{
			WorkspaceID: ws, ProjectID: pid, FromDate: pgtype.Date{Time: sp.from, Valid: true}, ToDate: pgtype.Date{Time: sp.to, Valid: true},
		})
		if err != nil {
			return err
		}
		n.Meetings = int(c)
	}
	return nil
}

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) RegisterRoutes(mux *http.ServeMux, authMid *middleware.AuthMiddleware) {
	mux.HandleFunc("GET /v1/workspaces/{workspaceId}/dashboard", authMid.Handle(h.Get))
}

// @Summary Monthly dashboard
// @Description Figures of one month, the month before and a 6-month trend, for the workspace, a project or the caller. Everyone's figures of the workspace need attendance.view_all, KPI also performance.manage; other callers get their own.
// @Tags Dashboard
// @Security BearerAuth
// @Produce json
// @Param workspaceId path string true "Workspace ID"
// @Param month query string false "Month (YYYY-MM, defaults to the current month)"
// @Param scope query string false "all (default, when allowed) or mine" Enums(all, mine)
// @Param projectId query string false "One project"
// @Param moduleId query string false "One module of the project"
// @Success 200 {object} DashboardResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/dashboard [get]
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	var f Filter
	if err := httpx.DecodeQuery(r, &f); err != nil {
		httpx.Error(w, http.StatusBadRequest, "Tham số truy vấn không hợp lệ")
		return
	}
	resp, err := h.svc.Get(r.Context(), r.PathValue("workspaceId"), callerID, f)
	switch {
	case errors.Is(err, ErrMonth):
		httpx.Error(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, ErrForbidden):
		httpx.Error(w, http.StatusForbidden, err.Error())
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, err.Error())
	case err != nil:
		httpx.Error(w, http.StatusInternalServerError, "Không thể lấy số liệu: "+err.Error())
	default:
		httpx.JSON(w, http.StatusOK, resp)
	}
}
