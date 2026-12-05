package jira

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/alexcao194/kairso/internal/database"
	"github.com/alexcao194/kairso/internal/features/task"
	"github.com/alexcao194/kairso/pkg/vntime"
	"github.com/jackc/pgx/v5/pgtype"
)

// exportTimeLayout is Jira's default date format ("dd/MMM/yy h:mm a"), which its CSV importer
// expects unless told otherwise.
const exportTimeLayout = "02/Jan/06 3:04 PM"

var exportStatus = map[database.TaskStatus]string{
	database.TaskStatusBacklog:    "Backlog",
	database.TaskStatusTodo:       "To Do",
	database.TaskStatusInProgress: "In Progress",
	database.TaskStatusReview:     "In Review",
	database.TaskStatusDone:       "Done",
	database.TaskStatusCanceled:   "Canceled",
}

var exportPriority = map[int32]string{4: "Highest", 3: "High", 2: "Medium", 1: "Low"}

// Export is a project as a CSV for Jira's importer (System → External system import → CSV, or
// a project's Import issues). Modules become epics, tasks their children, sub-tasks keep their
// parent; comments and attachments use the columns Jira's importer reads.
type Export struct {
	FileName string
	Data     []byte
}

func exportTime(t pgtype.Timestamptz) string {
	if !t.Valid {
		return ""
	}
	return t.Time.In(vntime.Location).Format(exportTimeLayout)
}

// personCell names a person for Jira's user mapping, which matches emails best.
func personCell(name, email string) string {
	if email != "" {
		return email
	}
	return name
}

func (s *Service) Export(ctx context.Context, workspaceID, projectID, callerID string) (*Export, error) {
	a, err := s.access(ctx, workspaceID, projectID, callerID)
	if err != nil {
		return nil, err
	}
	pid := a.project.ID
	tasks, err := s.repo.ExportTasks(ctx, pid)
	if err != nil {
		return nil, err
	}
	modules, err := s.repo.ExportModules(ctx, pid)
	if err != nil {
		return nil, err
	}
	sprints, err := s.repo.ExportSprints(ctx, pid)
	if err != nil {
		return nil, err
	}
	workers, err := s.repo.ExportWorkers(ctx, pid)
	if err != nil {
		return nil, err
	}
	labels, err := s.repo.ExportLabels(ctx, pid)
	if err != nil {
		return nil, err
	}
	comments, err := s.repo.ExportComments(ctx, pid)
	if err != nil {
		return nil, err
	}
	attachments, err := s.repo.ExportAttachments(ctx, pid)
	if err != nil {
		return nil, err
	}

	prefix := task.CodePrefix(a.project.Name)
	key := func(seq int32) string { return fmt.Sprintf("%s-%d", prefix, seq) }
	byTask := func(id pgtype.UUID) [16]byte { return id.Bytes }

	assignee := map[[16]byte]database.ListJiraExportWorkersRow{}
	for _, w := range workers {
		if _, ok := assignee[byTask(w.TaskID)]; !ok { // Jira has one assignee: the heaviest worker
			assignee[byTask(w.TaskID)] = w
		}
	}
	taskLabels := map[[16]byte][]string{}
	for _, l := range labels {
		// Jira labels cannot contain spaces.
		taskLabels[byTask(l.TaskID)] = append(taskLabels[byTask(l.TaskID)], strings.Join(strings.Fields(l.Name), "_"))
	}
	taskComments := map[[16]byte][]string{}
	for _, c := range comments {
		body := markdownToWiki(c.Content)
		taskComments[byTask(c.TaskID)] = append(taskComments[byTask(c.TaskID)],
			exportTime(c.CreatedAt)+";"+personCell(c.Name, c.Email)+";"+body)
	}
	taskFiles := map[[16]byte][]string{}
	for _, f := range attachments {
		name := strings.ReplaceAll(f.FileName, ";", "_")
		taskFiles[byTask(f.TaskID)] = append(taskFiles[byTask(f.TaskID)],
			exportTime(f.CreatedAt)+";"+personCell(f.Name, f.Email)+";"+name+";"+f.FileUrl)
	}
	moduleSprint := map[[16]byte]string{}
	for _, sp := range sprints {
		moduleSprint[byTask(sp.ModuleID)] = sp.Name // the latest sprint of the module
	}
	seqOf := map[[16]byte]int32{}
	for _, t := range tasks {
		seqOf[byTask(t.ID)] = t.SequenceNo
	}

	// Issue IDs: tasks use their number; epics take numbers after the last task.
	epicID := map[[16]byte]string{}
	next := int32(0)
	for _, t := range tasks {
		if t.SequenceNo > next {
			next = t.SequenceNo
		}
	}
	for _, m := range modules {
		next++
		epicID[byTask(m.ID)] = strconv.Itoa(int(next))
	}

	maxOf := func(m map[[16]byte][]string) int {
		n := 0
		for _, v := range m {
			n = max(n, len(v))
		}
		return n
	}
	nLabels, nComments, nFiles := max(maxOf(taskLabels), 1), maxOf(taskComments), maxOf(taskFiles)

	header := []string{
		"Issue Id", "Parent Id", "Issue key", "Issue Type", "Summary", "Description", "Status", "Resolution", "Priority",
		"Assignee", "Reporter", "Created", "Updated", "Resolved", "Start date", "Due Date", "Original Estimate",
		"Epic Name", "Sprint",
	}
	for range nLabels {
		header = append(header, "Labels")
	}
	for range nComments {
		header = append(header, "Comment")
	}
	for range nFiles {
		header = append(header, "Attachment")
	}

	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write(header)
	pad := func(vals []string, n int) []string {
		out := make([]string, n)
		copy(out, vals)
		return out
	}
	for _, m := range modules {
		status := "To Do"
		switch m.ScrumStatus {
		case database.ModuleScrumStatusInProgress:
			status = "In Progress"
		case database.ModuleScrumStatusDone, database.ModuleScrumStatusReleased:
			status = "Done"
		}
		row := []string{
			epicID[byTask(m.ID)], "", "", "Epic", m.Name, "", status, "", "Medium",
			"", "", exportTime(m.CreatedAt), "", exportTime(m.ReleasedAt), exportTime(m.StartDate), exportTime(m.EndDate), "",
			m.Name, "",
		}
		row = append(row, pad(nil, nLabels+nComments+nFiles)...)
		_ = w.Write(row)
	}
	for _, t := range tasks {
		id := byTask(t.ID)
		issueType, parent, sprint := "Task", "", ""
		if t.ParentID.Valid {
			if seq, ok := seqOf[byTask(t.ParentID)]; ok {
				issueType, parent = "Sub-task", strconv.Itoa(int(seq))
			}
		}
		if parent == "" && t.ModuleID.Valid {
			parent = epicID[byTask(t.ModuleID)]
			sprint = moduleSprint[byTask(t.ModuleID)]
		}
		resolution, resolved := "", ""
		switch t.Status {
		case database.TaskStatusDone:
			resolution, resolved = "Done", exportTime(t.FirstCompletedAt)
		case database.TaskStatusCanceled:
			resolution, resolved = "Won't Do", exportTime(t.UpdatedAt)
		}
		var assigneeCell string
		if w, ok := assignee[id]; ok {
			assigneeCell = personCell(w.Name, w.Email)
		}
		estimate := ""
		if t.Estimation > 0 {
			estimate = strconv.Itoa(int(t.Estimation) * 3600)
		}
		row := []string{
			strconv.Itoa(int(t.SequenceNo)), parent, key(t.SequenceNo), issueType, t.Title, markdownToWiki(t.Description),
			exportStatus[t.Status], resolution, exportPriority[t.Priority],
			assigneeCell, personCell(t.CreatorName, t.CreatorEmail), exportTime(t.CreatedAt), exportTime(t.UpdatedAt), resolved,
			exportTime(t.StartDate), exportTime(t.EndDate), estimate, "", sprint,
		}
		row = append(row, pad(taskLabels[id], nLabels)...)
		row = append(row, pad(taskComments[id], nComments)...)
		row = append(row, pad(taskFiles[id], nFiles)...)
		_ = w.Write(row)
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	name := safeFileName(a.project.Name)
	return &Export{
		FileName: fmt.Sprintf("%s-jira-%s.csv", name, time.Now().In(vntime.Location).Format("20060102")),
		Data:     buf.Bytes(),
	}, nil
}

func safeFileName(s string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		switch {
		case r == '/' || r == '\\' || r == ':' || r == '*' || r == '?' || r == '"' || r == '<' || r == '>' || r == '|' || r < 32:
			b.WriteRune('_')
		case r == ' ':
			b.WriteRune('-')
		default:
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "project"
	}
	return b.String()
}
