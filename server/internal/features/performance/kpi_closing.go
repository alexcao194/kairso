package performance

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/alexcao194/kairso/internal/api/rest/middleware"
	"github.com/alexcao194/kairso/internal/features/access"
	"github.com/alexcao194/kairso/pkg/httpx"
	"github.com/alexcao194/kairso/pkg/vntime"
)

// kpiCloseDay: a month nobody closed is closed by the server on this day of the next month.
const kpiCloseDay = 5

const kpiMaxResult = 200

// kpiAdjusted is what a manager changed by hand; criteria not listed follow the real figures.
type kpiAdjusted struct {
	Results map[string]float64 `json:"results,omitempty"`
	Total   *float64           `json:"total,omitempty"`
	Note    string             `json:"note,omitempty"`
}

// kpiClosing is a stored month of one member.
type kpiClosing struct {
	snapshot   kpiSnapshot
	closedAt   time.Time
	closedBy   string
	adjusted   *kpiAdjusted
	adjustedAt time.Time
	adjustedBy string
}

// final reports whether the figures were stored after the month ended. An adjustment made during
// the month keeps its changes, but the real figures go on until the month is over.
func (c kpiClosing) final(month time.Time) bool { return !c.closedAt.Before(month.AddDate(0, 1, 0)) }

func kpiRowKey(g KPISheetGroup, r KPISheetRow) string { return fmt.Sprintf("%s%d", g.Code, r.No) }

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// overlay returns groups with the changed criteria, and the adjusted total.
func (a kpiAdjusted) overlay(groups []KPISheetGroup) ([]KPISheetGroup, float64) {
	out := make([]KPISheetGroup, len(groups))
	var total float64
	for i, g := range groups {
		out[i] = g
		out[i].Rows = slices.Clone(g.Rows)
		for j, r := range out[i].Rows {
			if v, ok := a.Results[kpiRowKey(g, r)]; ok {
				out[i].Rows[j].Result = v
			}
			total += out[i].Rows[j].Result
		}
	}
	if a.Total != nil {
		total = *a.Total
	}
	return out, round2(total)
}

func (c kpiClosing) adjustment(groups []KPISheetGroup) *KPIAdjustment {
	if c.adjusted == nil {
		return nil
	}
	_, total := c.adjusted.overlay(groups)
	results := c.adjusted.Results
	if results == nil {
		results = map[string]float64{}
	}
	return &KPIAdjustment{Results: results, FixedTotal: c.adjusted.Total, TotalKPI: total, Note: c.adjusted.Note, At: c.adjustedAt, By: c.adjustedBy}
}

// applyKPIAdjustments puts the hand-made changes on the sheets, for exports. People signed the
// real figures, so an adjusted sheet carries no signature.
func applyKPIAdjustments(sheets []KPISheetResponse) []KPISheetResponse {
	for i := range sheets {
		s := &sheets[i]
		if s.Adjusted == nil {
			continue
		}
		adj := kpiAdjusted{Results: s.Adjusted.Results, Total: s.Adjusted.FixedTotal}
		s.Groups, s.TotalKPI = adj.overlay(s.Groups)
		s.fixedTotal = adj.Total != nil
		s.Signatures = []KPISignature{}
	}
	return sheets
}

// cleanKPIAdjustment checks the changes against the sheet and drops those equal to the real
// figures. Nil when nothing is changed.
func cleanKPIAdjustment(m SaveKPIClosingMember, groups []KPISheetGroup) (*kpiAdjusted, error) {
	ok := func(v float64) bool { return !math.IsNaN(v) && v >= 0 && v <= kpiMaxResult }
	adj := kpiAdjusted{Results: map[string]float64{}, Note: strings.TrimSpace(m.Note)}
	if len([]rune(adj.Note)) > 500 {
		return nil, fmt.Errorf("%w: ghi chú tối đa 500 ký tự", ErrInvalid)
	}
	real := map[string]float64{}
	for _, g := range groups {
		for _, r := range g.Rows {
			real[kpiRowKey(g, r)] = r.Result
		}
	}
	for key, v := range m.Results {
		was, known := real[key]
		if !known || !ok(v) {
			return nil, fmt.Errorf("%w: điểm hiệu chỉnh phải từ 0 đến %d", ErrInvalid, kpiMaxResult)
		}
		if v = round2(v); v != round2(was) {
			adj.Results[key] = v
		}
	}
	if m.Total != nil {
		if !ok(*m.Total) {
			return nil, fmt.Errorf("%w: tổng KPI hiệu chỉnh phải từ 0 đến %d", ErrInvalid, kpiMaxResult)
		}
		if _, sum := adj.overlay(groups); round2(*m.Total) != sum {
			t := round2(*m.Total)
			adj.Total = &t
		}
	}
	if len(adj.Results) == 0 && adj.Total == nil {
		return nil, nil
	}
	return &adj, nil
}

// serverGrant sees every sheet; for work the server does itself.
var serverGrant = access.NewGrant(access.RoleHolder, access.Matrix{})

// SaveKPIClosing stores the real figures of the given members' month and what was changed by hand.
func (s *services) SaveKPIClosing(ctx context.Context, workspaceID, callerID string, req SaveKPIClosingRequest) ([]KPISheetResponse, error) {
	g, err := s.checkWorkspaceAccess(ctx, workspaceID, callerID)
	if err != nil {
		return nil, err
	}
	if !g.Can(access.PerformanceManage) {
		return nil, fmt.Errorf("%w: bạn không có quyền chốt KPI", ErrForbidden)
	}
	if req.Month == "" || len(req.Members) == 0 {
		return nil, fmt.Errorf("%w: cần tháng và ít nhất một thành viên", ErrInvalid)
	}
	month, _, err := resolveKPIPeriod(req.Month)
	if err != nil {
		return nil, err
	}
	if month.After(time.Now()) {
		return nil, fmt.Errorf("%w: chưa thể chốt KPI của tháng sau", ErrInvalid)
	}
	sheets, err := s.buildKPISheets(ctx, workspaceID, callerID, g, "", req.Month, true, req.Refresh)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]KPISheetResponse, len(sheets))
	for _, sh := range sheets {
		byID[sh.MemberID] = sh
	}
	err = s.repo.ExecTx(ctx, func(tx Repository) error {
		for _, m := range req.Members {
			sh, ok := byID[m.MemberID]
			if !ok {
				return ErrNotFound
			}
			adj, err := cleanKPIAdjustment(m, sh.Groups)
			if err != nil {
				return err
			}
			if sh.ClosedAt == nil || req.Refresh {
				if err := tx.CloseKPI(ctx, workspaceID, m.MemberID, month, kpiSnapshot{TotalKPI: sh.TotalKPI, Groups: sh.Groups}, callerID); err != nil {
					return err
				}
			}
			if sameKPIAdjustment(sh.Adjusted, adj) {
				continue // keep who changed it, and when
			}
			if err := tx.AdjustKPI(ctx, workspaceID, m.MemberID, month, adj, callerID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.broadcast(ctx, workspaceID, "kpi_sheet.updated", workspaceID, callerID, nil)
	return s.kpiSheets(ctx, workspaceID, callerID, g, "", req.Month, true)
}

func sameKPIAdjustment(have *KPIAdjustment, want *kpiAdjusted) bool {
	if have == nil || want == nil {
		return have == nil && want == nil
	}
	sameTotal := (have.FixedTotal == nil) == (want.Total == nil) && (want.Total == nil || *have.FixedTotal == *want.Total)
	return sameTotal && have.Note == want.Note && maps.Equal(have.Results, want.Results)
}

// closeKPI stores the current real figures (memberID "" = every member not closed yet).
func (s *services) closeKPI(ctx context.Context, workspaceID, callerID, memberID string, month time.Time, again bool) error {
	sheets, err := s.buildKPISheets(ctx, workspaceID, callerID, serverGrant, memberID, month.Format("2006-01"), true, true)
	if err != nil {
		return err
	}
	for _, sh := range sheets {
		if sh.ClosedAt != nil && !again {
			continue
		}
		if err := s.repo.CloseKPI(ctx, workspaceID, sh.MemberID, month, kpiSnapshot{TotalKPI: sh.TotalKPI, Groups: sh.Groups}, callerID); err != nil {
			return err
		}
	}
	return nil
}

// useClosedKPI replaces the computed figures of rows with those stored for a closed month.
func (s *services) useClosedKPI(ctx context.Context, workspaceID, memberID, month string, rows []KPIMemberResponse) error {
	from, _, err := resolveKPIPeriod(month)
	if err != nil {
		return err
	}
	closings, err := s.repo.ListKPIClosings(ctx, workspaceID, memberID, from)
	if err != nil || len(closings) == 0 {
		return err
	}
	settings, err := s.repo.GetKPISettings(ctx, workspaceID)
	if err != nil {
		return err
	}
	for i := range rows {
		k := &rows[i]
		c, ok := closings[k.MemberID]
		if !ok {
			continue
		}
		groups := kpiGroupsFor(*k, *settings, nil)
		if c.final(from) {
			at := c.closedAt
			k.ClosedAt, k.TotalKPI, groups = &at, c.snapshot.TotalKPI, c.snapshot.Groups
			for _, g := range groups {
				for _, r := range g.Rows {
					switch kpiRowKey(g, r) {
					case "A1":
						k.Customer.KPI = r.Result
					case "B1":
						k.Progress.KPI = r.Result
					case "B2":
						k.Quality.KPI = r.Result
					case "B3":
						k.Initiative.KPI = r.Result
					case "C1":
						k.Punctuality.KPI = r.Result
					case "C2":
						k.Attitude.KPI = r.Result
					}
				}
			}
		}
		if a := c.adjustment(groups); a != nil {
			k.AdjustedKPI = &a.TotalKPI
		}
	}
	return nil
}

// MonthKPI is a member's KPI of one month, for payroll.
type MonthKPI struct {
	Real     float64
	Adjusted *float64
	Closed   bool
}

// MonthKPIs returns the KPI of a month by member ID (memberID "" = everyone). It checks no
// permission: the caller must.
func (s *services) MonthKPIs(ctx context.Context, workspaceID, memberID, month string) (map[string]MonthKPI, error) {
	sheets, err := s.kpiSheets(ctx, workspaceID, "", serverGrant, memberID, month, false)
	if err != nil {
		return nil, err
	}
	out := make(map[string]MonthKPI, len(sheets))
	for _, sh := range sheets {
		k := MonthKPI{Real: round2(sh.TotalKPI), Closed: sh.ClosedAt != nil}
		if sh.Adjusted != nil {
			k.Adjusted = &sh.Adjusted.TotalKPI
		}
		out[sh.MemberID] = k
	}
	return out, nil
}

// CloseDueKPI closes last month's KPI of everyone it is still open for, from the 5th on.
func (s *services) CloseDueKPI(ctx context.Context, now time.Time) error {
	now = now.In(vntime.Location)
	if now.Day() < kpiCloseDay {
		return nil
	}
	end := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, vntime.Location)
	month := end.AddDate(0, -1, 0)
	ids, err := s.repo.ListWorkspacesToCloseKPI(ctx, month, end)
	if err != nil {
		return err
	}
	for _, ws := range ids {
		if err := s.closeKPI(ctx, ws, "", "", month, false); err != nil {
			slog.Error("closing the month's KPI failed", "workspace", ws, "month", month.Format("2006-01"), "error", err)
		}
	}
	return nil
}

// Start closes due months now and every hour.
func (s *services) Start(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			if err := s.CloseDueKPI(ctx, time.Now()); err != nil {
				slog.Error("closing due KPI failed", "error", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}

// @Summary Close a month's KPI and store hand-made changes
// @Description Stores the real figures of the given members and, next to them, what was changed by hand; the real figures are never overwritten by a change. Needs performance.manage.
// @Tags Performance
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param workspaceId path string true "Workspace ID"
// @Param request body SaveKPIClosingRequest true "Body"
// @Success 200 {array} KPISheetResponse
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/kpi/closing [put]
func (h *Handler) SaveKPIClosing(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	var req SaveKPIClosingRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "Dữ liệu không hợp lệ")
		return
	}
	resp, err := h.kpi.SaveKPIClosing(r.Context(), r.PathValue("workspaceId"), callerID, req)
	if err != nil {
		writeServiceError(w, err, "Không thể chốt KPI")
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}
