package admin

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReportClientErrorHidesTokens(t *testing.T) {
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	defer slog.SetDefault(old)

	// The long message puts the cut of the clipped text inside the key.
	body := `{"message":"` + strings.Repeat("m", 293) + ` ksk_hunter2hunter2",` +
		`"url":"https://kairso.test/set-password#token=hunter2",` +
		`"stack":"at load (https://kairso.test/f/hunter2?tab=1)\nAuthorization: Bearer hunter2"}`
	w := httptest.NewRecorder()
	(&Handler{}).ReportClientError(w, httptest.NewRequest(http.MethodPost, "/v1/client-errors", strings.NewReader(body)))

	if w.Code != http.StatusNoContent {
		t.Fatalf("status = %d", w.Code)
	}
	got := buf.String()
	if strings.Contains(got, "hunter") || strings.Contains(got, "ksk_") {
		t.Errorf("log leaks a token: %s", got)
	}
	if !strings.Contains(got, "/set-password#token=[REDACTED]") || !strings.Contains(got, "?tab=1") {
		t.Errorf("the page and stack should stay readable: %s", got)
	}
}
