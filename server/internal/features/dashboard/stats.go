package dashboard

import (
	"math"
	"slices"
	"time"

	"github.com/alexcao194/kairso/internal/database"
	"github.com/alexcao194/kairso/pkg/pgutil"
	"github.com/alexcao194/kairso/pkg/vntime"
)

// task is what the figures need of one task.
type task struct {
	id, projectID, moduleID string
	seq                     int
	title, status           string
	priority                int
	created                 time.Time
	due, completed          time.Time // zero = none
	hours                   float64
	returned                bool
	workers, faults         []string
}

func newTask(r database.ListDashboardTasksRow) task {
	t := task{
		id: pgutil.UUIDToString(r.ID), projectID: pgutil.UUIDToString(r.ProjectID), seq: int(r.SequenceNo), title: r.Title,
		status: string(r.Status), priority: int(r.Priority), created: r.CreatedAt.Time, hours: float64(r.Estimation), returned: r.ReturnCount > 0,
	}
	if r.ModuleID.Valid {
		t.moduleID = pgutil.UUIDToString(r.ModuleID)
	}
	if r.EndDate.Valid {
		t.due = r.EndDate.Time
	}
	// A task that went back to work is not finished, whatever its first completion says.
	if r.FirstCompletedAt.Valid && (t.status == "review" || t.status == "done") {
		t.completed = r.FirstCompletedAt.Time
	}
	for _, id := range r.Workers {
		t.workers = append(t.workers, pgutil.UUIDToString(id))
	}
	for _, id := range r.Faults {
		t.faults = append(t.faults, pgutil.UUIDToString(id))
	}
	return t
}

func (t task) finished() bool { return t.status == "review" || t.status == "done" }

func (t task) late() bool {
	return !t.completed.IsZero() && !t.due.IsZero() && t.completed.After(t.due)
}

// openAt: created by then and not finished yet. A finished task without a completion time
// (imported) is never open.
func (t task) openAt(at time.Time) bool {
	if t.status == "canceled" || t.created.After(at) {
		return false
	}
	if t.finished() {
		return !t.completed.IsZero() && t.completed.After(at)
	}
	return true
}

func (t task) overdueAt(at time.Time) bool {
	return !t.due.IsZero() && t.due.Before(at) && t.openAt(at)
}

// span is a month [from, to) seen from asOf: its end, or now while it runs.
type span struct{ from, to, asOf time.Time }

func monthSpan(from, now time.Time) span {
	s := span{from: from, to: from.AddDate(0, 1, 0)}
	s.asOf = s.to
	if now.Before(s.asOf) {
		s.asOf = now
	}
	return s
}

func (s span) has(t time.Time) bool { return !t.IsZero() && !t.Before(s.from) && t.Before(s.to) }

func round1(v float64) float64 { return math.Round(v*10) / 10 }

// tally adds up tasks of a month.
type tally struct {
	DashboardNumbers
	cycleDays float64
	cycles    int
}

// add counts t; share is the part of its hours to count (a member's share of a joint task).
func (n *tally) add(t task, s span, share float64) {
	if t.status == "canceled" {
		return
	}
	if s.has(t.created) {
		n.Created++
	}
	if s.has(t.due) {
		n.Planned++
		n.PlannedHours += t.hours * share
		if t.finished() {
			n.PlannedDone++
		}
		if len(t.faults) > 0 {
			n.Bugs++
		}
	}
	if s.has(t.completed) {
		n.Completed++
		n.DoneHours += t.hours * share
		switch {
		case t.late():
			n.Late++
		case !t.due.IsZero():
			n.OnTime++
		}
		if t.returned {
			n.Rework++
		}
		if d := t.completed.Sub(t.created); d >= 0 {
			n.cycleDays += d.Hours() / 24
			n.cycles++
		}
	}
	if t.openAt(s.asOf) {
		n.Open++
	}
	if t.overdueAt(s.asOf) {
		n.Overdue++
	}
}

func (n *tally) numbers() DashboardNumbers {
	out := n.DashboardNumbers
	out.PlannedHours, out.DoneHours = round1(out.PlannedHours), round1(out.DoneHours)
	if n.cycles > 0 {
		out.AvgCycleDays = round1(n.cycleDays / float64(n.cycles))
	}
	return out
}

func numbersOf(tasks []task, s span) DashboardNumbers {
	var n tally
	for _, t := range tasks {
		n.add(t, s, 1)
	}
	return n.numbers()
}

func daysOf(tasks []task, s span) []DashboardDay {
	index := map[string]int{}
	var out []DashboardDay
	for d := s.from; d.Before(s.to); d = d.AddDate(0, 0, 1) {
		day := DashboardDay{Date: d.Format(time.DateOnly)}
		if !d.After(s.asOf) && d.Before(s.to) {
			end, open := d.AddDate(0, 0, 1), 0
			if end.After(s.asOf) {
				end = s.asOf
			}
			for _, t := range tasks {
				if t.openAt(end) {
					open++
				}
			}
			day.Open = &open
		}
		index[day.Date] = len(out)
		out = append(out, day)
	}
	at := func(t time.Time) *DashboardDay {
		if !s.has(t) {
			return nil
		}
		return &out[index[t.In(vntime.Location).Format(time.DateOnly)]]
	}
	for _, t := range tasks {
		if t.status == "canceled" {
			continue
		}
		if d := at(t.created); d != nil {
			d.Created++
		}
		if d := at(t.completed); d != nil {
			d.Completed++
		}
		if d := at(t.due); d != nil {
			d.Due++
		}
	}
	return out
}

// mixOf splits the month's work, tasks open at its end and those completed in it, by today's
// status and by priority.
func mixOf(tasks []task, s span) (st DashboardStatusCounts, pr DashboardPriorityCounts) {
	for _, t := range tasks {
		if !t.openAt(s.asOf) && !(s.has(t.completed) && t.status != "canceled") {
			continue
		}
		switch t.status {
		case "backlog":
			st.Backlog++
		case "todo":
			st.Todo++
		case "in_progress":
			st.InProgress++
		case "review":
			st.Review++
		case "done":
			st.Done++
		}
		switch t.priority {
		case 1:
			pr.Priority1++
		case 2:
			pr.Priority2++
		case 3:
			pr.Priority3++
		case 4:
			pr.Priority4++
		}
	}
	return st, pr
}

func groupsOf(tasks []task, s span, key func(task) string) map[string]DashboardGroup {
	by := map[string]*tally{}
	for _, t := range tasks {
		k := key(t)
		if by[k] == nil {
			by[k] = &tally{}
		}
		by[k].add(t, s, 1)
	}
	out := make(map[string]DashboardGroup, len(by))
	for k, v := range by {
		n := v.numbers()
		out[k] = DashboardGroup{Planned: n.Planned, PlannedDone: n.PlannedDone, Completed: n.Completed, Late: n.Late, Overdue: n.Overdue, Open: n.Open, DoneHours: n.DoneHours}
	}
	return out
}

// memberNumbers counts each member's tasks; a joint task counts for each of its workers, its
// hours split between them.
func memberNumbers(tasks []task, s span) map[string]DashboardNumbers {
	by := map[string]*tally{}
	get := func(id string) *tally {
		if by[id] == nil {
			by[id] = &tally{}
		}
		return by[id]
	}
	for _, t := range tasks {
		plain := t
		plain.faults = nil
		for _, w := range t.workers {
			get(w).add(plain, s, 1/float64(len(t.workers)))
		}
		if s.has(t.due) && t.status != "canceled" {
			for _, f := range t.faults {
				get(f).Bugs++
			}
		}
	}
	out := make(map[string]DashboardNumbers, len(by))
	for id, n := range by {
		out[id] = n.numbers()
	}
	return out
}

const briefLimit = 8

func briefs(tasks []task, names map[string]string, keep func(task) bool) []DashboardTaskBrief {
	picked := slices.DeleteFunc(slices.Clone(tasks), func(t task) bool { return !keep(t) })
	slices.SortFunc(picked, func(a, b task) int {
		if c := a.due.Compare(b.due); c != 0 {
			return c
		}
		return b.priority - a.priority
	})
	out := []DashboardTaskBrief{}
	for _, t := range picked[:min(len(picked), briefLimit)] {
		workers := t.workers
		if workers == nil {
			workers = []string{}
		}
		out = append(out, DashboardTaskBrief{
			ID: t.id, ProjectID: t.projectID, ProjectName: names[t.projectID], SequenceNo: t.seq, Title: t.title,
			Priority: t.priority, Status: t.status, EndDate: t.due, WorkerIDs: workers,
		})
	}
	return out
}
