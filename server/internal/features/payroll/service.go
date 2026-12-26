// Package payroll keeps salaries, members' bank accounts and the monthly payroll. Salaries are
// confidential: a member sees their own; everyone's needs the payroll.manage permission. Bank
// accounts are readable by the whole workspace.
package payroll

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/alexcao194/kairso/internal/api/rest/middleware"
	"github.com/alexcao194/kairso/internal/database"
	"github.com/alexcao194/kairso/internal/features/access"
	"github.com/alexcao194/kairso/internal/features/attendance"
	"github.com/alexcao194/kairso/internal/features/performance"
	"github.com/alexcao194/kairso/pkg/pgutil"
	"github.com/alexcao194/kairso/pkg/realtime"
	"github.com/alexcao194/kairso/pkg/vntime"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrForbidden = errors.New("Bạn không có quyền xem hoặc sửa thông tin lương")
	ErrNotFound  = errors.New("Không tìm thấy dữ liệu")
	ErrDuplicate = errors.New("Tài khoản ngân hàng này đã có")
)

// ValidationError is a bad request from the client.
type ValidationError string

func (e ValidationError) Error() string { return string(e) }

const (
	defaultStandardHours = 170
	defaultStandardKPI   = 85
	defaultTaxPercent    = 10

	maxSalary       = 100_000_000_000
	maxBankAccounts = 10
)

// KPISource gives the month's KPI by member; it checks no permission.
type KPISource interface {
	MonthKPIs(ctx context.Context, workspaceID, memberID, month string) (map[string]performance.MonthKPI, error)
}

// HoursSource gives the month's attendance by member; it checks no permission.
type HoursSource interface {
	MonthAttendance(ctx context.Context, workspaceID, memberID, month string) (map[string]attendance.MonthAttendance, error)
}

type Service struct {
	db       *pgxpool.Pool
	q        *database.Queries
	kpi      KPISource
	hours    HoursSource
	realtime realtime.Broadcaster
	// fileURL gives the public URL of a stored file.
	fileURL func(objectName string) string
}

func NewService(db *pgxpool.Pool, kpi KPISource, hours HoursSource) *Service {
	return &Service{db: db, q: database.New(db), kpi: kpi, hours: hours}
}

// SetFileURL lets members attach QR pictures they uploaded.
func (s *Service) SetFileURL(fn func(objectName string) string) { s.fileURL = fn }

func (s *Service) SetRealtime(rt realtime.Broadcaster) { s.realtime = rt }

// changed tells open screens to reload. It names no person and carries no figure: every member
// of the workspace receives it.
func (s *Service) changed(ctx context.Context, workspaceID, callerID string) {
	if s.realtime == nil {
		return
	}
	s.realtime.Broadcast(realtime.Event{
		Type: "payroll.updated", WorkspaceID: workspaceID, EntityID: workspaceID,
		ActorID: callerID, ActorConnID: middleware.GetConnIDFromContext(ctx),
	})
}

func (s *Service) access(ctx context.Context, workspaceID, callerID string) (ws, uid pgtype.UUID, g access.Grant, err error) {
	if ws, err = pgutil.ParseUUID(workspaceID); err != nil {
		return ws, uid, g, ErrNotFound
	}
	if uid, err = pgutil.ParseUUID(callerID); err != nil {
		return ws, uid, g, ErrNotFound
	}
	if g, err = access.LoadUUID(ctx, s.q, ws, uid); err != nil {
		return ws, uid, g, err
	}
	if !g.IsMember() {
		return ws, uid, g, ErrNotFound
	}
	return ws, uid, g, nil
}

func (s *Service) manager(ctx context.Context, workspaceID, callerID string) (ws, uid pgtype.UUID, err error) {
	ws, uid, g, err := s.access(ctx, workspaceID, callerID)
	if err == nil && !g.Can(access.PayrollManage) {
		err = ErrForbidden
	}
	return ws, uid, err
}

// member checks that memberID belongs to the workspace.
func (s *Service) member(ctx context.Context, ws pgtype.UUID, memberID string) (pgtype.UUID, error) {
	mid, err := pgutil.ParseUUID(memberID)
	if err != nil {
		return mid, ErrNotFound
	}
	ok, err := s.q.IsWorkspaceMember(ctx, database.IsWorkspaceMemberParams{WorkspaceID: ws, UserID: mid})
	if err == nil && !ok {
		err = ErrNotFound
	}
	return mid, err
}

// parseMonth reads YYYY-MM; empty is the current month in Vietnam.
func parseMonth(v string) (string, pgtype.Date, error) {
	if v == "" {
		v = time.Now().In(vntime.Location).Format("2006-01")
	}
	t, err := time.Parse("2006-01", v)
	if err != nil {
		return v, pgtype.Date{}, ValidationError("Tháng phải theo định dạng YYYY-MM")
	}
	return v, pgtype.Date{Time: t, Valid: true}, nil
}

func monthOf(d pgtype.Date) string { return d.Time.Format("2006-01") }

func (s *Service) settings(ctx context.Context, ws pgtype.UUID, month pgtype.Date) (PayrollSettingsResponse, error) {
	row, err := s.q.GetPayrollSettingsForMonth(ctx, database.GetPayrollSettingsForMonthParams{WorkspaceID: ws, FromMonth: month})
	if errors.Is(err, pgx.ErrNoRows) {
		return PayrollSettingsResponse{StandardHours: defaultStandardHours, StandardKPI: defaultStandardKPI, TaxPercent: defaultTaxPercent}, nil
	}
	if err != nil {
		return PayrollSettingsResponse{}, err
	}
	return PayrollSettingsResponse{StandardHours: row.StandardHours, StandardKPI: row.StandardKpi, TaxPercent: row.TaxPercent, FromMonth: monthOf(row.FromMonth)}, nil
}

// pay is the template's arithmetic: hours × salary ÷ standard hours, × KPI ÷ standard KPI, less tax.
func pay(hours float64, salary int64, kpi float64, st PayrollSettingsResponse) (hourly, gross, net int64) {
	h := hours * float64(salary) / st.StandardHours
	g := h * kpi / st.StandardKPI
	return int64(math.Round(h)), int64(math.Round(g)), int64(math.Round(g * (100 - st.TaxPercent) / 100))
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// month builds the payroll of a month (memberID "" = everyone); it checks no permission.
func (s *Service) month(ctx context.Context, ws, mid pgtype.UUID, monthIn string) (*PayrollMonthResponse, error) {
	month, date, err := parseMonth(monthIn)
	if err != nil {
		return nil, err
	}
	st, err := s.settings(ctx, ws, date)
	if err != nil {
		return nil, err
	}
	workspaceID, memberID := pgutil.UUIDToString(ws), ""
	if mid.Valid {
		memberID = pgutil.UUIDToString(mid)
	}
	members, err := s.q.ListWorkspaceMembersForStatistics(ctx, database.ListWorkspaceMembersForStatisticsParams{WorkspaceID: ws, MemberID: mid})
	if err != nil {
		return nil, err
	}
	hours, err := s.hours.MonthAttendance(ctx, workspaceID, memberID, month)
	if err != nil {
		return nil, err
	}
	kpis, err := s.kpi.MonthKPIs(ctx, workspaceID, memberID, month)
	if err != nil {
		return nil, err
	}
	salaries, err := s.q.ListSalariesForMonth(ctx, database.ListSalariesForMonthParams{WorkspaceID: ws, Month: date, MemberID: mid})
	if err != nil {
		return nil, err
	}
	salaryOf := map[pgtype.UUID]database.ListSalariesForMonthRow{}
	for _, r := range salaries {
		salaryOf[r.MemberID] = r
	}
	notes, err := s.q.ListPayrollNotes(ctx, database.ListPayrollNotesParams{WorkspaceID: ws, Month: date, MemberID: mid})
	if err != nil {
		return nil, err
	}
	noteOf := map[pgtype.UUID]string{}
	for _, n := range notes {
		noteOf[n.MemberID] = n.Note
	}
	banks, err := s.q.ListBankAccounts(ctx, database.ListBankAccountsParams{WorkspaceID: ws, MemberID: mid})
	if err != nil {
		return nil, err
	}
	bankOf := map[pgtype.UUID]*BankAccountResponse{}
	for _, b := range banks {
		if b.IsPrimary {
			r := bankResponse(b)
			bankOf[b.MemberID] = &r
		}
	}

	out := &PayrollMonthResponse{Month: month, Settings: st, Rows: make([]PayrollRowResponse, 0, len(members))}
	for _, m := range members {
		id := pgutil.UUIDToString(m.MemberID)
		k := kpis[id]
		row := PayrollRowResponse{
			MemberID: id, MemberName: m.MemberName, MemberAlias: m.MemberAlias, MemberAvatar: pgutil.Text(m.MemberAvatar),
			Hours: round2(hours[id].Hours), Days: hours[id].Days, KPI: k.Real, RealKPI: k.Real, KPIAdjusted: k.Adjusted != nil, KPIClosed: k.Closed,
			Bank: bankOf[m.MemberID], Note: noteOf[m.MemberID],
		}
		if row.MemberName == "" {
			row.MemberName = m.MemberAlias
		}
		if k.Adjusted != nil {
			row.KPI = *k.Adjusted
		}
		t := &out.Totals
		t.Members++
		t.Hours += row.Hours
		if row.Bank == nil {
			t.WithoutBank++
		}
		if sal, ok := salaryOf[m.MemberID]; ok {
			amount := sal.Amount
			hourly, gross, net := pay(row.Hours, amount, row.KPI, st)
			row.Salary, row.SalaryFrom, row.HourlyPay, row.Gross, row.Net = &amount, monthOf(sal.FromMonth), &hourly, &gross, &net
			t.WithSalary++
			t.HourlyPay += hourly
			t.Gross += gross
			t.Net += net
		}
		out.Rows = append(out.Rows, row)
	}
	out.Totals.Hours = round2(out.Totals.Hours)
	out.Totals.Tax = out.Totals.Gross - out.Totals.Net
	return out, nil
}

// Month is everyone's payroll. Needs payroll.manage.
func (s *Service) Month(ctx context.Context, workspaceID, callerID, month string) (*PayrollMonthResponse, error) {
	ws, _, err := s.manager(ctx, workspaceID, callerID)
	if err != nil {
		return nil, err
	}
	return s.month(ctx, ws, pgtype.UUID{}, month)
}

// Mine is the caller's own pay.
func (s *Service) Mine(ctx context.Context, workspaceID, callerID, month string) (*MyPayResponse, error) {
	ws, uid, _, err := s.access(ctx, workspaceID, callerID)
	if err != nil {
		return nil, err
	}
	m, err := s.month(ctx, ws, uid, month)
	if err != nil {
		return nil, err
	}
	if len(m.Rows) == 0 {
		return nil, ErrNotFound
	}
	row := m.Rows[0]
	row.Note = "" // written for whoever pays, not for the member
	return &MyPayResponse{Month: m.Month, Settings: m.Settings, Pay: row}, nil
}

func (s *Service) UpdateSettings(ctx context.Context, workspaceID, callerID string, req PayrollUpdateSettingsRequest) (*PayrollSettingsResponse, error) {
	ws, uid, err := s.manager(ctx, workspaceID, callerID)
	if err != nil {
		return nil, err
	}
	if req.Month == "" {
		return nil, ValidationError("Cần tháng bắt đầu áp dụng")
	}
	_, date, err := parseMonth(req.Month)
	if err != nil {
		return nil, err
	}
	if !(req.StandardHours > 0 && req.StandardHours <= 744) || !(req.StandardKPI > 0 && req.StandardKPI <= 200) || !(req.TaxPercent >= 0 && req.TaxPercent <= 100) {
		return nil, ValidationError("Công chuẩn, KPI chuẩn hoặc thuế không hợp lệ")
	}
	if err := s.q.UpsertPayrollSettings(ctx, database.UpsertPayrollSettingsParams{
		WorkspaceID: ws, FromMonth: date, StandardHours: req.StandardHours, StandardKpi: req.StandardKPI, TaxPercent: req.TaxPercent, UpdatedBy: uid,
	}); err != nil {
		return nil, err
	}
	s.changed(ctx, workspaceID, callerID)
	st, err := s.settings(ctx, ws, date)
	return &st, err
}

// Salaries is a member's salary history, newest first: their own, or anyone's with payroll.manage.
func (s *Service) Salaries(ctx context.Context, workspaceID, callerID, memberID string) ([]SalaryResponse, error) {
	ws, _, g, err := s.access(ctx, workspaceID, callerID)
	if err != nil {
		return nil, err
	}
	if memberID != callerID && !g.Can(access.PayrollManage) {
		return nil, ErrForbidden
	}
	mid, err := s.member(ctx, ws, memberID)
	if err != nil {
		return nil, err
	}
	rows, err := s.q.ListMemberSalaries(ctx, database.ListMemberSalariesParams{WorkspaceID: ws, MemberID: mid})
	if err != nil {
		return nil, err
	}
	out := make([]SalaryResponse, 0, len(rows))
	for _, r := range rows {
		out = append(out, SalaryResponse{FromMonth: monthOf(r.FromMonth), Amount: r.Amount, UpdatedAt: r.UpdatedAt.Time})
	}
	return out, nil
}

func (s *Service) SetSalary(ctx context.Context, workspaceID, callerID, memberID string, req SetSalaryRequest) ([]SalaryResponse, error) {
	ws, uid, err := s.manager(ctx, workspaceID, callerID)
	if err != nil {
		return nil, err
	}
	mid, err := s.member(ctx, ws, memberID)
	if err != nil {
		return nil, err
	}
	if req.FromMonth == "" {
		return nil, ValidationError("Cần tháng bắt đầu áp dụng")
	}
	_, date, err := parseMonth(req.FromMonth)
	if err != nil {
		return nil, err
	}
	if req.Amount < 0 || req.Amount > maxSalary {
		return nil, ValidationError("Mức lương không hợp lệ")
	}
	if err := s.q.UpsertMemberSalary(ctx, database.UpsertMemberSalaryParams{WorkspaceID: ws, MemberID: mid, FromMonth: date, Amount: req.Amount, UpdatedBy: uid}); err != nil {
		return nil, err
	}
	s.changed(ctx, workspaceID, callerID)
	return s.Salaries(ctx, workspaceID, callerID, memberID)
}

func (s *Service) DeleteSalary(ctx context.Context, workspaceID, callerID, memberID, fromMonth string) error {
	ws, _, err := s.manager(ctx, workspaceID, callerID)
	if err != nil {
		return err
	}
	mid, err := s.member(ctx, ws, memberID)
	if err != nil {
		return err
	}
	_, date, err := parseMonth(fromMonth)
	if err != nil {
		return err
	}
	n, err := s.q.DeleteMemberSalary(ctx, database.DeleteMemberSalaryParams{WorkspaceID: ws, MemberID: mid, FromMonth: date})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	s.changed(ctx, workspaceID, callerID)
	return nil
}

func (s *Service) SetNote(ctx context.Context, workspaceID, callerID, memberID string, req SetNoteRequest) error {
	ws, _, err := s.manager(ctx, workspaceID, callerID)
	if err != nil {
		return err
	}
	mid, err := s.member(ctx, ws, memberID)
	if err != nil {
		return err
	}
	_, date, err := parseMonth(req.Month)
	if err != nil {
		return err
	}
	note := strings.TrimSpace(req.Note)
	if len([]rune(note)) > 500 {
		return ValidationError("Ghi chú tối đa 500 ký tự")
	}
	if err := s.q.UpsertPayrollNote(ctx, database.UpsertPayrollNoteParams{WorkspaceID: ws, MemberID: mid, Month: date, Note: note}); err != nil {
		return err
	}
	s.changed(ctx, workspaceID, callerID)
	return nil
}

// ---- bank accounts ----

func bankResponse(b database.MemberBankAccount) BankAccountResponse {
	return BankAccountResponse{
		ID: pgutil.UUIDToString(b.ID), BankName: b.BankName, AccountNumber: b.AccountNumber,
		AccountHolder: b.AccountHolder, Branch: b.Branch, IsPrimary: b.IsPrimary, QRURL: b.QrUrl,
	}
}

func bankResponses(rows []database.MemberBankAccount) []BankAccountResponse {
	out := make([]BankAccountResponse, 0, len(rows))
	for _, b := range rows {
		out = append(out, bankResponse(b))
	}
	return out
}

// BankAccounts lists a member's accounts, the primary first. They are on the member's profile,
// which everyone in the workspace may open. Only the member changes them.
func (s *Service) BankAccounts(ctx context.Context, workspaceID, callerID, memberID string) ([]BankAccountResponse, error) {
	ws, _, _, err := s.access(ctx, workspaceID, callerID)
	if err != nil {
		return nil, err
	}
	mid, err := s.member(ctx, ws, memberID)
	if err != nil {
		return nil, err
	}
	rows, err := s.q.ListBankAccounts(ctx, database.ListBankAccountsParams{WorkspaceID: ws, MemberID: mid})
	return bankResponses(rows), err
}

var accountNumberRe = regexp.MustCompile(`^[0-9A-Za-z]{4,34}$`)

func (r *SaveBankAccountRequest) clean() error {
	r.BankName, r.Branch = strings.TrimSpace(r.BankName), strings.TrimSpace(r.Branch)
	r.AccountHolder = strings.Join(strings.Fields(r.AccountHolder), " ")
	r.AccountNumber = strings.NewReplacer(" ", "", ".", "", "-", "").Replace(strings.TrimSpace(r.AccountNumber))
	switch {
	case r.BankName == "" || len([]rune(r.BankName)) > 120:
		return ValidationError("Cần tên ngân hàng (tối đa 120 ký tự)")
	case !accountNumberRe.MatchString(r.AccountNumber):
		return ValidationError("Số tài khoản gồm 4 đến 34 chữ số hoặc chữ cái")
	case r.AccountHolder == "" || len([]rune(r.AccountHolder)) > 120:
		return ValidationError("Cần tên chủ tài khoản (tối đa 120 ký tự)")
	case len([]rune(r.Branch)) > 120:
		return ValidationError("Chi nhánh tối đa 120 ký tự")
	}
	return nil
}

var qrFileRe = regexp.MustCompile(`^[0-9a-f-]{36}(\.[0-9a-z]{1,5})?$`)

// qrURL is the picture to keep: only one the member uploaded themself, since every profile
// visitor's browser loads it.
func (s *Service) qrURL(want *string, have string, uid pgtype.UUID) (string, error) {
	if want == nil {
		return have, nil
	}
	v := strings.TrimSpace(*want)
	if v == "" || v == have {
		return v, nil
	}
	if s.fileURL != nil {
		if name, ok := strings.CutPrefix(v, s.fileURL("avatars/bank_qr/"+pgutil.UUIDToString(uid))+"/"); ok && qrFileRe.MatchString(name) {
			return v, nil
		}
	}
	return "", ValidationError("Ảnh QR không hợp lệ, hãy tải ảnh lên lại")
}

// changeBank runs fn with the member's accounts locked, and keeps exactly one primary account.
func (s *Service) changeBank(ctx context.Context, workspaceID, callerID string, fn func(q *database.Queries, ws, uid pgtype.UUID, have []database.MemberBankAccount) error) ([]BankAccountResponse, error) {
	ws, uid, _, err := s.access(ctx, workspaceID, callerID)
	if err != nil {
		return nil, err
	}
	var rows []database.MemberBankAccount
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if _, err := q.LockWorkspaceMember(ctx, database.LockWorkspaceMemberParams{WorkspaceID: ws, UserID: uid}); err != nil {
			return err
		}
		list := database.ListBankAccountsParams{WorkspaceID: ws, MemberID: uid}
		have, err := q.ListBankAccounts(ctx, list)
		if err != nil {
			return err
		}
		if err := fn(q, ws, uid, have); err != nil {
			return err
		}
		if rows, err = q.ListBankAccounts(ctx, list); err != nil || len(rows) == 0 || rows[0].IsPrimary {
			return err
		}
		// The primary account went away: the oldest one left takes over.
		b := rows[0]
		if rows[0], err = q.UpdateBankAccount(ctx, database.UpdateBankAccountParams{
			ID: b.ID, WorkspaceID: ws, MemberID: uid, BankName: b.BankName, AccountNumber: b.AccountNumber, AccountHolder: b.AccountHolder, Branch: b.Branch, IsPrimary: true, QrUrl: b.QrUrl,
		}); err != nil {
			return err
		}
		return nil
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return nil, ErrDuplicate
	}
	if err != nil {
		return nil, err
	}
	s.changed(ctx, workspaceID, callerID)
	return bankResponses(rows), nil
}

func (s *Service) AddBankAccount(ctx context.Context, workspaceID, callerID string, req SaveBankAccountRequest) ([]BankAccountResponse, error) {
	if err := req.clean(); err != nil {
		return nil, err
	}
	return s.changeBank(ctx, workspaceID, callerID, func(q *database.Queries, ws, uid pgtype.UUID, have []database.MemberBankAccount) error {
		if len(have) >= maxBankAccounts {
			return ValidationError(fmt.Sprintf("Mỗi người có tối đa %d tài khoản", maxBankAccounts))
		}
		qr, err := s.qrURL(req.QRURL, "", uid)
		if err != nil {
			return err
		}
		if req.IsPrimary {
			if err := q.ClearPrimaryBankAccount(ctx, database.ClearPrimaryBankAccountParams{WorkspaceID: ws, MemberID: uid}); err != nil {
				return err
			}
		}
		_, err = q.CreateBankAccount(ctx, database.CreateBankAccountParams{
			WorkspaceID: ws, MemberID: uid, BankName: req.BankName, AccountNumber: req.AccountNumber,
			AccountHolder: req.AccountHolder, Branch: req.Branch, IsPrimary: req.IsPrimary || len(have) == 0, QrUrl: qr,
		})
		return err
	})
}

func (s *Service) UpdateBankAccount(ctx context.Context, workspaceID, callerID, accountID string, req SaveBankAccountRequest) ([]BankAccountResponse, error) {
	if err := req.clean(); err != nil {
		return nil, err
	}
	return s.changeBank(ctx, workspaceID, callerID, func(q *database.Queries, ws, uid pgtype.UUID, have []database.MemberBankAccount) error {
		i := slices.IndexFunc(have, func(b database.MemberBankAccount) bool { return pgutil.UUIDToString(b.ID) == accountID })
		if i < 0 {
			return ErrNotFound
		}
		qr, err := s.qrURL(req.QRURL, have[i].QrUrl, uid)
		if err != nil {
			return err
		}
		if req.IsPrimary && !have[i].IsPrimary {
			if err := q.ClearPrimaryBankAccount(ctx, database.ClearPrimaryBankAccountParams{WorkspaceID: ws, MemberID: uid}); err != nil {
				return err
			}
		}
		_, err = q.UpdateBankAccount(ctx, database.UpdateBankAccountParams{
			ID: have[i].ID, WorkspaceID: ws, MemberID: uid, BankName: req.BankName, AccountNumber: req.AccountNumber,
			// Another account must be made primary to stop this one being it.
			AccountHolder: req.AccountHolder, Branch: req.Branch, IsPrimary: req.IsPrimary || have[i].IsPrimary, QrUrl: qr,
		})
		return err
	})
}

func (s *Service) DeleteBankAccount(ctx context.Context, workspaceID, callerID, accountID string) ([]BankAccountResponse, error) {
	id, err := pgutil.ParseUUID(accountID)
	if err != nil {
		return nil, ErrNotFound
	}
	return s.changeBank(ctx, workspaceID, callerID, func(q *database.Queries, ws, uid pgtype.UUID, _ []database.MemberBankAccount) error {
		n, err := q.DeleteBankAccount(ctx, database.DeleteBankAccountParams{ID: id, WorkspaceID: ws, MemberID: uid})
		if err == nil && n == 0 {
			err = ErrNotFound
		}
		return err
	})
}
