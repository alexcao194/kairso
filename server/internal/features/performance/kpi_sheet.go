package performance

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/alexcao194/kairso/internal/api/rest/middleware"
	"github.com/alexcao194/kairso/internal/database"
	"github.com/alexcao194/kairso/internal/features/access"
	"github.com/alexcao194/kairso/internal/features/docpdf"
	"github.com/alexcao194/kairso/internal/i18n"
	"github.com/alexcao194/kairso/pkg/httpx"
	"github.com/alexcao194/kairso/pkg/pgutil"
	"github.com/alexcao194/kairso/pkg/vntime"
	"github.com/jackc/pgx/v5/pgtype"
)

var kpiRoleLabels = map[string]string{
	KPIRolePerformer:  "Người thực hiện",
	KPIRoleController: "Người kiểm soát",
	KPIRoleApprover:   "Người phê duyệt",
}

// kpiSignersOf finds a member's KPI controller and approver on the org chart: for each role,
// the nearest unit above the member that sets it. A unit that names the member themself is
// passed over, so a head does not control or approve their own sheet. "" = nobody.
func kpiSignersOf(nodes []database.OrgNode, memberID string) (controller, approver string) {
	byID := make(map[pgtype.UUID]database.OrgNode, len(nodes))
	var cur pgtype.UUID
	for _, n := range nodes {
		byID[n.ID] = n
		if n.UserID.Valid && pgutil.UUIDToString(n.UserID) == memberID {
			cur = n.ParentID
		}
	}
	pick := func(have string, id pgtype.UUID) string {
		if have != "" || !id.Valid {
			return have
		}
		if v := pgutil.UUIDToString(id); v != memberID {
			return v
		}
		return ""
	}
	for steps := 0; cur.Valid && steps <= len(nodes); steps++ {
		n, ok := byID[cur]
		if !ok {
			break
		}
		controller, approver = pick(controller, n.KpiControllerID), pick(approver, n.KpiApproverID)
		cur = n.ParentID
	}
	return controller, approver
}

// nextKPIRole is the role that signs next: performer, then controller, then approver. A role
// nobody holds is passed over. "" once the approver signed or nobody is left to sign.
func nextKPIRole(s *KPISheetResponse) string {
	if s.signature(KPIRoleApprover) != nil {
		return ""
	}
	for _, role := range kpiSignRoles {
		if s.signature(role) == nil && s.person(role) != nil {
			return role
		}
	}
	return ""
}

// lastKPIRole is the latest role that signed; signatures come off in reverse order.
func lastKPIRole(s *KPISheetResponse) string {
	for _, role := range slices.Backward(kpiSignRoles) {
		if s.signature(role) != nil {
			return role
		}
	}
	return ""
}

// resolveKPISheet fills the fields that follow from the signatures and who is asking.
func resolveKPISheet(s *KPISheetResponse, callerID string, manager bool) {
	s.Frozen = len(s.Signatures) > 0
	s.Status = "unsigned"
	if s.Frozen {
		s.Status = "in_progress"
	}
	if s.signature(KPIRoleApprover) != nil {
		s.Status = "completed"
	}
	s.NextRole = nextKPIRole(s)
	s.CanSign = s.NextRole != "" && s.person(s.NextRole).ID == callerID
	s.CanUnsign = ""
	if last := lastKPIRole(s); last != "" {
		signs := func(p *KPISheetPerson) bool { return p != nil && p.ID == callerID }
		if manager || s.signature(last).UserID == callerID || signs(s.Controller) || signs(s.Approver) {
			s.CanUnsign = last
		}
	}
}

// kpiSheets builds the sheets the caller may see: their own, those they control, approve or
// signed, and everyone's with performance.manage. detail adds the criteria. A closed month shows
// the figures stored then.
func (s *services) kpiSheets(ctx context.Context, workspaceID, callerID string, g access.Grant, memberID, month string, detail bool) ([]KPISheetResponse, error) {
	return s.buildKPISheets(ctx, workspaceID, callerID, g, memberID, month, detail, false)
}

// buildKPISheets is kpiSheets; recompute ignores what a closed month stored.
func (s *services) buildKPISheets(ctx context.Context, workspaceID, callerID string, g access.Grant, memberID, month string, detail, recompute bool) ([]KPISheetResponse, error) {
	from, to, err := resolveKPIPeriod(month)
	if err != nil {
		return nil, err
	}
	month = from.Format("2006-01")
	kpis, err := s.computeKPI(ctx, workspaceID, memberID, KPIFilter{Month: month})
	if err != nil {
		return nil, err
	}
	signed, err := s.repo.ListKPISheets(ctx, workspaceID, memberID, from)
	if err != nil {
		return nil, err
	}
	closings, err := s.repo.ListKPIClosings(ctx, workspaceID, memberID, from)
	if err != nil {
		return nil, err
	}
	nodes, err := s.repo.ListOrgNodes(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	members, err := s.repo.ListWorkspaceMembersForStatistics(ctx, workspaceID, "")
	if err != nil {
		return nil, err
	}
	people := make(map[string]*KPISheetPerson, len(members))
	for _, m := range members {
		id := pgutil.UUIDToString(m.MemberID)
		name := firstNonEmpty(m.MemberName, m.MemberAlias)
		people[id] = &KPISheetPerson{ID: id, Name: name, Avatar: pgutil.Text(m.MemberAvatar)}
	}
	var settings *KPISettingsResponse
	var records map[string]*kpiMemberRecords
	if detail || len(closings) > 0 {
		if settings, err = s.repo.GetKPISettings(ctx, workspaceID); err != nil {
			return nil, err
		}
	}
	if detail {
		if records, err = s.gatherKPINoteRecords(ctx, workspaceID, memberID, from, to); err != nil {
			return nil, err
		}
	}

	manager := g.Can(access.PerformanceManage)
	out := make([]KPISheetResponse, 0, len(kpis))
	for _, k := range kpis {
		sheet := KPISheetResponse{
			MemberID: k.MemberID, MemberAlias: k.MemberAlias, MemberName: k.MemberName, MemberAvatar: k.MemberAvatar,
			Month: month, TotalKPI: k.TotalKPI, LiveTotalKPI: k.TotalKPI, Signatures: []KPISignature{},
		}
		controller, approver := kpiSignersOf(nodes, k.MemberID)
		sheet.Controller, sheet.Approver = people[controller], people[approver]
		stored, frozen := signed[k.MemberID]
		closing, touched := closings[k.MemberID]
		closed := touched && closing.final(from)
		if closed {
			sheet.ClosedAt, sheet.ClosedBy = &closing.closedAt, closing.closedBy
		}
		var groups []KPISheetGroup
		switch {
		case frozen:
			sheet.TotalKPI, sheet.Signatures = stored.snapshot.TotalKPI, stored.signatures
			groups = stored.snapshot.Groups
		case closed && !recompute:
			sheet.TotalKPI, groups = closing.snapshot.TotalKPI, closing.snapshot.Groups
		case settings != nil:
			groups = kpiGroupsFor(k, *settings, records[k.MemberID])
		}
		if touched && (manager || k.MemberID == callerID) {
			sheet.Adjusted = closing.adjustment(groups)
		}
		visible := manager || k.MemberID == callerID || controller == callerID || approver == callerID ||
			slices.ContainsFunc(sheet.Signatures, func(x KPISignature) bool { return x.UserID == callerID })
		if !visible {
			continue
		}
		if detail {
			sheet.Groups = groups
		}
		resolveKPISheet(&sheet, callerID, manager)
		out = append(out, sheet)
	}
	return out, nil
}

func (s *services) ListKPISheets(ctx context.Context, workspaceID, callerID, month string, detail bool) ([]KPISheetResponse, error) {
	g, err := s.checkWorkspaceAccess(ctx, workspaceID, callerID)
	if err != nil {
		return nil, err
	}
	return s.kpiSheets(ctx, workspaceID, callerID, g, "", month, detail)
}

func (s *services) GetKPISheet(ctx context.Context, workspaceID, callerID, memberID, month string) (*KPISheetResponse, error) {
	sheet, _, err := s.kpiSheet(ctx, workspaceID, callerID, memberID, month)
	return sheet, err
}

func (s *services) kpiSheet(ctx context.Context, workspaceID, callerID, memberID, month string) (*KPISheetResponse, access.Grant, error) {
	g, err := s.checkWorkspaceAccess(ctx, workspaceID, callerID)
	if err != nil {
		return nil, g, err
	}
	if _, err := pgutil.ParseUUID(memberID); err != nil {
		return nil, g, ErrNotFound
	}
	sheets, err := s.kpiSheets(ctx, workspaceID, callerID, g, memberID, month, true)
	if err != nil {
		return nil, g, err
	}
	if len(sheets) == 0 {
		return nil, g, ErrNotFound
	}
	return &sheets[0], g, nil
}

// KPISheetsForPDF is every sheet the caller may see, or one member's.
func (s *services) KPISheetsForPDF(ctx context.Context, workspaceID, callerID string, filter KPIFilter) ([]KPISheetResponse, error) {
	if filter.Adjusted {
		g, err := s.checkWorkspaceAccess(ctx, workspaceID, callerID)
		if err != nil {
			return nil, err
		}
		if !g.Can(access.PerformanceManage) {
			return nil, fmt.Errorf("%w: bạn không có quyền xuất phiếu KPI đã hiệu chỉnh", ErrForbidden)
		}
		filter.Adjusted = false
		sheets, err := s.KPISheetsForPDF(ctx, workspaceID, callerID, filter)
		return applyKPIAdjustments(sheets), err
	}
	if filter.MemberID != "" {
		sheet, err := s.GetKPISheet(ctx, workspaceID, callerID, filter.MemberID, filter.Month)
		if err != nil {
			return nil, err
		}
		return []KPISheetResponse{*sheet}, nil
	}
	g, err := s.checkWorkspaceAccess(ctx, workspaceID, callerID)
	if err != nil {
		return nil, err
	}
	sheets, err := s.kpiSheets(ctx, workspaceID, callerID, g, "", filter.Month, true)
	if err == nil && len(sheets) == 0 {
		return nil, ErrNotFound
	}
	return sheets, err
}

func (s *services) SignKPISheet(ctx context.Context, workspaceID, callerID, memberID, month, role string) (*KPISheetResponse, error) {
	if !slices.Contains(kpiSignRoles, role) {
		return nil, fmt.Errorf("%w: vai trò ký không hợp lệ", ErrInvalid)
	}
	from, _, err := resolveKPIPeriod(month)
	if err != nil {
		return nil, err
	}
	if from.After(time.Now()) {
		return nil, fmt.Errorf("%w: chưa thể ký phiếu KPI của tháng sau", ErrInvalid)
	}
	sheet, _, err := s.kpiSheet(ctx, workspaceID, callerID, memberID, month)
	if err != nil {
		return nil, err
	}
	if p := sheet.person(role); p == nil {
		return nil, fmt.Errorf("%w: chưa cấu hình %s trong sơ đồ tổ chức", ErrInvalid, kpiRoleTitle(role))
	} else if p.ID != callerID {
		return nil, fmt.Errorf("%w: bạn không phải %s của phiếu này", ErrForbidden, kpiRoleTitle(role))
	}
	snap := kpiSnapshot{TotalKPI: sheet.TotalKPI, Groups: sheet.Groups}
	err = s.repo.ExecTx(ctx, func(tx Repository) error {
		// The first signature freezes the figures; later ones keep them.
		if err := tx.CreateKPISheet(ctx, workspaceID, memberID, from, snap); err != nil {
			return err
		}
		id, sigs, err := tx.LockKPISheet(ctx, workspaceID, memberID, from)
		if err != nil {
			return err
		}
		sheet.Signatures = sigs
		if sheet.signature(role) != nil {
			return fmt.Errorf("%w: %s đã ký phiếu này", ErrConflict, kpiRoleTitle(role))
		}
		if next := nextKPIRole(sheet); next != role {
			if next == "" {
				return fmt.Errorf("%w: phiếu này đã được phê duyệt", ErrConflict)
			}
			return fmt.Errorf("%w: cần %s ký trước", ErrConflict, kpiRoleTitle(next))
		}
		return tx.InsertKPISignature(ctx, id, role, callerID)
	})
	if err != nil {
		return nil, err
	}
	out, err := s.kpiSheetChanged(ctx, workspaceID, callerID, memberID, month)
	if err != nil {
		return nil, err
	}
	if out.NextRole != "" {
		s.notifyKPISheet(ctx, NotificationTypeKPISheetToSign, workspaceID, callerID, out.person(out.NextRole).ID, out, "")
	} else if out.Status == "completed" {
		s.notifyKPISheet(ctx, NotificationTypeKPISheetCompleted, workspaceID, callerID, memberID, out, "")
	}
	return out, nil
}

func (s *services) UnsignKPISheet(ctx context.Context, workspaceID, callerID, memberID, month, role string) (*KPISheetResponse, error) {
	if !slices.Contains(kpiSignRoles, role) {
		return nil, fmt.Errorf("%w: vai trò ký không hợp lệ", ErrInvalid)
	}
	sheet, g, err := s.kpiSheet(ctx, workspaceID, callerID, memberID, month)
	if err != nil {
		return nil, err
	}
	from, _, err := resolveKPIPeriod(month)
	if err != nil {
		return nil, err
	}
	var removed KPISignature
	err = s.repo.ExecTx(ctx, func(tx Repository) error {
		id, sigs, err := tx.LockKPISheet(ctx, workspaceID, memberID, from)
		if err != nil {
			return err
		}
		sheet.Signatures = sigs
		sig := sheet.signature(role)
		if sig == nil {
			return fmt.Errorf("%w: %s chưa ký phiếu này", ErrConflict, kpiRoleTitle(role))
		}
		removed = *sig
		if last := lastKPIRole(sheet); last != role {
			return fmt.Errorf("%w: cần gỡ chữ ký của %s trước", ErrConflict, kpiRoleTitle(last))
		}
		resolveKPISheet(sheet, callerID, g.Can(access.PerformanceManage))
		if sheet.CanUnsign != role {
			return fmt.Errorf("%w: chỉ người đã ký, người kiểm soát, người phê duyệt hoặc người quản lý hiệu suất mới gỡ được chữ ký", ErrForbidden)
		}
		if len(sigs) == 1 {
			return tx.DeleteKPISheet(ctx, id)
		}
		return tx.DeleteKPISignature(ctx, id, role)
	})
	if err != nil {
		return nil, err
	}
	var caller string
	if members, err := s.repo.ListWorkspaceMembersForStatistics(ctx, workspaceID, callerID); err == nil && len(members) > 0 {
		caller = firstNonEmpty(members[0].MemberName, members[0].MemberAlias)
	}
	s.notifyKPISheet(ctx, NotificationTypeKPISheetReturned, workspaceID, callerID, removed.UserID, sheet, caller)
	out, err := s.kpiSheetChanged(ctx, workspaceID, callerID, memberID, month)
	if errors.Is(err, ErrNotFound) {
		// They saw the sheet only through the signature they just removed.
		sheet.Signatures = slices.DeleteFunc(sheet.Signatures, func(x KPISignature) bool { return x.Role == role })
		resolveKPISheet(sheet, callerID, false)
		return sheet, nil
	}
	return out, err
}

func (s *services) kpiSheetChanged(ctx context.Context, workspaceID, callerID, memberID, month string) (*KPISheetResponse, error) {
	s.broadcast(ctx, workspaceID, "kpi_sheet.updated", memberID, callerID, nil)
	return s.GetKPISheet(ctx, workspaceID, callerID, memberID, month)
}

// notifyKPISheet tells recipientID about a sheet. The signature is already saved, so a failure
// is only logged.
func (s *services) notifyKPISheet(ctx context.Context, typ, workspaceID, callerID, recipientID string, sheet *KPISheetResponse, caller string) {
	if s.publisher == nil || recipientID == "" || recipientID == callerID {
		return
	}
	alias, err := s.repo.GetWorkspaceAliasByID(ctx, workspaceID)
	if err == nil {
		err = s.publisher.PublishPerformanceNotification(ctx, PerformanceNotificationEvent{
			Type: typ, RecipientID: recipientID, WorkspaceID: workspaceID, WorkspaceAlias: alias, EntityID: sheet.MemberID,
			Params: map[string]string{"month": sheet.monthLabel(), "period": sheet.Month, "member": sheet.MemberName, "caller": caller},
		})
	}
	if err != nil {
		slog.Error("KPI sheet notification failed", "type", typ, "error", err)
	}
}

func kpiRoleTitle(role string) string {
	switch role {
	case KPIRoleController:
		return "người kiểm soát"
	case KPIRoleApprover:
		return "người phê duyệt"
	}
	return "người thực hiện"
}

// ---- documents ----

func (s KPISheetResponse) monthLabel() string {
	if len(s.Month) != 7 {
		return s.Month
	}
	return s.Month[5:] + "/" + s.Month[:4]
}

// signerName is who signed in a role, or else who is due to.
func (s KPISheetResponse) signerName(role string) string {
	if sig := s.signature(role); sig != nil {
		return sig.Name
	}
	if p := s.person(role); p != nil {
		return p.Name
	}
	return ""
}

// date of the document: the latest signature, or today while unsigned.
func (s KPISheetResponse) date() time.Time {
	d := time.Time{}
	for _, sig := range s.Signatures {
		if sig.SignedAt.After(d) {
			d = sig.SignedAt
		}
	}
	if d.IsZero() {
		d = time.Now()
	}
	return d.In(vntime.Location)
}

func kpiFilename(sheets []KPISheetResponse, memberID, lang string) string {
	kind := safeFilenamePart(i18n.T(lang, "Phieu-KPI"))
	month := sheets[0].Month[5:] + "-" + sheets[0].Month[:4]
	if memberID != "" {
		return kind + "_" + safeFilenamePart(sheets[0].MemberAlias) + "_" + month
	}
	return kind + "_" + month
}

func kpiPct(v float64) string {
	return strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64) + "%"
}

// kpiPDF draws the appraisal form, one sheet per page, laid out like the Excel form.
func (h *Handler) kpiPDF(ctx context.Context, workspaceID string, sheets []KPISheetResponse, wet bool) ([]byte, error) {
	d, _, err := h.pdf.Begin(ctx, workspaceID, docpdf.Margins{Top: 12, Right: 14, Bottom: 12, Left: 14, Landscape: true})
	if err != nil {
		return nil, err
	}
	t := func(vi string, args ...any) string { return i18n.T(docpdf.Lang(ctx), vi, args...) }
	lh := docpdf.LineH(12, 1.35)
	st := docpdf.AdminTable()
	st.Size, st.SubSize, st.HeadSize = 10.5, 9.5, 10.5
	cols := []docpdf.Col{
		{Head: t("STT"), W: 12, Align: "C"}, {Head: t("TIÊU CHÍ ĐÁNH GIÁ"), W: 56}, {Head: t("CÁCH THỰC HIỆN"), W: 60},
		{Head: t("MÔ TẢ THỰC TẾ"), W: 34}, {Head: t("HỆ SỐ (%)"), W: 20, Align: "C"}, {Head: t("KẾT QUẢ (%)"), W: 22, Align: "C"}, {Head: t("GHI CHÚ")},
	}
	for i := range sheets {
		k := &sheets[i]
		d.Start()
		d.Font("I", 10, docpdf.Black)
		d.Text(d.Left(), d.Width(), t(kpiFormCode), "R", docpdf.LineH(10, 1.3))
		d.Centered(t("BẢNG ĐÁNH GIÁ HIỆU QUẢ CÔNG VIỆC HÀNG THÁNG (KPI)"), "B", 15, docpdf.Black, docpdf.LineH(15, 1.4))
		d.Gap(3)
		half := d.Width() / 2
		info := func(labelA, a, labelB, b string) {
			y, end := d.P.GetY(), 0.0
			for j, v := range [][2]string{{labelA, a}, {labelB, b}} {
				x := d.Left() + float64(j)*half
				d.Font("", 12, docpdf.Black)
				d.P.SetXY(x, y)
				d.P.CellFormat(36, lh, v[0], "", 0, "L", false, 0, "")
				d.Font("B", 12, docpdf.Black)
				d.P.SetXY(x+36, y)
				if v[1] == "" {
					v[1] = docpdf.Blank
				}
				d.P.MultiCell(half-40, lh, v[1], "", "L", false)
				end = max(end, d.P.GetY())
			}
			d.P.SetXY(d.Left(), end)
		}
		info(t("KPI Tháng:"), k.monthLabel(), t("Người phê duyệt")+":", k.signerName(KPIRoleApprover))
		info(t("Người thực hiện")+":", k.MemberName, t("Người kiểm soát")+":", k.signerName(KPIRoleController))
		d.Runs(lh, 0,
			docpdf.Run{Text: t("Kết quả đánh giá:") + " ", Size: 12, Color: docpdf.Black},
			docpdf.Run{Text: t(kpiResultRule), Style: "I", Size: 12, Color: docpdf.Black})
		d.Gap(2)

		var rows [][]docpdf.Cell
		var weight float64
		bold := func(v string) docpdf.Cell { return docpdf.Cell{Text: v, Bold: true} }
		for _, g := range k.Groups {
			w, r := g.totals()
			weight += w
			rows = append(rows, []docpdf.Cell{bold(g.Code), bold(t(g.Label)), {}, {}, bold(kpiPct(w)), bold(kpiPct(r)), {}})
			for _, row := range g.Rows {
				notes := ""
				for j, n := range row.Notes {
					if j > 0 {
						notes += "\n"
					}
					notes += n
				}
				rows = append(rows, []docpdf.Cell{docpdf.C(strconv.Itoa(row.No)), docpdf.C(t(row.Label)), docpdf.C(t(row.How)), {}, docpdf.C(kpiPct(row.Weight)), docpdf.C(kpiPct(row.Result)), docpdf.C(notes)})
			}
		}
		rows = append(rows, []docpdf.Cell{{Text: t("TỔNG KPI"), Bold: true, Span: 4, Align: "R"}, bold(kpiPct(weight)), bold(kpiPct(k.TotalKPI)), {}})
		d.Table(cols, rows, st)

		drawKPISignatures(d, k, wet, t)
	}
	return d.Bytes()
}

// drawKPISignatures draws the date line and the three signature columns, low enough to keep a
// usual sheet on one landscape page.
func drawKPISignatures(d *docpdf.Doc, k *KPISheetResponse, wet bool, t func(string, ...any) string) {
	const dateH, titleH, hintH, stampH, nameH = 5.5, 5.5, 4.5, 15.0, 5.5
	d.Ensure(2 + dateH + titleH + hintH + stampH + nameH)
	d.Gap(2)
	colW := d.Width() / float64(len(kpiSignRoles))
	line := func(x, y, h float64, style string, pt float64, text string) {
		d.Font(style, pt, docpdf.Black)
		d.P.SetXY(x, y)
		d.P.CellFormat(colW, h, text, "", 0, "C", false, 0, "")
	}
	y := d.P.GetY()
	date := k.date()
	line(d.Left()+colW*2, y, dateH, "I", 11.5, t("Ngày %d Tháng %d Năm %d", date.Day(), int(date.Month()), date.Year()))
	y += dateH
	for i, role := range kpiSignRoles {
		x := d.Left() + float64(i)*colW
		line(x, y, titleH, "B", 12, t(kpiRoleLabels[role]))
		line(x, y+titleH, hintH, "I", 10, t(docpdf.HintSign))
		sig := k.signature(role)
		if sig == nil {
			continue
		}
		top := y + titleH + hintH
		if !wet {
			d.Stamp(x+colW/2, top+stampH/2, sig.Name, sig.SignedAt.Format("02/01/2006"), d.Brand)
		}
		line(x, top+stampH, nameH, "B", 12, sig.Name)
	}
}

// @Summary Export KPI sheets as a PDF
// @Description A4 landscape, one sheet per page. Without memberId: every sheet the caller may see.
// @Tags Performance
// @Produce application/pdf
// @Security BearerAuth
// @Param workspaceId path string true "Workspace ID"
// @Param month query string false "Month (YYYY-MM, defaults to current month)"
// @Param memberId query string false "One member only"
// @Param adjusted query bool false "Print the figures changed by hand; those sheets carry no signature. Needs performance.manage"
// @Param sign query string false "digital: stamp online signatures; wet: leave the boxes empty to sign by hand" Enums(digital, wet)
// @Success 200 {file} binary "KPI sheets (.pdf)"
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Failure 503 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/kpi/pdf [get]
func (h *Handler) ExportKPIPDF(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	filter := KPIFilter{Month: r.URL.Query().Get("month"), MemberID: r.URL.Query().Get("memberId"), Adjusted: r.URL.Query().Get("adjusted") == "true"}
	sheets, err := h.kpi.KPISheetsForPDF(r.Context(), r.PathValue("workspaceId"), callerID, filter)
	if err != nil {
		writeServiceError(w, err, "Không thể xuất phiếu KPI")
		return
	}
	data, err := h.kpiPDF(r.Context(), r.PathValue("workspaceId"), sheets, docpdf.ParseOptions(r).Wet)
	if err != nil {
		httpx.Error(w, docpdf.Status(err), fmt.Sprintf("Không thể xuất phiếu KPI: %s", err.Error()))
		return
	}
	docpdf.Write(w, kpiFilename(sheets, filter.MemberID, i18n.FromContext(r.Context()))+".pdf", data)
}

// @Summary List KPI sheets of a month and their signatures
// @Description The caller's own sheet, those they control or approve by the org chart, and everyone's with the performance.manage permission.
// @Tags Performance
// @Produce json
// @Security BearerAuth
// @Param workspaceId path string true "Workspace ID"
// @Param month query string false "Month (YYYY-MM, defaults to current month)"
// @Param detail query bool false "Include the criteria of every sheet"
// @Success 200 {array} KPISheetResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/kpi/sheets [get]
func (h *Handler) ListKPISheets(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	resp, err := h.kpi.ListKPISheets(r.Context(), r.PathValue("workspaceId"), callerID, r.URL.Query().Get("month"), r.URL.Query().Get("detail") == "true")
	if err != nil {
		writeServiceError(w, err, "Không thể lấy phiếu KPI")
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// @Summary Get one KPI sheet with its criteria
// @Tags Performance
// @Produce json
// @Security BearerAuth
// @Param workspaceId path string true "Workspace ID"
// @Param memberId path string true "Member ID"
// @Param month query string false "Month (YYYY-MM, defaults to current month)"
// @Success 200 {object} KPISheetResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/kpi/sheets/{memberId} [get]
func (h *Handler) GetKPISheet(w http.ResponseWriter, r *http.Request) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	resp, err := h.kpi.GetKPISheet(r.Context(), r.PathValue("workspaceId"), callerID, r.PathValue("memberId"), r.URL.Query().Get("month"))
	if err != nil {
		writeServiceError(w, err, "Không thể lấy phiếu KPI")
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// @Summary Sign a KPI sheet
// @Description Signing order: performer (the member), controller, approver. The first signature freezes the sheet's figures.
// @Tags Performance
// @Produce json
// @Security BearerAuth
// @Param workspaceId path string true "Workspace ID"
// @Param memberId path string true "Member ID"
// @Param role path string true "Signature role" Enums(performer, controller, approver)
// @Param month query string true "Month (YYYY-MM)"
// @Success 200 {object} KPISheetResponse
// @Failure 400 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 409 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/kpi/sheets/{memberId}/signatures/{role} [post]
func (h *Handler) SignKPISheet(w http.ResponseWriter, r *http.Request) {
	h.changeKPISignature(w, r, h.kpi.SignKPISheet, "Không thể ký phiếu KPI")
}

// @Summary Remove a KPI sheet signature
// @Description Signatures come off in reverse order. Allowed for the signer, the sheet's controller and approver, and members with performance.manage. Removing the last one unfreezes the sheet.
// @Tags Performance
// @Produce json
// @Security BearerAuth
// @Param workspaceId path string true "Workspace ID"
// @Param memberId path string true "Member ID"
// @Param role path string true "Signature role" Enums(performer, controller, approver)
// @Param month query string true "Month (YYYY-MM)"
// @Success 200 {object} KPISheetResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 409 {object} httpx.ErrorResponse
// @Router /v1/workspaces/{workspaceId}/kpi/sheets/{memberId}/signatures/{role} [delete]
func (h *Handler) UnsignKPISheet(w http.ResponseWriter, r *http.Request) {
	h.changeKPISignature(w, r, h.kpi.UnsignKPISheet, "Không thể gỡ chữ ký phiếu KPI")
}

func (h *Handler) changeKPISignature(w http.ResponseWriter, r *http.Request, change func(ctx context.Context, workspaceID, callerID, memberID, month, role string) (*KPISheetResponse, error), failed string) {
	callerID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	month := r.URL.Query().Get("month")
	if month == "" {
		httpx.Error(w, http.StatusBadRequest, "month là bắt buộc (YYYY-MM)")
		return
	}
	resp, err := change(r.Context(), r.PathValue("workspaceId"), callerID, r.PathValue("memberId"), month, r.PathValue("role"))
	if err != nil {
		writeServiceError(w, err, failed)
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}
