package workspace

import (
	"context"
	"time"

	"github.com/alexcao194/kairso/internal/database"
	"github.com/alexcao194/kairso/internal/i18n"
	"github.com/alexcao194/kairso/pkg/vntime"
	"github.com/jackc/pgx/v5/pgtype"
)

// The sample data a new workspace can start with: one project with modules, a running sprint,
// labels, tasks in every active status and notes. Dates are day offsets from the day of creation,
// so the board and the timeline always look current.

type sampleText struct{ vi, en string }

func (t sampleText) in(locale string) string {
	if locale == "en" {
		return t.en
	}
	return i18n.T(locale, t.vi)
}

type sampleLabel struct {
	name  sampleText
	color string
}

type sampleModule struct {
	name       sampleText
	start, end int
	status     database.ModuleScrumStatus
	sprint     sampleText
	goal       sampleText
	sprintEnd  int
	sprintStat database.ModuleSprintStatus
}

type sampleTask struct {
	title, desc sampleText
	module      int // index into sampleModules, -1 for none
	parent      int // index of an earlier task in sampleTasks, -1 for none
	status      database.TaskStatus
	priority    int32 // 1..4, 4 = urgent
	estimation  int32
	dated       bool
	start, end  int
	labels      []int
	comment     sampleText
}

var (
	sampleProjectName = sampleText{"Dự án mẫu: Ra mắt website", "Sample project: Website launch"}

	sampleWorkspaceNoteTitle = sampleText{"Bắt đầu với Kairso", "Getting started with Kairso"}
	sampleWorkspaceNoteBody  = sampleText{
		"Workspace này có sẵn một dự án mẫu để bạn làm quen.\n\n- Mở dự án mẫu và kéo thử task trên bảng.\n- Mời đồng đội trong phần thành viên.\n- Khi đã sẵn sàng, tạo dự án của bạn và xoá dự án mẫu.",
		"This workspace comes with a sample project to help you look around.\n\n- Open the sample project and drag a task on the board.\n- Invite your teammates from the members page.\n- When you are ready, create your own project and delete the sample one.",
	}
	sampleProjectNoteTitle = sampleText{"Mục tiêu dự án", "Project goals"}
	sampleProjectNoteBody  = sampleText{
		"- Ra mắt website giới thiệu sản phẩm.\n- Trang chủ tải dưới 2 giây.\n- Có form liên hệ gửi về email của nhóm.",
		"- Launch the product website.\n- Home page loads in under 2 seconds.\n- Contact form delivers to the team's inbox.",
	}

	sampleLabels = []sampleLabel{
		{sampleText{"Thiết kế", "Design"}, "#7c3aed"},
		{sampleText{"Tính năng", "Feature"}, "#2563eb"},
		{sampleText{"Lỗi", "Bug"}, "#dc2626"},
		{sampleText{"Nội dung", "Content"}, "#d97706"},
	}

	sampleModules = []sampleModule{
		{
			name: sampleText{"Thiết kế", "Design"}, start: -14, end: -3, status: database.ModuleScrumStatusDone,
			sprint: sampleText{"Sprint 1", "Sprint 1"}, goal: sampleText{"Chốt giao diện trang chủ", "Agree on the home page design"},
			sprintEnd: -3, sprintStat: database.ModuleSprintStatusCompleted,
		},
		{
			name: sampleText{"Phát triển", "Development"}, start: -2, end: 19, status: database.ModuleScrumStatusInProgress,
			sprint: sampleText{"Sprint 2", "Sprint 2"}, goal: sampleText{"Trang chủ chạy được trên máy tính và điện thoại", "Home page works on desktop and mobile"},
			sprintEnd: 11, sprintStat: database.ModuleSprintStatusActive,
		},
	}

	sampleTasks = []sampleTask{
		{
			title:  sampleText{"Vẽ wireframe trang chủ", "Draw the home page wireframe"},
			module: 0, parent: -1, status: database.TaskStatusDone, priority: 3, estimation: 4,
			dated: true, start: -14, end: -10, labels: []int{0},
		},
		{
			title:  sampleText{"Chọn màu sắc và phông chữ", "Choose colors and fonts"},
			module: 0, parent: -1, status: database.TaskStatusDone, priority: 2, estimation: 3,
			dated: true, start: -9, end: -4, labels: []int{0},
		},
		{
			title:  sampleText{"Dựng giao diện trang chủ", "Build the home page"},
			desc:   sampleText{"Làm theo bản thiết kế đã chốt.\n\n- Phần giới thiệu\n- Danh sách tính năng\n- Chân trang", "Follow the agreed design.\n\n- Hero section\n- Feature list\n- Footer"},
			module: 1, parent: -1, status: database.TaskStatusInProgress, priority: 3, estimation: 8,
			dated: true, start: -2, end: 4, labels: []int{1},
			comment: sampleText{"Phần giới thiệu đã xong, đang làm danh sách tính năng.", "The hero section is done, working on the feature list now."},
		},
		{
			title:  sampleText{"Tối ưu hiển thị trên điện thoại", "Make the page work well on phones"},
			module: 1, parent: 2, status: database.TaskStatusTodo, priority: 2, estimation: 3,
			dated: true, start: 3, end: 6, labels: []int{1},
		},
		{
			title:  sampleText{"Làm form liên hệ", "Build the contact form"},
			desc:   sampleText{"Gồm họ tên, email và nội dung. Báo lỗi khi email không hợp lệ.", "Name, email and message. Show an error when the email is not valid."},
			module: 1, parent: -1, status: database.TaskStatusReview, priority: 3, estimation: 5,
			dated: true, start: -2, end: 2, labels: []int{1},
		},
		{
			title:  sampleText{"Sửa lỗi menu không đóng sau khi chọn", "Fix the menu staying open after a click"},
			module: 1, parent: -1, status: database.TaskStatusTodo, priority: 4, estimation: 2,
			dated: true, start: 1, end: 3, labels: []int{2},
		},
		{
			title:  sampleText{"Viết nội dung trang giới thiệu", "Write the About page"},
			module: 1, parent: -1, status: database.TaskStatusTodo, priority: 2, estimation: 4,
			dated: true, start: 4, end: 9, labels: []int{3},
		},
		{
			title:  sampleText{"Thêm trang blog", "Add a blog"},
			module: -1, parent: -1, status: database.TaskStatusBacklog, priority: 1, estimation: 8, labels: []int{1, 3},
		},
		{
			title:  sampleText{"Hỗ trợ thêm tiếng Anh", "Add a second language"},
			module: -1, parent: -1, status: database.TaskStatusBacklog, priority: 1, estimation: 5, labels: []int{1},
		},
	}
)

// seedSampleData fills a new workspace, in the transaction that creates it. The texts are in the
// creator's language and every task is theirs: they are the only member yet.
func seedSampleData(ctx context.Context, q *database.Queries, workspaceID, userID pgtype.UUID, now time.Time) error {
	user, err := q.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}
	locale := i18n.Normalize(user.Locale)

	local := now.In(vntime.Location)
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, vntime.Location)
	day := func(offset int) pgtype.Timestamptz {
		return pgtype.Timestamptz{Time: today.AddDate(0, 0, offset), Valid: true}
	}
	// A DATE column takes the calendar day as written, so give it the local day in UTC.
	date := func(offset int) pgtype.Date {
		return pgtype.Date{Time: time.Date(local.Year(), local.Month(), local.Day()+offset, 0, 0, 0, 0, time.UTC), Valid: true}
	}

	project, err := q.CreateProject(ctx, database.CreateProjectParams{WorkspaceID: workspaceID, Name: sampleProjectName.in(locale)})
	if err != nil {
		return err
	}
	if _, err := q.UpsertProjectUser(ctx, database.UpsertProjectUserParams{
		ProjectID: project.ID, UserID: userID, Column3: database.ProjectRoleHolder,
	}); err != nil {
		return err
	}

	labelIDs := make([]pgtype.UUID, len(sampleLabels))
	for i, l := range sampleLabels {
		row, err := q.CreateTaskLabel(ctx, database.CreateTaskLabelParams{
			ProjectID: project.ID, CreatedByID: userID, Name: l.name.in(locale), Color: l.color,
		})
		if err != nil {
			return err
		}
		labelIDs[i] = row.ID
	}

	moduleIDs := make([]pgtype.UUID, len(sampleModules))
	for i, m := range sampleModules {
		if moduleIDs[i], err = q.InsertImportedModule(ctx, database.InsertImportedModuleParams{
			ProjectID: project.ID, Name: m.name.in(locale), StartDate: day(m.start), EndDate: day(m.end), ScrumStatus: m.status,
		}); err != nil {
			return err
		}
		if _, err := q.CreateModuleSprint(ctx, database.CreateModuleSprintParams{
			ModuleID: moduleIDs[i], Name: m.sprint.in(locale), Goal: m.goal.in(locale),
			StartDate: date(m.start), EndDate: date(m.sprintEnd), Status: m.sprintStat,
		}); err != nil {
			return err
		}
	}

	if _, err := q.ReserveProjectTaskSequence(ctx, database.ReserveProjectTaskSequenceParams{
		N: int32(len(sampleTasks)), ID: project.ID,
	}); err != nil {
		return err
	}
	taskIDs := make([]pgtype.UUID, len(sampleTasks))
	for i, t := range sampleTasks {
		created := pgtype.Timestamptz{Time: now, Valid: true}
		arg := database.InsertImportedTaskParams{
			ProjectID: project.ID, CreatedByID: userID,
			Title: t.title.in(locale), Description: t.desc.in(locale),
			Status: t.status, Priority: t.priority, Estimation: t.estimation, SequenceNo: int32(i + 1),
		}
		if t.module >= 0 {
			arg.ModuleID = moduleIDs[t.module]
		}
		if t.parent >= 0 {
			arg.ParentID = taskIDs[t.parent]
		}
		if t.dated {
			arg.StartDate, arg.EndDate = day(t.start), day(t.end)
			if t.start < 0 {
				created = arg.StartDate
			}
		}
		arg.CreatedAt, arg.UpdatedAt = created, created
		if t.status == database.TaskStatusDone {
			arg.FirstCompletedAt, arg.UpdatedAt = arg.EndDate, arg.EndDate
		}
		if taskIDs[i], err = q.InsertImportedTask(ctx, arg); err != nil {
			return err
		}
		if err := q.InsertImportedTaskWorker(ctx, database.InsertImportedTaskWorkerParams{TaskID: taskIDs[i], UserID: userID}); err != nil {
			return err
		}
		for _, l := range t.labels {
			if err := q.AttachTaskLabel(ctx, database.AttachTaskLabelParams{TaskID: taskIDs[i], LabelID: labelIDs[l]}); err != nil {
				return err
			}
		}
		if text := t.comment.in(locale); text != "" {
			if err := q.InsertImportedTaskComment(ctx, database.InsertImportedTaskCommentParams{
				TaskID: taskIDs[i], AuthorID: userID, Content: text, CreatedAt: pgtype.Timestamptz{Time: now, Valid: true},
			}); err != nil {
				return err
			}
		}
	}

	if _, err := q.CreateProjectNote(ctx, database.CreateProjectNoteParams{
		ProjectID: project.ID, Title: sampleProjectNoteTitle.in(locale), Content: sampleProjectNoteBody.in(locale), CreatedByID: userID,
	}); err != nil {
		return err
	}
	_, err = q.CreateWorkspaceNote(ctx, database.CreateWorkspaceNoteParams{
		WorkspaceID: workspaceID, Title: sampleWorkspaceNoteTitle.in(locale), Content: sampleWorkspaceNoteBody.in(locale), CreatedByID: userID,
	})
	return err
}
