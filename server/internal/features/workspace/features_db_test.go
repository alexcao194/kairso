package workspace

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/alexcao194/kairso/internal/database"
	"github.com/alexcao194/kairso/internal/features/access"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Runs against a real, migrated database:
// KAIRSO_TEST_DATABASE_URL=postgres://… go test ./internal/features/workspace/
func TestWorkspaceFeatures(t *testing.T) {
	url := os.Getenv("KAIRSO_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("KAIRSO_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	svc := NewService(NewRepository(pool))
	var boss string
	name := "Boss" + time.Now().Format("150405.000000")
	if err := pool.QueryRow(ctx, `INSERT INTO users (name, alias, firebase_uid) VALUES ('Boss', $1, $1) RETURNING id`, name).Scan(&boss); err != nil {
		t.Fatal(err)
	}
	on, off := true, false
	update := func(id string, req UpdateWorkspaceRequest, kpi, payroll bool) {
		t.Helper()
		ws, err := svc.UpdateWorkspace(ctx, id, boss, req)
		if err != nil {
			t.Fatal(err)
		}
		if ws.KPIEnabled != kpi || ws.PayrollEnabled != payroll {
			t.Fatalf("kpi=%v payroll=%v, want %v %v", ws.KPIEnabled, ws.PayrollEnabled, kpi, payroll)
		}
	}
	gate := access.NewGate(database.New(pool))
	status := func(id string, f access.Feature) int {
		r := httptest.NewRequest("GET", "/", nil)
		r.SetPathValue("workspaceId", id)
		w := httptest.NewRecorder()
		gate.Require(f, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })(w, r)
		return w.Code
	}

	ws, err := svc.CreateWorkspace(ctx, boss, CreateWorkspaceRequest{Name: "Features"})
	if err != nil {
		t.Fatal(err)
	}
	if ws.KPIEnabled || ws.PayrollEnabled {
		t.Fatal("features on in a new workspace")
	}
	if status(ws.ID, access.FeatureKPI) != http.StatusForbidden || status(ws.ID, access.FeaturePayroll) != http.StatusForbidden {
		t.Fatal("routes open while off")
	}
	update(ws.ID, UpdateWorkspaceRequest{KPIEnabled: &on}, true, false)
	if status(ws.ID, access.FeatureKPI) != http.StatusOK || status(ws.ID, access.FeaturePayroll) != http.StatusForbidden {
		t.Fatal("only KPI should be open")
	}
	update(ws.ID, UpdateWorkspaceRequest{KPIEnabled: &off}, false, false)
	update(ws.ID, UpdateWorkspaceRequest{PayrollEnabled: &on}, true, true) // payroll brings KPI
	renamed := "Renamed"
	update(ws.ID, UpdateWorkspaceRequest{Name: &renamed}, true, true)
	update(ws.ID, UpdateWorkspaceRequest{KPIEnabled: &off}, false, false) // and goes with it
}
