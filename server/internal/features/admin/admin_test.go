package admin

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNewerVersion(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"v0.7.0", "v0.6.9", true},
		{"v0.6.10", "v0.6.9", true},
		{"v0.6.9", "v0.6.9", false},
		{"v0.6.9", "dev", true},
		{"latest", "v0.6.9", false},
		{"v1.0.0-rc1", "v0.6.9", false},
	}
	for _, c := range cases {
		if got := newerVersion(c.a, c.b); got != c.want {
			t.Errorf("newerVersion(%q,%q)=%v want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestNormalizeSettings(t *testing.T) {
	req := AdminUpdateSettingsRequest{
		InstanceName: "  Team ", SignupMode: SignupRestricted,
		AllowedDomains: []string{"@Company.com", "company.com", " "},
		AllowedEmails:  []string{"Boss@Gmail.com"},
	}
	if err := normalizeSettings(&req); err != nil {
		t.Fatal(err)
	}
	if req.InstanceName != "Team" || len(req.AllowedDomains) != 1 || req.AllowedDomains[0] != "company.com" ||
		req.AllowedEmails[0] != "boss@gmail.com" || req.AnnouncementLevel != "info" {
		t.Fatalf("unexpected %+v", req)
	}
	bad := []AdminUpdateSettingsRequest{
		{InstanceName: "", SignupMode: SignupOpen},
		{InstanceName: "x", SignupMode: "weird"},
		{InstanceName: "x", SignupMode: SignupRestricted},
		{InstanceName: "x", SignupMode: SignupOpen, AllowedDomains: []string{"not a domain"}},
		{InstanceName: "x", SignupMode: SignupOpen, MaxWorkspacesPerUser: -1},
	}
	for i, b := range bad {
		if err := normalizeSettings(&b); err == nil {
			t.Errorf("case %d: expected error", i)
		}
	}
}

func TestParseLogLine(t *testing.T) {
	e := parseLogLine(`time=2026-11-30T10:00:00.000+07:00 level=ERROR msg="request failed: boom" status=500`)
	if e.Level != "ERROR" || e.Message != "request failed: boom" || e.Time != "2026-11-30T10:00:00.000+07:00" {
		t.Fatalf("unexpected %+v", e)
	}
	if !logLevelRe.MatchString(`time=x level=WARN msg=hi`) || logLevelRe.MatchString(`time=x level=INFO msg=WARN`) {
		t.Fatal("level filter")
	}
}

func TestReportClientError(t *testing.T) {
	h := &Handler{}
	post := func(body, ip string) int {
		r := httptest.NewRequest(http.MethodPost, "/v1/client-errors", strings.NewReader(body))
		r.Header.Set("X-Forwarded-For", ip)
		w := httptest.NewRecorder()
		h.ReportClientError(w, r)
		return w.Code
	}
	if c := post(`{"message":""}`, "1.1.1.1"); c != http.StatusBadRequest {
		t.Fatalf("empty message: %d", c)
	}
	if c := post(`{"message":"TypeError: x is undefined","source":"window"}`, "1.1.1.1"); c != http.StatusNoContent {
		t.Fatalf("valid: %d", c)
	}
	l := &errorLimiter{hits: map[string][]time.Time{}}
	for i := 0; i < 20; i++ {
		if !l.allow("ip") {
			t.Fatalf("hit %d refused", i)
		}
	}
	if l.allow("ip") || !l.allow("other") {
		t.Fatal("limiter")
	}
}
