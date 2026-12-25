package meeting

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/alexcao194/kairso/internal/api/rest/middleware"
	"github.com/alexcao194/kairso/internal/features/docexport"
	"github.com/alexcao194/kairso/internal/features/docsign"
	"github.com/alexcao194/kairso/internal/i18n"
	_ "github.com/alexcao194/kairso/pkg/httpx" // swag resolves httpx.ErrorResponse through this file's imports
)

var sectionTitles = map[MeetingSection]string{
	SectionDeployed: "Hạng mục đã triển khai",
	SectionPlanned:  "Hạng mục cần triển khai",
	SectionBacklog:  "Backlog",
}

func participantNames(list []MeetingParticipant) string {
	names := make([]string, 0, len(list))
	for _, p := range list {
		if p.Name != "" {
			names = append(names, p.Name)
		}
	}
	return strings.Join(names, ", ")
}

// tr returns the translator of a document's fixed texts.
func tr(lang string) func(string, ...any) string {
	return func(vi string, args ...any) string { return i18n.T(lang, vi, args...) }
}

// minutesFilename has no extension.
func minutesFilename(m *MeetingMinutesResponse, lang string) string {
	return docexport.SafeFilename(i18n.T(lang, "Bien-ban-hop") + "-" + strings.ReplaceAll(docexport.FormatDate(m.MeetingDate), "/", "-"))
}

// Export renders meeting minutes as an .xlsx sheet in the caller's language.
func (s *service) Export(ctx context.Context, id, callerID string) (*ExportFile, error) {
	m, err := s.Get(ctx, id, callerID)
	if err != nil {
		return nil, err
	}
	return meetingWorkbook(m, i18n.FromContext(ctx))
}

func meetingWorkbook(m *MeetingMinutesResponse, lang string) (*ExportFile, error) {
	t := tr(lang)
	// STT | Module | Content | Note | Tasks | Priority / status
	b, err := docexport.New(t("Biên bản họp"), []float64{6, 18, 42, 28, 16, 16}, 0)
	if err != nil {
		return nil, err
	}
	date := docexport.FormatDate(m.MeetingDate)
	b.Title(t("BIÊN BẢN HỌP"))
	if m.Title != "" {
		b.Subtitle(m.Title)
	}
	b.Blank()
	b.Field(t("Thời gian"), date)
	b.Field(t("Địa điểm / hình thức"), m.Location)
	b.Field(t("Thành phần tham dự"), participantNames(m.Attendees))
	b.Field(t("Người ghi biên bản"), participantNames(m.Recorders))
	if strings.TrimSpace(m.Summary) != "" {
		b.Blank()
		b.Bold(t("Nội dung cuộc họp"))
		b.Line(m.Summary)
	}

	for _, sec := range []MeetingSection{SectionDeployed, SectionPlanned, SectionBacklog} {
		var rows []MeetingItem
		for _, it := range m.Items {
			if it.Section == sec {
				rows = append(rows, it)
			}
		}
		note := strings.TrimSpace(m.SectionNotes[string(sec)])
		if len(rows) == 0 && note == "" {
			continue
		}
		title := t(sectionTitles[sec])
		if sec == SectionDeployed && len(rows) > 0 {
			pending := true
			for _, r := range rows {
				if r.Status == ItemStatusDone {
					pending = false
				}
			}
			if pending {
				title = t("Hạng mục đã triển khai, chờ cập nhật")
			}
		}
		b.Blank()
		b.Bold(title)
		if len(rows) > 0 {
			content, last := "Nội dung yêu cầu", "Ưu tiên"
			if sec == SectionDeployed {
				content, last = "Nội dung", "Trạng thái"
			}
			b.Header(t("STT"), t("Module"), t(content), t("Ghi chú"), t("Task"), t(last))
			for i, r := range rows {
				codes := make([]string, 0, len(r.Tasks))
				for _, task := range r.Tasks {
					codes = append(codes, task.Code)
				}
				flag := ""
				switch {
				case sec == SectionDeployed && r.Status == ItemStatusDone:
					flag = "Đã cập nhật"
				case sec == SectionDeployed:
					flag = "Chờ cập nhật"
				case r.Priority:
					flag = "Ưu tiên"
				}
				b.Row(i+1, r.Module, r.Content, r.Note, strings.Join(codes, ", "), docexport.Center(t(flag)))
			}
		}
		if note != "" {
			b.Italic(t("Ghi chú") + ": " + note)
		}
	}

	roles := []struct{ role, label string }{{docsign.RolePreparer, "Người lập biên bản"}, {docsign.RoleController, "Người kiểm soát"}}
	first := true
	for _, r := range roles {
		for _, sig := range m.Signatures {
			if sig.Role != r.role {
				continue
			}
			if first {
				b.Blank()
				first = false
			}
			b.Line(fmt.Sprintf("%s: %s (%s)", t(r.label), sig.Name, sig.SignedAt.Format("02/01/2006")))
		}
	}

	data, err := b.Bytes()
	if err != nil {
		return nil, err
	}
	return &ExportFile{Filename: minutesFilename(m, lang) + ".xlsx", Data: data}, nil
}

// @Summary Export meeting minutes as an Excel workbook
// @Tags Meetings
// @Security BearerAuth
// @Produce application/vnd.openxmlformats-officedocument.spreadsheetml.sheet
// @Param meetingId path string true "Meeting minutes ID"
// @Success 200 {file} binary "Minutes workbook (.xlsx)"
// @Failure 401 {object} httpx.ErrorResponse
// @Failure 403 {object} httpx.ErrorResponse
// @Failure 404 {object} httpx.ErrorResponse
// @Router /v1/meetings/{meetingId}/export [get]
func (h *Handler) ExportMeeting(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.RequireUser(w, r)
	if !ok {
		return
	}
	file, err := h.svc.Export(r.Context(), r.PathValue("meetingId"), userID)
	if err != nil {
		writeServiceError(w, err, "Không thể xuất biên bản họp")
		return
	}
	docexport.Write(w, file.Filename, file.Data)
}
