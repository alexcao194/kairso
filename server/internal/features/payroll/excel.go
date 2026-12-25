package payroll

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/alexcao194/kairso/internal/features/docexport"
	"github.com/alexcao194/kairso/internal/i18n"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/xuri/excelize/v2"
)

// Export is the payroll workbook for the given members (none = everyone). Needs payroll.manage.
func (s *Service) Export(ctx context.Context, workspaceID, callerID, month string, memberIDs []string) (string, []byte, error) {
	ws, _, err := s.manager(ctx, workspaceID, callerID)
	if err != nil {
		return "", nil, err
	}
	m, err := s.month(ctx, ws, pgtype.UUID{}, month)
	if err != nil {
		return "", nil, err
	}
	if len(memberIDs) > 0 {
		m.Rows = slices.DeleteFunc(m.Rows, func(r PayrollRowResponse) bool { return !slices.Contains(memberIDs, r.MemberID) })
	}
	if len(m.Rows) == 0 {
		return "", nil, ErrNotFound
	}
	lang := i18n.FromContext(ctx)
	data, err := workbook(m, lang)
	return docexport.SafeFilename(i18n.T(lang, "Luong_CTV_thang")+"_"+m.Month[5:]+"_"+m.Month[:4]) + ".xlsx", data, err
}

// workbook follows the company's payroll template, plus the days worked, with the same formulas, so
// a figure changed in Excel still flows through. The titles are in lang.
func workbook(m *PayrollMonthResponse, lang string) ([]byte, error) {
	t := func(vi string) string { return i18n.T(lang, vi) }
	sheetName := docexport.SafeSheetName(t("Bảng lương CTV"))
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	if err := f.SetSheetName("Sheet1", sheetName); err != nil {
		return nil, err
	}

	money, hours := "#,##0[$ ₫]", "#,##0.00"
	font := func(bold bool) *excelize.Font {
		return &excelize.Font{Family: "Arial", Size: 10, Bold: bold, Color: "000000"}
	}
	fill := func(c string) excelize.Fill {
		return excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{c}}
	}
	var border []excelize.Border
	for _, side := range []string{"left", "top", "right", "bottom"} {
		border = append(border, excelize.Border{Type: side, Color: "000000", Style: 1})
	}
	var styleErr error
	style := func(st excelize.Style) int {
		id, err := f.NewStyle(&st)
		if err != nil && styleErr == nil {
			styleErr = err
		}
		return id
	}
	center := &excelize.Alignment{Horizontal: "center"}
	head := style(excelize.Style{Font: font(true), Fill: fill("93C47D"), Alignment: center})
	headNet := style(excelize.Style{Font: font(true), Fill: fill("FF9900"), Alignment: center})
	plain := style(excelize.Style{Font: font(false), Border: border})
	text := style(excelize.Style{Font: font(false), Border: border, Alignment: &excelize.Alignment{Horizontal: "left"}, NumFmt: 49})
	note := style(excelize.Style{Font: font(false), Border: border, Alignment: &excelize.Alignment{WrapText: true}})
	hoursSt := style(excelize.Style{Font: font(false), Border: border, CustomNumFmt: &hours})
	moneySt := style(excelize.Style{Font: font(false), Border: border, CustomNumFmt: &money})
	netSt := style(excelize.Style{Font: font(true), Fill: fill("FCE5CD"), Border: border, CustomNumFmt: &money})
	if styleErr != nil {
		return nil, styleErr
	}

	cols := []struct {
		title string
		width float64
		style int
	}{
		{"Nội dung", 33.5, plain}, {"Giờ làm", 25.17, plain}, {"Số ngày đi làm", 18, plain}, {"Công chuẩn", 25.17, hoursSt}, {"Mức lương", 25.17, moneySt},
		{"Lương theo giờ làm", 25.17, moneySt}, {"KPI", 25.17, plain}, {"Lương trước thuế", 30.33, moneySt}, {"Thực nhận", 25.17, netSt},
		{"Ngân hàng", 23.5, text}, {"STK", 26.67, text}, {"Chủ TK", 21.67, text}, {"Ghi chú", 34.83, note},
	}
	num := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	last := len(m.Rows) + 1
	for i, c := range cols {
		col, _ := excelize.ColumnNumberToName(i + 1)
		h := head
		if col == "I" {
			h = headNet
		}
		if err := f.SetColWidth(sheetName, col, col, c.width); err != nil {
			return nil, err
		}
		if err := f.SetCellValue(sheetName, col+"1", t(c.title)); err != nil {
			return nil, err
		}
		_ = f.SetCellStyle(sheetName, col+"1", col+"1", h)
		_ = f.SetCellStyle(sheetName, col+"2", col+strconv.Itoa(last), c.style)
	}
	for i, r := range m.Rows {
		n := strconv.Itoa(i + 2)
		set := map[string]any{"A": r.MemberName, "B": r.Hours, "C": r.Days, "D": m.Settings.StandardHours, "G": r.KPI, "M": r.Note}
		// The results next to the formulas are for viewers that do not calculate.
		set["F"], set["H"], set["I"] = 0, 0, 0
		if r.Salary != nil {
			set["E"], set["F"], set["H"], set["I"] = *r.Salary, *r.HourlyPay, *r.Gross, *r.Net
		}
		if r.Bank != nil {
			// Text: a number would lose leading zeros and digits past the 15th.
			set["J"], set["K"], set["L"] = r.Bank.BankName, r.Bank.AccountNumber, r.Bank.AccountHolder
		}
		for col, v := range set {
			if err := f.SetCellValue(sheetName, col+n, v); err != nil {
				return nil, err
			}
		}
		for col, formula := range map[string]string{
			"F": fmt.Sprintf("B%s * (E%s / D%s)", n, n, n),
			"H": fmt.Sprintf("F%s * (G%s/%s)", n, n, num(m.Settings.StandardKPI)),
			"I": fmt.Sprintf("H%s * %s", n, num(round2(100-m.Settings.TaxPercent)/100)),
		} {
			if err := f.SetCellFormula(sheetName, col+n, formula); err != nil {
				return nil, err
			}
		}
	}
	for n := 1; n <= last; n++ {
		_ = f.SetRowHeight(sheetName, n, 15.75)
	}
	if err := f.SetPanes(sheetName, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"}); err != nil {
		return nil, err
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return numericResults(buf.Bytes())
}

// numericResults marks the stored results of formulas as numbers. excelize writes them as text,
// which phones, previews and Excel's Protected View (no recalculation there) show unformatted.
func numericResults(xlsx []byte) ([]byte, error) {
	in, err := zip.NewReader(bytes.NewReader(xlsx), int64(len(xlsx)))
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	for _, file := range in.File {
		r, err := file.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(r)
		_ = r.Close()
		if err != nil {
			return nil, err
		}
		if strings.HasPrefix(file.Name, "xl/worksheets/") {
			data = bytes.ReplaceAll(data, []byte(` t="str"`), nil) // only formula cells have it
		}
		dst, err := w.Create(file.Name)
		if err != nil {
			return nil, err
		}
		if _, err := dst.Write(data); err != nil {
			return nil, err
		}
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
