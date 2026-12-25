package dashboard

import "time"

// Filter picks what the dashboard covers.
type Filter struct {
	Month     string `schema:"month"`
	Scope     string `schema:"scope"`
	ProjectID string `schema:"projectId"`
	ModuleID  string `schema:"moduleId"`
}

// DashboardNumbers are the figures of one month.
type DashboardNumbers struct {
	// Created tasks in the month.
	Created int `json:"created"`
	// Planned tasks are due in the month; PlannedDone of them are finished.
	Planned     int `json:"planned"`
	PlannedDone int `json:"plannedDone"`
	// Completed tasks first reached review or done in the month. Those with a due date are
	// either onTime or late.
	Completed int `json:"completed"`
	OnTime    int `json:"onTime"`
	Late      int `json:"late"`
	// Open and overdue are counted at the end of the month, or now for the current month.
	Open    int `json:"open"`
	Overdue int `json:"overdue"`
	// Rework: completed tasks that were sent back at least once.
	Rework int `json:"rework"`
	// Bugs: tasks due in the month with a person at fault.
	Bugs         int     `json:"bugs"`
	PlannedHours float64 `json:"plannedHours"`
	DoneHours    float64 `json:"doneHours"`
	// AvgCycleDays is the mean time from creation to completion.
	AvgCycleDays float64 `json:"avgCycleDays"`
	// Attendance is null for a project.
	Attendance *DashboardAttendance `json:"attendance"`
	// AvgKPI is the mean real KPI; null when it is not stored or the caller may not see it.
	AvgKPI   *float64 `json:"avgKpi"`
	Meetings int      `json:"meetings"`
}

type DashboardAttendance struct {
	RegisteredHours float64 `json:"registeredHours"`
	Hours           float64 `json:"hours"`
	LateDays        int     `json:"lateDays"`
	EarlyLeaveDays  int     `json:"earlyLeaveDays"`
}

// DashboardDay is one day of the month; days still to come have no open count.
type DashboardDay struct {
	// Date is YYYY-MM-DD.
	Date      string `json:"date"`
	Created   int    `json:"created"`
	Completed int    `json:"completed"`
	Due       int    `json:"due"`
	Open      *int   `json:"open"`
}

type DashboardMonthPoint struct {
	Month     string   `json:"month"`
	Created   int      `json:"created"`
	Completed int      `json:"completed"`
	OnTime    int      `json:"onTime"`
	Late      int      `json:"late"`
	DoneHours float64  `json:"doneHours"`
	Hours     *float64 `json:"hours"`
	AvgKPI    *float64 `json:"avgKpi"`
}

type DashboardStatusCounts struct {
	Backlog    int `json:"backlog"`
	Todo       int `json:"todo"`
	InProgress int `json:"inProgress"`
	Review     int `json:"review"`
	Done       int `json:"done"`
}

type DashboardPriorityCounts struct {
	Priority1 int `json:"priority1"`
	Priority2 int `json:"priority2"`
	Priority3 int `json:"priority3"`
	Priority4 int `json:"priority4"`
}

// DashboardGroup is a project (workspace dashboard) or a module (project dashboard) in the month.
type DashboardGroup struct {
	// ID is empty for tasks without a module.
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Planned     int     `json:"planned"`
	PlannedDone int     `json:"plannedDone"`
	Completed   int     `json:"completed"`
	Late        int     `json:"late"`
	Overdue     int     `json:"overdue"`
	Open        int     `json:"open"`
	DoneHours   float64 `json:"doneHours"`
	// Total and Done count every task there ever was.
	Total int `json:"total"`
	Done  int `json:"done"`
}

type DashboardMember struct {
	ID           string               `json:"id"`
	Name         string               `json:"name"`
	Avatar       string               `json:"avatar,omitempty"`
	Planned      int                  `json:"planned"`
	PlannedDone  int                  `json:"plannedDone"`
	Completed    int                  `json:"completed"`
	OnTime       int                  `json:"onTime"`
	Late         int                  `json:"late"`
	Overdue      int                  `json:"overdue"`
	Open         int                  `json:"open"`
	Rework       int                  `json:"rework"`
	Bugs         int                  `json:"bugs"`
	PlannedHours float64              `json:"plannedHours"`
	DoneHours    float64              `json:"doneHours"`
	Attendance   *DashboardAttendance `json:"attendance"`
	KPI          *float64             `json:"kpi"`
}

type DashboardTaskBrief struct {
	ID          string    `json:"id"`
	ProjectID   string    `json:"projectId"`
	ProjectName string    `json:"projectName"`
	SequenceNo  int       `json:"sequenceNo"`
	Title       string    `json:"title"`
	Priority    int       `json:"priority"`
	Status      string    `json:"status"`
	EndDate     time.Time `json:"endDate"`
	WorkerIDs   []string  `json:"workerIds"`
}

type DashboardFeedback struct {
	Received int `json:"received"`
	Resolved int `json:"resolved"`
	Open     int `json:"open"`
}

type DashboardResponse struct {
	// Month is YYYY-MM.
	Month string `json:"month"`
	// Scope: all (the workspace, or the whole project) or mine (the caller's own tasks).
	Scope string `json:"scope" enums:"all,mine"`
	// CanViewAll: the caller may ask for the scope "all".
	CanViewAll bool `json:"canViewAll"`
	// AsOf is when open and overdue tasks were counted.
	AsOf     time.Time               `json:"asOf"`
	Current  DashboardNumbers        `json:"current"`
	Previous DashboardNumbers        `json:"previous"`
	Days     []DashboardDay          `json:"days"`
	Trend    []DashboardMonthPoint   `json:"trend"`
	Status   DashboardStatusCounts   `json:"status"`
	Priority DashboardPriorityCounts `json:"priority"`
	// Groups are projects, or a project's modules.
	Groups []DashboardGroup `json:"groups"`
	// Members is empty when the caller may not see others' figures.
	Members []DashboardMember `json:"members"`
	// Overdue lists the tasks longest past due; Upcoming those due in the next 7 days.
	Overdue  []DashboardTaskBrief `json:"overdue"`
	Upcoming []DashboardTaskBrief `json:"upcoming"`
	// Feedback is customers' feedback; null for the scope "mine".
	Feedback *DashboardFeedback `json:"feedback"`
}
