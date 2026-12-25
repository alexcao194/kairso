package meeting

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/alexcao194/kairso/internal/database"
	"github.com/alexcao194/kairso/internal/features/docpdf"
	"github.com/alexcao194/kairso/internal/features/docsign"
	"github.com/alexcao194/kairso/internal/i18n"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Minutes export in every language. Needs a migrated database (KAIRSO_TEST_DATABASE_URL);
// KAIRSO_TEST_PDF_OUT=dir also writes the files there.
func TestExportInEveryLanguage(t *testing.T) {
	url := os.Getenv("KAIRSO_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("KAIRSO_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	var ws string
	if err := pool.QueryRow(ctx, `WITH u AS (INSERT INTO users (name, alias, firebase_uid) VALUES ('An', 'x' || substr(md5(random()::text), 1, 12), md5(random()::text)) RETURNING id)
		INSERT INTO workspaces (name, created_by_id) SELECT 'Export test', id FROM u RETURNING id`).Scan(&ws); err != nil {
		t.Fatal(err)
	}
	h := NewHandler(nil)
	h.SetPDF(docpdf.New(os.Getenv("PDF_FONT_DIR"), database.New(pool)))
	m := &MeetingMinutesResponse{
		WorkspaceID: ws, Title: "Kairso × 株式会社サンプル / Họp tuần", MeetingDate: "2026-12-25", Location: "Google Meet", Summary: "第一阶段交付计划。Rà soát tiến độ.",
		Attendees: []MeetingParticipant{{Name: "Nguyễn Văn An"}, {Name: "田中 太郎"}}, Recorders: []MeetingParticipant{{Name: "김민준"}},
		Items: []MeetingItem{
			{Section: "deployed", Module: "Web", Content: "Trang đăng nhập", Status: "done"},
			{Section: "deployed", Module: "App", Content: "ログイン画面を新しいデザインに変更し、二段階認証を追加しました。", Status: "open"},
			{Section: "planned", Module: "Web", Content: "支付页面", Priority: true, Status: "open", Note: "Ưu tiên"},
			{Section: "backlog", Module: "API", Content: "보고서 내보내기", Status: "open"},
		},
		Signatures: []docsign.Signature{{Role: "secretary", Name: "김민준", SignedAt: time.Now()}},
	}
	names := map[string]bool{}
	for _, lang := range i18n.Languages {
		ctx := i18n.WithLocale(ctx, lang)
		x, err := meetingWorkbook(m, lang)
		if err != nil {
			t.Fatal(lang, err)
		}
		names[x.Filename] = true
		pdf, err := h.minutesPDF(ctx, m, docpdf.Options{})
		if err != nil {
			t.Fatal(lang, err)
		}
		if out := os.Getenv("KAIRSO_TEST_PDF_OUT"); out != "" {
			if err := errors.Join(os.WriteFile(out+"/meeting-"+lang+".pdf", pdf, 0o600), os.WriteFile(out+"/meeting-"+lang+".xlsx", x.Data, 0o600)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if len(names) != len(i18n.Languages) {
		t.Errorf("file names are not in the reader's language: %v", names)
	}
}
