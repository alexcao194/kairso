package dashboard

import (
	"testing"
	"time"

	"github.com/alexcao194/kairso/pkg/vntime"
)

func at(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, vntime.Location)
	if err != nil {
		panic(err)
	}
	return t
}

func TestMonthFigures(t *testing.T) {
	now := at("2026-12-15 12:00")
	tasks := []task{
		{id: "ontime", status: "done", created: at("2026-12-01 08:00"), due: at("2026-12-10 23:59"), completed: at("2026-12-05 08:00"), hours: 8, workers: []string{"a", "b"}, priority: 1},
		{id: "late", status: "review", created: at("2026-11-20 08:00"), due: at("2026-12-02 23:59"), completed: at("2026-12-06 08:00"), hours: 4, returned: true, workers: []string{"a"}, faults: []string{"b"}, priority: 2},
		{id: "overdue", status: "in_progress", created: at("2026-11-01 08:00"), due: at("2026-12-14 23:59"), hours: 2, workers: []string{"b"}, priority: 4},
		{id: "future", status: "todo", created: at("2026-12-15 08:00"), due: at("2026-12-20 23:59"), hours: 1, workers: []string{"a"}, priority: 3},
		// Completed at 23:30 on the last day in Vietnam: still November.
		{id: "november", status: "done", created: at("2026-11-29 08:00"), due: at("2026-11-30 23:59"), completed: at("2026-11-30 23:30"), hours: 3, workers: []string{"a"}},
		{id: "canceled", status: "canceled", created: at("2026-12-01 08:00"), due: at("2026-12-03 23:59"), hours: 9, workers: []string{"a"}},
	}
	dec := monthSpan(at("2026-12-01 00:00"), now)
	n := numbersOf(tasks, dec)
	want := DashboardNumbers{Created: 2, Planned: 4, PlannedDone: 2, Completed: 2, OnTime: 1, Late: 1, Open: 2, Overdue: 1, Rework: 1, Bugs: 1, PlannedHours: 15, DoneHours: 12, AvgCycleDays: 10}
	if n != want {
		t.Fatalf("december\n got %+v\nwant %+v", n, want)
	}
	// At the end of November the tasks finished in December were still open.
	if n := numbersOf(tasks, monthSpan(at("2026-11-01 00:00"), now)); n.Completed != 1 || n.OnTime != 1 || n.Open != 2 || n.Overdue != 0 {
		t.Fatalf("november %+v", n)
	}

	m := memberNumbers(tasks, dec)
	if m["a"].DoneHours != 8 || m["a"].Completed != 2 || m["b"].DoneHours != 4 || m["b"].Bugs != 1 || m["a"].Bugs != 0 || m["b"].Overdue != 1 {
		t.Fatalf("members %+v", m)
	}

	days := daysOf(tasks, dec)
	if len(days) != 31 || days[4].Completed != 1 || days[0].Created != 1 || days[14].Open == nil || *days[14].Open != 2 || days[15].Open != nil || days[19].Due != 1 {
		t.Fatalf("days %+v", days)
	}
	st, pr := mixOf(tasks, dec)
	if st != (DashboardStatusCounts{Todo: 1, InProgress: 1, Review: 1, Done: 1}) || pr != (DashboardPriorityCounts{1, 1, 1, 1}) {
		t.Fatalf("mix %+v %+v", st, pr)
	}
}
