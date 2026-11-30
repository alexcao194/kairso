package admin

import "testing"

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
