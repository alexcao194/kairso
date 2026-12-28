package payroll

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/alexcao194/kairso/internal/features/attendance"
	"github.com/alexcao194/kairso/internal/features/performance"
	"github.com/alexcao194/kairso/pkg/vntime"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/xuri/excelize/v2"
)

// The template: 154 h of 170 at KPI 76.67 of 85, 10% tax.
func TestPay(t *testing.T) {
	st := PayrollSettingsResponse{StandardHours: 170, StandardKPI: 85, TaxPercent: 10}
	h, g, n := pay(154, 17_000_000, 76.67, st)
	if h != 15_400_000 || g != 13_890_800 || n != 12_501_720 {
		t.Fatalf("pay = %d %d %d", h, g, n)
	}
}

// Runs against a real, migrated database:
// KAIRSO_TEST_DATABASE_URL=postgres://… go test ./internal/features/payroll/
// KAIRSO_TEST_PDF_OUT=dir also writes the workbook there.
func TestPayroll(t *testing.T) {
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
	perf, _, _, _, kpi := performance.NewServices(performance.NewRepository(pool), nil)
	att, _, _, _, _, _, _, _, _ := attendance.NewServices(attendance.NewRepository(pool), nil)
	svc := NewService(pool, perf, att)

	one := func(sql string, args ...any) (id string) {
		t.Helper()
		if err := pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return id
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	suffix := time.Now().Format("150405.000000")
	user := func(name string) string {
		return one(`INSERT INTO users (name, alias, firebase_uid, created_at) VALUES ($1, $2, $2, now() - interval '1 year') RETURNING id`, name, name+suffix)
	}
	boss, admin, staff, outsider := user("Boss"), user("Admin"), user("Staff"), user("Outsider")
	ws := one(`INSERT INTO workspaces (name, created_by_id, created_at, kpi_enabled, payroll_enabled) VALUES ('Payroll test', $1, now() - interval '1 year', true, true) RETURNING id`, boss)
	for id, role := range map[string]string{boss: "holder", admin: "admin", staff: "member"} {
		_, err := pool.Exec(ctx, `INSERT INTO workspace_users (workspace_id, user_id, role) VALUES ($1, $2, $3::workspace_role)`, ws, id, role)
		must(err)
	}

	now := time.Now().In(vntime.Location)
	thisMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, vntime.Location)
	last := thisMonth.AddDate(0, -1, 0)
	month, before := last.Format("2006-01"), last.AddDate(0, -1, 0).Format("2006-01")
	// Staff: scheduled 8–12, present 9–13: three hours count, over two sessions of one day.
	// The next day is scheduled but missed.
	day := last.AddDate(0, 0, 9)
	dayID := one(`INSERT INTO work_schedule_days (workspace_id, member_id, schedule_date, status) VALUES ($1, $2, $3::date, 'approved') RETURNING id`, ws, staff, day.Format(time.DateOnly))
	one(`INSERT INTO work_schedule_sessions (day_id, start_at, end_at) VALUES ($1, $2, $3) RETURNING id`, dayID, day.Add(8*time.Hour), day.Add(10*time.Hour))
	one(`INSERT INTO work_schedule_sessions (day_id, start_at, end_at) VALUES ($1, $2, $3) RETURNING id`, dayID, day.Add(10*time.Hour), day.Add(12*time.Hour))
	missed := day.AddDate(0, 0, 1)
	missedID := one(`INSERT INTO work_schedule_days (workspace_id, member_id, schedule_date, status) VALUES ($1, $2, $3::date, 'approved') RETURNING id`, ws, staff, missed.Format(time.DateOnly))
	one(`INSERT INTO work_schedule_sessions (day_id, start_at, end_at) VALUES ($1, $2, $3) RETURNING id`, missedID, missed.Add(8*time.Hour), missed.Add(12*time.Hour))
	for typ, h := range map[string]int{"check_in": 9, "check_out": 13} {
		one(`INSERT INTO attendance_records (workspace_id, member_id, type, recorded_at, latitude, longitude, wifi_bssid, distance_meters) VALUES ($1, $2, $3, $4, 0, 0, '', 0) RETURNING id`, ws, staff, typ, day.Add(time.Duration(h)*time.Hour))
	}

	// Only the holder sees salaries by default, and an outsider sees nothing at all.
	for _, who := range []string{admin, staff} {
		if _, err := svc.Month(ctx, ws, who, month); !errors.Is(err, ErrForbidden) {
			t.Fatalf("payroll read without permission: %v", err)
		}
		if _, _, err := svc.Export(ctx, ws, who, month, nil); !errors.Is(err, ErrForbidden) {
			t.Fatalf("payroll exported without permission: %v", err)
		}
		if _, err := svc.SetSalary(ctx, ws, who, who, SetSalaryRequest{FromMonth: month, Amount: 1}); !errors.Is(err, ErrForbidden) {
			t.Fatalf("own salary set: %v", err)
		}
		if _, err := svc.Salaries(ctx, ws, who, boss); !errors.Is(err, ErrForbidden) {
			t.Fatalf("salary history read: %v", err)
		}
		// Bank accounts are on the profile, which the whole workspace may open.
		if _, err := svc.BankAccounts(ctx, ws, who, boss); err != nil {
			t.Fatalf("a colleague's bank accounts: %v", err)
		}
	}
	if _, err := svc.BankAccounts(ctx, ws, outsider, boss); !errors.Is(err, ErrNotFound) {
		t.Fatalf("outsider read bank accounts: %v", err)
	}
	if _, err := svc.BankAccounts(ctx, ws, boss, outsider); !errors.Is(err, ErrNotFound) {
		t.Fatalf("bank accounts of someone outside the workspace: %v", err)
	}
	if _, err := svc.Mine(ctx, ws, outsider, month); !errors.Is(err, ErrNotFound) {
		t.Fatalf("outsider: %v", err)
	}

	// A raise applies from its month on.
	_, err = svc.SetSalary(ctx, ws, boss, staff, SetSalaryRequest{FromMonth: before, Amount: 10_000_000})
	must(err)
	_, err = svc.SetSalary(ctx, ws, boss, staff, SetSalaryRequest{FromMonth: month, Amount: 17_000_000})
	must(err)
	mine := func(m string) PayrollRowResponse {
		t.Helper()
		r, err := svc.Mine(ctx, ws, staff, m)
		must(err)
		return r.Pay
	}
	if p := mine(before); *p.Salary != 10_000_000 || *p.Net != 0 {
		t.Fatalf("month before the raise: %+v", p)
	}
	p := mine(month)
	if *p.Salary != 17_000_000 || p.Hours != 3 || *p.HourlyPay != 300_000 || p.KPIAdjusted {
		t.Fatalf("my pay: %+v", p)
	}

	// A QR picture has to be one the member uploaded; saving without the field keeps it.
	svc.SetFileURL(func(o string) string { return "https://cdn.test/kairso/" + o })
	qr := func(owner string) *string {
		u := "https://cdn.test/kairso/avatars/bank_qr/" + owner + "/0b9f9b5e-3a63-4a53-9f0e-1c2f0c7a1d11.png"
		return &u
	}
	withQR := SaveBankAccountRequest{BankName: "QR", AccountNumber: "55556666", AccountHolder: "BOSS"}
	evil, traversal, none := "https://evil.test/x.png", *qr(boss)+"/../x", ""
	for _, bad := range []*string{&evil, &traversal, qr(staff)} {
		withQR.QRURL = bad
		if _, err := svc.AddBankAccount(ctx, ws, boss, withQR); !errors.As(err, new(ValidationError)) {
			t.Fatalf("QR %q accepted: %v", *bad, err)
		}
	}
	for _, c := range []struct{ send, want *string }{{qr(boss), qr(boss)}, {nil, qr(boss)}, {&none, &none}} {
		withQR.QRURL = c.send
		list, err := svc.BankAccounts(ctx, ws, boss, boss)
		must(err)
		if len(list) == 0 {
			_, err = svc.AddBankAccount(ctx, ws, boss, withQR)
		} else {
			_, err = svc.UpdateBankAccount(ctx, ws, boss, list[0].ID, withQR)
		}
		must(err)
		if list, err = svc.BankAccounts(ctx, ws, staff, boss); err != nil || len(list) != 1 || list[0].QRURL != *c.want {
			t.Fatalf("QR = %+v, want %q (%v)", list, *c.want, err)
		}
	}
	// Bank accounts: the first is primary, and there is always exactly one.
	_, err = svc.AddBankAccount(ctx, ws, staff, SaveBankAccountRequest{BankName: "VCB", AccountNumber: "0011 0022-33", AccountHolder: "STAFF"})
	must(err)
	acc, err := svc.AddBankAccount(ctx, ws, staff, SaveBankAccountRequest{BankName: "TCB", AccountNumber: "190333444555666777", AccountHolder: "STAFF", IsPrimary: true})
	must(err)
	if len(acc) != 2 || !acc[0].IsPrimary || acc[0].BankName != "TCB" || acc[1].IsPrimary {
		t.Fatalf("accounts %+v", acc)
	}
	if _, err := svc.AddBankAccount(ctx, ws, staff, SaveBankAccountRequest{BankName: "vcb", AccountNumber: "00110022 33", AccountHolder: "STAFF"}); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("duplicate account: %v", err)
	}
	if _, err := svc.UpdateBankAccount(ctx, ws, boss, acc[0].ID, SaveBankAccountRequest{BankName: "X", AccountNumber: "9999", AccountHolder: "BOSS"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("someone else changed the account: %v", err)
	}
	acc, err = svc.DeleteBankAccount(ctx, ws, staff, acc[0].ID)
	must(err)
	if len(acc) != 1 || !acc[0].IsPrimary || acc[0].AccountNumber != "0011002233" {
		t.Fatalf("after deleting the primary: %+v", acc)
	}

	// Closing with a change by hand: pay uses it, the real KPI stays.
	real := p.RealKPI
	total := 80.5
	if _, err := kpi.SaveKPIClosing(ctx, ws, staff, performance.SaveKPIClosingRequest{Month: month, Members: []performance.SaveKPIClosingMember{{MemberID: staff, Total: &total}}}); !errors.Is(err, performance.ErrForbidden) {
		t.Fatalf("staff adjusted their KPI: %v", err)
	}
	save := func(m performance.SaveKPIClosingMember) performance.KPISheetResponse {
		t.Helper()
		m.MemberID = staff
		sheets, err := kpi.SaveKPIClosing(ctx, ws, boss, performance.SaveKPIClosingRequest{Month: month, Members: []performance.SaveKPIClosingMember{m}})
		must(err)
		for _, s := range sheets {
			if s.MemberID == staff {
				return s
			}
		}
		t.Fatal("no sheet")
		return performance.KPISheetResponse{}
	}
	s := save(performance.SaveKPIClosingMember{Total: &total, Note: "Bù tháng trước"})
	if s.ClosedAt == nil || s.ClosedBy != "Boss" || s.TotalKPI != real || s.Adjusted == nil || s.Adjusted.TotalKPI != total {
		t.Fatalf("closed: %+v %+v", s, s.Adjusted)
	}
	if p := mine(month); p.KPI != total || p.RealKPI != real || !p.KPIAdjusted || !p.KPIClosed {
		t.Fatalf("pay after the change: %+v", p)
	}
	s = save(performance.SaveKPIClosingMember{Results: map[string]float64{"C2": 3}})
	if s.Adjusted.FixedTotal != nil || s.Adjusted.TotalKPI != real+3 {
		t.Fatalf("one criterion changed: %+v, real %v", s.Adjusted, real)
	}
	// The real figures are stored: a late rating changes them only by closing again.
	_, err = pool.Exec(ctx, `INSERT INTO workspace_kpi_settings (workspace_id, customer_weight, progress_weight, quality_weight, initiative_weight, punctuality_weight, attitude_weight) VALUES ($1, 50, 10, 10, 10, 10, 10)`, ws)
	must(err)
	if sh, err := kpi.GetKPISheet(ctx, ws, staff, staff, month); err != nil || sh.TotalKPI != real || sh.LiveTotalKPI == real {
		t.Fatalf("closed month moved: %+v %v", sh, err)
	}
	if _, err := kpi.SetAttitude(ctx, ws, boss, performance.SetAttitudeRequest{MemberID: staff, Month: month, Score: 4}); err != nil {
		t.Fatal(err)
	}
	if sh, err := kpi.GetKPISheet(ctx, ws, staff, staff, month); err != nil || sh.TotalKPI != sh.LiveTotalKPI || sh.Adjusted == nil {
		t.Fatalf("rating after closing: %+v %v", sh, err)
	}

	// The export of changed figures carries no signature; the plain one keeps the real figures.
	if _, err := kpi.SignKPISheet(ctx, ws, staff, staff, month, performance.KPIRolePerformer); err != nil {
		t.Fatal(err)
	}
	adj, err := kpi.KPISheetsForPDF(ctx, ws, boss, performance.KPIFilter{Month: month, MemberID: staff, Adjusted: true})
	must(err)
	plain, err := kpi.KPISheetsForPDF(ctx, ws, boss, performance.KPIFilter{Month: month, MemberID: staff})
	must(err)
	if len(adj[0].Signatures) != 0 || len(plain[0].Signatures) != 1 || adj[0].TotalKPI == plain[0].TotalKPI {
		t.Fatalf("exports: adjusted %v (%d), real %v (%d)", adj[0].TotalKPI, len(adj[0].Signatures), plain[0].TotalKPI, len(plain[0].Signatures))
	}

	// From the 5th on the server closes whoever is left, once.
	closed := func() (n int) {
		must(pool.QueryRow(ctx, `SELECT count(*) FROM kpi_closings WHERE workspace_id = $1 AND month = $2::date`, ws, month+"-01").Scan(&n))
		return n
	}
	must(perf.CloseDueKPI(ctx, thisMonth.AddDate(0, 0, 3)))
	if n := closed(); n != 1 {
		t.Fatalf("closed before the 5th: %d", n)
	}
	must(perf.CloseDueKPI(ctx, thisMonth.AddDate(0, 0, 4)))
	must(perf.CloseDueKPI(ctx, thisMonth.AddDate(0, 0, 5)))
	if n := closed(); n != 3 {
		t.Fatalf("closed on the 5th: %d, want 3", n)
	}
	if sh, err := kpi.GetKPISheet(ctx, ws, boss, staff, month); err != nil || sh.ClosedBy != "Boss" || sh.Adjusted == nil {
		t.Fatalf("the server closed again over the manager: %+v %v", sh, err)
	}

	// Workbook.
	must(svc.SetNote(ctx, ws, boss, staff, SetNoteRequest{Month: month, Note: "Ghi chú"}))
	if p := mine(month); p.Note != "" {
		t.Fatal("the member reads the payroll note")
	}
	_, err = svc.UpdateSettings(ctx, ws, boss, PayrollUpdateSettingsRequest{Month: month, StandardHours: 160, StandardKPI: 80, TaxPercent: 7.5})
	must(err)
	if r, err := svc.Mine(ctx, ws, staff, before); err != nil || r.Settings.StandardHours != 170 {
		t.Fatalf("settings reach back: %+v %v", r, err)
	}
	_, data, err := svc.Export(ctx, ws, boss, month, []string{staff})
	must(err)
	if out := os.Getenv("KAIRSO_TEST_PDF_OUT"); out != "" {
		must(os.WriteFile(out+"/payroll.xlsx", data, 0o600))
	}
	f, err := excelize.OpenReader(bytes.NewReader(data))
	must(err)
	sheetName := f.GetSheetName(0)
	want := *mine(month).Net
	for cell, v := range map[string]string{"A2": "Staff", "B2": "3", "C1": "Số ngày đi làm", "C2": "1", "E2": "17000000", "K2": "0011002233", "M2": "Ghi chú"} {
		if got, _ := f.GetCellValue(sheetName, cell, excelize.Options{RawCellValue: true}); got != v {
			t.Errorf("%s = %q, want %q", cell, got, v)
		}
	}
	if formula, _ := f.GetCellFormula(sheetName, "I2"); formula != "H2 * 0.925" {
		t.Errorf("I2 formula %q", formula)
	}
	got, err := f.CalcCellValue(sheetName, "I2", excelize.Options{RawCellValue: true})
	must(err)
	var net float64
	if _, err := fmt.Sscan(got, &net); err != nil || net-float64(want) > 1 || float64(want)-net > 1 {
		t.Errorf("I2 calculates to %q, the app says %d", got, want)
	}
}
