package httpx

import (
	"mime"
	"net/http/httptest"
	"testing"
)

func TestSetAttachment(t *testing.T) {
	for _, name := range []string{"KPI_an_11_2026.xlsx", "Biên bản họp 25-12.pdf", "会议纪要-25-12-2026.pdf", `a"b;c.csv`} {
		w := httptest.NewRecorder()
		SetAttachment(w, name)
		h := w.Header().Get("Content-Disposition")
		_, params, err := mime.ParseMediaType(h)
		if err != nil || params["filename"] != name {
			t.Errorf("%q: header %q gives %q (%v)", name, h, params["filename"], err)
		}
	}
}
