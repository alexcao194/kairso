package payroll

import "time"

// PayrollSettingsResponse are the payroll parameters in force in a month.
type PayrollSettingsResponse struct {
	// StandardHours is the full month of work the salary pays for ("công chuẩn").
	StandardHours float64 `json:"standardHours"`
	// StandardKPI is the KPI that pays 100%.
	StandardKPI float64 `json:"standardKpi"`
	TaxPercent  float64 `json:"taxPercent"`
	// FromMonth is the month (YYYY-MM) these values were set for; empty = the defaults.
	FromMonth string `json:"fromMonth"`
}

type PayrollUpdateSettingsRequest struct {
	// Month is the first month (YYYY-MM) the values apply to.
	Month         string  `json:"month"`
	StandardHours float64 `json:"standardHours"`
	StandardKPI   float64 `json:"standardKpi"`
	TaxPercent    float64 `json:"taxPercent"`
}

// PayrollRowResponse is one member's pay of a month. Money is in đồng and null without a salary.
type PayrollRowResponse struct {
	MemberID     string `json:"memberId"`
	MemberName   string `json:"memberName"`
	MemberAlias  string `json:"memberAlias"`
	MemberAvatar string `json:"memberAvatar,omitempty"`
	// Hours present within the approved work schedule.
	Hours float64 `json:"hours"`
	// Days worked, for the workbook.
	Days   int    `json:"-"`
	Salary *int64 `json:"salary"`
	// SalaryFrom is the month (YYYY-MM) the salary has applied since.
	SalaryFrom string `json:"salaryFrom"`
	// KPI is the figure used for pay: the adjusted one when there is one.
	KPI         float64 `json:"kpi"`
	RealKPI     float64 `json:"realKpi"`
	KPIAdjusted bool    `json:"kpiAdjusted"`
	// KPIClosed: the month's KPI is stored and no longer follows the live data.
	KPIClosed bool                 `json:"kpiClosed"`
	HourlyPay *int64               `json:"hourlyPay"`
	Gross     *int64               `json:"gross"`
	Net       *int64               `json:"net"`
	Bank      *BankAccountResponse `json:"bank"`
	Note      string               `json:"note"`
}

type PayrollTotalsResponse struct {
	Members     int     `json:"members"`
	WithSalary  int     `json:"withSalary"`
	WithoutBank int     `json:"withoutBank"`
	Hours       float64 `json:"hours"`
	HourlyPay   int64   `json:"hourlyPay"`
	Gross       int64   `json:"gross"`
	Tax         int64   `json:"tax"`
	Net         int64   `json:"net"`
}

type PayrollMonthResponse struct {
	// Month is YYYY-MM.
	Month    string                  `json:"month"`
	Settings PayrollSettingsResponse `json:"settings"`
	Rows     []PayrollRowResponse    `json:"rows"`
	Totals   PayrollTotalsResponse   `json:"totals"`
}

// MyPayResponse is the caller's own pay.
type MyPayResponse struct {
	Month    string                  `json:"month"`
	Settings PayrollSettingsResponse `json:"settings"`
	Pay      PayrollRowResponse      `json:"pay"`
}

type SalaryResponse struct {
	// FromMonth is YYYY-MM.
	FromMonth string    `json:"fromMonth"`
	Amount    int64     `json:"amount"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type SetSalaryRequest struct {
	// FromMonth is the first month (YYYY-MM) the salary applies to.
	FromMonth string `json:"fromMonth"`
	// Amount is the monthly salary in đồng.
	Amount int64 `json:"amount"`
}

type SetNoteRequest struct {
	Month string `json:"month"`
	Note  string `json:"note"`
}

type BankAccountResponse struct {
	ID            string `json:"id"`
	BankName      string `json:"bankName"`
	AccountNumber string `json:"accountNumber"`
	AccountHolder string `json:"accountHolder"`
	Branch        string `json:"branch"`
	IsPrimary     bool   `json:"isPrimary"`
	// QRURL is the bank's QR picture; empty when there is none.
	QRURL string `json:"qrUrl"`
}

type SaveBankAccountRequest struct {
	BankName      string `json:"bankName"`
	AccountNumber string `json:"accountNumber"`
	AccountHolder string `json:"accountHolder"`
	Branch        string `json:"branch,omitempty"`
	// IsPrimary makes it the account salaries go to. The first account always is.
	IsPrimary bool `json:"isPrimary"`
	// QRURL is a picture uploaded with kind bank_qr; empty removes it, absent leaves it as it is.
	QRURL *string `json:"qrUrl,omitempty"`
}
