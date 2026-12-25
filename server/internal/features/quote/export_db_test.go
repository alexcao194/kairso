package quote

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/alexcao194/kairso/internal/database"
	"github.com/alexcao194/kairso/internal/features/docpdf"
	"github.com/alexcao194/kairso/internal/i18n"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Quotes export in every language a quote can have. Needs a migrated database
// (KAIRSO_TEST_DATABASE_URL); KAIRSO_TEST_PDF_OUT=dir also writes the files there.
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
	for _, lang := range i18n.Languages {
		q := &QuoteResponse{
			Number: "BG-2026-001", Version: 1, Title: "Website 公式サイト", Status: "draft", Currency: "USD", MinorUnits: 2, Language: lang,
			IssueDate: "2026-12-25", ValidUntil: "2027-01-25", DiscountType: "percent", DiscountPercent: 5, VatRate: 10,
			Subtotal: 123456789, DiscountTotal: 6172839, TaxTotal: 11728395, GrandTotal: 129012345,
			AmountInWords: amountInWords(129012345, "USD", lang), ProjectName: "Kairso", ModuleName: "Web",
			Customer: PartyInfo{Name: "株式会社サンプル", Address: "東京都千代田区1-1", TaxCode: "123", Phone: "090"},
			Issuer:   PartyInfo{Name: "Công ty Kairso", Address: "Hà Nội", TaxCode: "456", BankInfo: "ACB 123"},
			Notes:    "Notes", Terms: "Terms",
			Items: []QuoteItemResponse{{Name: "设计", Description: "UI 设计与原型", Unit: "h", Quantity: 1234.5, UnitPrice: 100005, DiscountPercent: 2.5, LineTotal: 123456789}},
		}
		x, err := quoteWorkbook(q)
		if err != nil {
			t.Fatal(lang, err)
		}
		pdf, err := h.modernQuotePDF(ctx, ws, q)
		if err != nil {
			t.Fatal(lang, err)
		}
		if out := os.Getenv("KAIRSO_TEST_PDF_OUT"); out != "" {
			if err := errors.Join(os.WriteFile(out+"/quote-"+lang+".pdf", pdf, 0o600), os.WriteFile(out+"/quote-"+lang+".xlsx", x.Data, 0o600)); err != nil {
				t.Fatal(err)
			}
		}
	}
}
