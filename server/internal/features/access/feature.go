package access

import (
	"net/http"

	"github.com/alexcao194/kairso/internal/database"
	"github.com/alexcao194/kairso/pkg/httpx"
	"github.com/alexcao194/kairso/pkg/pgutil"
)

// Feature is a part of Kairso a workspace turns on in its settings; off by default.
type Feature string

const (
	FeatureKPI     Feature = "kpi"
	FeaturePayroll Feature = "payroll"
)

// Gate refuses the routes of a feature the workspace has not turned on.
type Gate struct{ q *database.Queries }

func NewGate(q *database.Queries) Gate { return Gate{q: q} }

// Require wraps a handler of a route with {workspaceId}.
func (g Gate) Require(f Feature, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ws, err := pgutil.ParseUUID(r.PathValue("workspaceId"))
		if err != nil {
			httpx.Error(w, http.StatusNotFound, "Không tìm thấy dữ liệu")
			return
		}
		row, err := g.q.GetWorkspaceFeatures(r.Context(), ws)
		if err != nil {
			httpx.Error(w, http.StatusNotFound, "Không tìm thấy dữ liệu")
			return
		}
		if (f == FeatureKPI && !row.KpiEnabled) || (f == FeaturePayroll && !row.PayrollEnabled) {
			httpx.Error(w, http.StatusForbidden, "Workspace chưa bật tính năng này")
			return
		}
		next(w, r)
	}
}
