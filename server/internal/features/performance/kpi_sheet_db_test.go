package performance

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/alexcao194/kairso/internal/database"
	"github.com/alexcao194/kairso/internal/features/docpdf"
	"github.com/alexcao194/kairso/internal/i18n"
	"github.com/jackc/pgx/v5/pgxpool"
)

type sentKPI struct{ typ, to string }
type fakePublisher struct{ sent []sentKPI }

func (f *fakePublisher) PublishPerformanceNotification(_ context.Context, e PerformanceNotificationEvent) error {
	f.sent = append(f.sent, sentKPI{e.Type, e.RecipientID})
	return nil
}

// Runs against a real, migrated database:
// KAIRSO_TEST_DATABASE_URL=postgres://… go test ./internal/features/performance/
// KAIRSO_TEST_PDF_OUT=dir also writes the PDFs there.
func TestKPISheetSigning(t *testing.T) {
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
	pub := &fakePublisher{}
	svc, _, _, _, kpi := NewServices(NewRepository(pool), pub)

	one := func(sql string, args ...any) (id string) {
		t.Helper()
		if err := pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return id
	}
	suffix := time.Now().Format("150405.000000")
	user := func(name string) string {
		return one(`INSERT INTO users (name, alias, firebase_uid) VALUES ($1, $2, $3) RETURNING id`, name, string([]rune(name)[:2])+suffix, name+suffix)
	}
	boss, director, head, staff, other := user("Nguyễn Văn Chủ"), user("Trần Thị Giám Đốc"), user("Lê Trưởng Phòng"), user("Phạm Nhân Viên"), user("Đỗ Người Ngoài")
	ws := one(`INSERT INTO workspaces (name, created_by_id, kpi_enabled) VALUES ('KPI test', $1, true) RETURNING id`, boss)
	for id, role := range map[string]string{boss: "holder", director: "member", head: "member", staff: "member", other: "member"} {
		if _, err := pool.Exec(ctx, `INSERT INTO workspace_users (workspace_id, user_id, role) VALUES ($1, $2, $3::workspace_role)`, ws, id, role); err != nil {
			t.Fatal(err)
		}
	}
	unit := func(name string, parent, controller, approver any) string {
		return one(`INSERT INTO org_nodes (workspace_id, kind, name, parent_id, kpi_controller_id, kpi_approver_id) VALUES ($1, 'unit', $2, $3, $4, $5) RETURNING id`, ws, name, parent, controller, approver)
	}
	person := func(uid, parent string) {
		one(`INSERT INTO org_nodes (workspace_id, kind, user_id, parent_id) VALUES ($1, 'person', $2, $3) RETURNING id`, ws, uid, parent)
	}
	company := unit("Công ty", nil, boss, director)
	tech := unit("Kỹ thuật", company, head, nil)
	team := unit("Nhóm app", tech, nil, nil)
	person(head, tech)
	person(staff, team)

	month := time.Now().Format("2006-01")
	get := func(caller, member string) *KPISheetResponse {
		t.Helper()
		s, err := kpi.GetKPISheet(ctx, ws, caller, member, month)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	// The team sets nothing: controller from Kỹ thuật, approver from Công ty.
	s := get(staff, staff)
	if s.Controller == nil || s.Controller.ID != head || s.Approver == nil || s.Approver.ID != director {
		t.Fatalf("signers = %+v / %+v", s.Controller, s.Approver)
	}
	// The head is not their own controller: the company's is used.
	if h := get(head, head); h.Controller == nil || h.Controller.ID != boss {
		t.Fatalf("head's controller = %+v", h.Controller)
	}
	// Not on the chart: nobody.
	if o := get(other, other); o.Controller != nil || o.Approver != nil {
		t.Fatalf("off-chart signers = %+v / %+v", o.Controller, o.Approver)
	}
	if _, err := kpi.GetKPISheet(ctx, ws, other, staff, month); !errors.Is(err, ErrNotFound) {
		t.Fatalf("outsider reads the sheet: %v", err)
	}
	if l, err := kpi.ListKPISheets(ctx, ws, head, month, false); err != nil || len(l) != 2 {
		t.Fatalf("head sees %d sheets, %v; want own and staff's", len(l), err)
	}

	sign := func(caller, role string) error {
		_, err := kpi.SignKPISheet(ctx, ws, caller, staff, month, role)
		return err
	}
	if err := sign(head, KPIRoleController); !errors.Is(err, ErrConflict) {
		t.Fatalf("controller signed before the performer: %v", err)
	}
	if err := sign(boss, KPIRolePerformer); !errors.Is(err, ErrForbidden) {
		t.Fatalf("someone else signed as the performer: %v", err)
	}
	if err := sign(staff, KPIRolePerformer); err != nil {
		t.Fatal(err)
	}
	if err := sign(staff, KPIRolePerformer); !errors.Is(err, ErrConflict) {
		t.Fatalf("signed twice: %v", err)
	}
	// Figures are frozen: attitude is refused, a new weight does not reach the sheet.
	before := get(staff, staff).TotalKPI
	if _, err := kpi.SetAttitude(ctx, ws, boss, SetAttitudeRequest{MemberID: staff, Month: month, Score: 5}); !errors.Is(err, ErrConflict) {
		t.Fatalf("attitude changed on a signed sheet: %v", err)
	}
	if _, err := svc.repo.SetAttitude(ctx, ws, boss, SetAttitudeRequest{MemberID: staff, Month: month, Score: 5}); err != nil {
		t.Fatal(err)
	}
	if s := get(staff, staff); s.TotalKPI != before || s.LiveTotalKPI == before || !s.Frozen {
		t.Fatalf("frozen = %v, total %v → %v, live %v", s.Frozen, before, s.TotalKPI, s.LiveTotalKPI)
	}
	if err := sign(head, KPIRoleController); err != nil {
		t.Fatal(err)
	}
	if _, err := kpi.UnsignKPISheet(ctx, ws, staff, staff, month, KPIRolePerformer); !errors.Is(err, ErrConflict) {
		t.Fatalf("performer's signature removed under the controller's: %v", err)
	}
	if _, err := kpi.UnsignKPISheet(ctx, ws, staff, staff, month, KPIRoleController); !errors.Is(err, ErrForbidden) {
		t.Fatalf("staff removed the controller's signature: %v", err)
	}
	if err := sign(director, KPIRoleApprover); err != nil {
		t.Fatal(err)
	}
	if s := get(staff, staff); s.Status != "completed" || s.NextRole != "" || len(s.Signatures) != 3 {
		t.Fatalf("after all signed: %+v", s)
	}
	want := []sentKPI{{NotificationTypeKPISheetToSign, head}, {NotificationTypeKPISheetToSign, director}, {NotificationTypeKPISheetCompleted, staff}}
	if len(pub.sent) != 3 || pub.sent[0] != want[0] || pub.sent[1] != want[1] || pub.sent[2] != want[2] {
		t.Fatalf("notifications = %v, want %v", pub.sent, want)
	}

	h := NewHandler(nil, nil, nil, kpi)
	h.SetPDF(docpdf.New(os.Getenv("PDF_FONT_DIR"), database.New(pool)))
	sheets, err := kpi.KPISheetsForPDF(ctx, ws, boss, KPIFilter{Month: month})
	if err != nil || len(sheets) != 5 {
		t.Fatalf("%d sheets, %v", len(sheets), err)
	}
	if _, err := kpi.ExportKPIExcel(ctx, ws, boss, KPIFilter{Month: month}); err != nil {
		t.Fatal(err)
	}
	if out := os.Getenv("KAIRSO_TEST_PDF_OUT"); out != "" {
		one := []KPISheetResponse{*get(staff, staff)}
		one[0].Groups[1].Rows[2].Notes = []string{"05/12 — Tự động hoá quy trình build và phát hành, giảm thời gian chờ (+2)", "12/12 — Gộp truy vấn (+1)"}
		for _, lang := range i18n.Languages {
			ctx := i18n.WithLocale(ctx, lang)
			data, err := h.kpiPDF(ctx, ws, one, false)
			if err != nil {
				t.Fatal(err)
			}
			x, err := kpi.ExportKPIExcel(ctx, ws, boss, KPIFilter{Month: month})
			if err != nil {
				t.Fatal(err)
			}
			t.Log(x.Filename)
			if err := errors.Join(os.WriteFile(out+"/kpi-"+lang+".pdf", data, 0o600), os.WriteFile(out+"/kpi-"+lang+".xlsx", x.Data, 0o600)); err != nil {
				t.Fatal(err)
			}
		}
		for name, v := range map[string][]KPISheetResponse{"one": one, "all": sheets} {
			data, err := h.kpiPDF(ctx, ws, v, false)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(out+"/kpi-"+name+".pdf", data, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}

	// Taken apart in reverse, the sheet becomes live again.
	for _, step := range []struct{ caller, role string }{{director, KPIRoleApprover}, {director, KPIRoleController}, {head, KPIRolePerformer}} {
		if _, err := kpi.UnsignKPISheet(ctx, ws, step.caller, staff, month, step.role); err != nil {
			t.Fatalf("%s: %v", step.role, err)
		}
	}
	if s := get(staff, staff); s.Frozen || s.TotalKPI != s.LiveTotalKPI || s.TotalKPI == before {
		t.Fatalf("still frozen: %+v", s)
	}
	// Leaving the workspace clears the unit's signers.
	if _, err := pool.Exec(ctx, `DELETE FROM workspace_users WHERE workspace_id = $1 AND user_id = $2`, ws, head); err != nil {
		t.Fatal(err)
	}
	if s := get(staff, staff); s.Controller == nil || s.Controller.ID != boss {
		t.Fatalf("controller after the head left = %+v", s.Controller)
	}
}
