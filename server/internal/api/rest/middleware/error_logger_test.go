package middleware

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alexcao194/kairso/pkg/httpx"
)

// captureLog runs one request through the middleware and returns the raw log output and the
// logged entry (nil when nothing was logged).
func captureLog(t *testing.T, r *http.Request, h http.HandlerFunc) (raw string, entry map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(old)

	func() {
		defer func() { _ = recover() }()
		NewErrorLogMiddleware().Handle(h).ServeHTTP(httptest.NewRecorder(), r)
	}()

	if buf.Len() == 0 {
		return "", nil
	}
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("log is not one JSON entry: %v\n%s", err, buf.String())
	}
	return buf.String(), entry
}

func fail(status int) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { httpx.Error(w, status, "nope") }
}

func post(path, contentType, body string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	r.Header.Set("Content-Type", contentType)
	return r
}

func assertNoLeak(t *testing.T, raw string, secrets ...string) {
	t.Helper()
	if raw == "" {
		t.Fatal("nothing was logged")
	}
	for _, s := range secrets {
		if strings.Contains(raw, s) {
			t.Errorf("log leaks %q: %s", s, raw)
		}
	}
}

func TestErrorLogLevels(t *testing.T) {
	get := func(path string, header ...string) *http.Request {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		for i := 0; i < len(header); i += 2 {
			r.Header.Set(header[i], header[i+1])
		}
		return r
	}
	tests := []struct {
		name   string
		r      *http.Request
		status int
		want   string
	}{
		{"success is not logged", get("/api/v1/workspaces"), 200, ""},
		{"redirect is not logged", get("/api/v1/workspaces"), 302, ""},
		{"401 signed out", get("/api/v1/workspaces"), 401, "INFO"},
		{"401 signed out, app signature only", get("/api/v1/workspaces", "X-App-Token", "s"), 401, "INFO"},
		{"401 bad token", get("/api/v1/workspaces", "Authorization", "Bearer x"), 401, "WARN"},
		{"401 bad socket token", get("/ws?token=x"), 401, "WARN"},
		{"401 bad webhook token", get("/public/git/1/gitlab", "X-Gitlab-Token", "x"), 401, "WARN"},
		{"401 wrong password", post("/api/v1/auth/login", "application/json", `{}`), 401, "WARN"},
		{"403", get("/api/v1/workspaces"), 403, "WARN"},
		{"404", get("/nope"), 404, "WARN"},
		{"500", get("/api/v1/workspaces"), 500, "ERROR"},
		{"503", get("/health"), 503, "ERROR"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, entry := captureLog(t, tt.r, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(tt.status) })
			got, _ := entry["level"].(string)
			if got != tt.want {
				t.Errorf("level = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestErrorLogPanic(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/1/payroll", nil)
	raw, entry := captureLog(t, r, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"month":"2026-12","rows":[{"note":"private"`)
		panic("boom ksk_abcdefgh12345678")
	})
	assertNoLeak(t, raw, "private", "ksk_abcdefgh")
	if entry["level"] != "ERROR" || entry["panic"] != "boom "+redacted {
		t.Errorf("level = %v, panic = %v", entry["level"], entry["panic"])
	}

	defer func() {
		if recover() == nil {
			t.Error("the panic must go on to the server")
		}
	}()
	NewErrorLogMiddleware().Handle(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("x") })).
		ServeHTTP(httptest.NewRecorder(), r)
}

func TestErrorLogHeaders(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/api/v1/tasks", nil)
	for _, name := range []string{"Authorization", "X-App-Token", "Cookie", "X-Gitlab-Token",
		"X-Hub-Signature-256", "Proxy-Authorization", "X-Api-Key", "Referer", "X-Some-Future-Secret"} {
		r.Header.Set(name, "hunter2")
	}
	r.Header.Set("Accept-Language", "vi")
	raw, entry := captureLog(t, r, fail(403))
	assertNoLeak(t, raw, "hunter2")
	headers := entry["headers"].(map[string]any)
	if got := headers["Authorization"].([]any)[0]; got != redacted {
		t.Errorf("Authorization = %v, its presence should still show", got)
	}
	if got := headers["Accept-Language"].([]any)[0]; got != "vi" {
		t.Errorf("Accept-Language = %v", got)
	}
	if r.Header.Get("Authorization") != "hunter2" {
		t.Error("the request itself was changed")
	}
}

func TestErrorLogURL(t *testing.T) {
	raw, entry := captureLog(t, httptest.NewRequest(http.MethodGet, "/ws?token=hunter2&connId=c1", nil), fail(401))
	assertNoLeak(t, raw, "hunter2")
	if q := entry["query"].(string); !strings.Contains(q, "connId=c1") {
		t.Errorf("query = %q", q)
	}
	raw, entry = captureLog(t, httptest.NewRequest(http.MethodGet, "/public/projects/hunter2/feedbacks", nil), fail(404))
	assertNoLeak(t, raw, "hunter2")
	if entry["path"] != "/public/projects/"+redacted+"/feedbacks" {
		t.Errorf("path = %v", entry["path"])
	}
}

func TestErrorLogSensitiveRoutes(t *testing.T) {
	for _, path := range []string{
		"/api/v1/auth/login", "/api/v1/auth/password/set", "/API/v1/auth/login", "/oauth/token",
		"/api/v1/oauth/authorize", "/api/v1/users/me/api-keys", "/api/v1/devices",
		"/public/telemetry/ping", "/api/v1/workspaces/1/payroll/members/2/salaries",
		"/api/v1/workspaces/1/bank-accounts", "/api/v1/workspaces/1/webhooks/2",
	} {
		raw, entry := captureLog(t, post(path, "application/json", `{"amount":31337000,"email":"a@b.c"}`), fail(400))
		assertNoLeak(t, raw, "31337000", "a@b.c")
		if entry["response_body"] != `{"error":"nope"}` {
			t.Errorf("%s: response_body = %v, the error message should stay", path, entry["response_body"])
		}
	}
}

func TestErrorLogBodyStaysReadable(t *testing.T) {
	body := `{"title":"T","password":"hunter2","pad":"` + strings.Repeat("x", 3*maxLoggedRequestBodyBytes) + `"}`
	var seen string
	raw, entry := captureLog(t, post("/api/v1/tasks", "application/json", body), func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		seen = string(b)
		httpx.JSON(w, 400, map[string]string{"accessToken": "hunter2", "pad": strings.Repeat("y", 3*maxLoggedResponseBodyBytes)})
	})
	if seen != body {
		t.Error("the handler did not get the whole body")
	}
	assertNoLeak(t, raw, "hunter2", "xxxx", "yyyy")
	if entry["request_body_truncated"] != true {
		t.Error("request_body_truncated should be true")
	}
	if got := entry["request_body"].(string); !strings.Contains(got, `"title":"T"`) {
		t.Errorf("request_body = %q", got)
	}
}

func TestRedactJSON(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"plain values stay", `{"code":"SHOP-1","n":1.50,"ok":true,"x":null,"l":[1,"a",{}],"e":[]}`,
			`{"code":"SHOP-1","n":1.50,"ok":true,"x":null,"l":[1,"a",{}],"e":[]}`},
		{"names in any style", `{"newPassword":"s","refresh_token":"s","API-Key":"s","accountNumber":7,"bankInfo":"s"}`,
			`{"newPassword":"[REDACTED]","refresh_token":"[REDACTED]","API-Key":"[REDACTED]","accountNumber":"[REDACTED]","bankInfo":"[REDACTED]"}`},
		{"nested", `[{"a":{"secret":{"deep":["s"]},"b":2}},3]`, `[{"a":{"secret":"[REDACTED]","b":2}},3]`},
		{"escaped name", `{"pass\u0077ord":"s"}`, `{"password":"[REDACTED]"}`},
		{"JSON inside a string", `{"raw":"{\"password\":\"s\"}"}`, `{"raw":"{\"password\":\"[REDACTED]\"}"}`},
		{"tokens by shape", `{"note":"use ksk_abcdefgh1234 or eyJhbGciOi.eyJzdWIi.c2ln"}`, `{"note":"use [REDACTED] or [REDACTED]"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := redactJSON([]byte(tt.in)); got != tt.want {
				t.Errorf("got  %s\nwant %s", got, tt.want)
			}
		})
	}
}

// Wherever the cut falls, no part of a secret may show.
func TestRedactJSONCutAnywhere(t *testing.T) {
	body := `{"title":"T","password":"QZQZQZ","bank":{"accountNumber":"QZQZQZ","l":["QZQZQZ"]},"items":[{"token":"QZQZQZ"}],"end":1}`
	for i := range len(body) + 1 {
		if got := redactBody([]byte(body[:i]), "application/json"); strings.Contains(got, "Q") {
			t.Errorf("cut at %d leaks: %s", i, got)
		}
	}
}

func TestRedactBodyOtherFormats(t *testing.T) {
	const form = "application/x-www-form-urlencoded"
	tests := []struct{ name, contentType, in, want string }{
		{"empty", "", " \n", ""},
		{"form", form, "grant_type=refresh&refresh_token=s&code=s&pass%77ord=s", "grant_type=refresh&refresh_token=[REDACTED]&code=[REDACTED]&pass%77ord=[REDACTED]"},
		{"form without names", form, "hunter2", redacted},
		{"JSON sent as a form", form, `{"password":"s"}`, `{"password":"[REDACTED]"}`},
		{"text", "text/plain", "hunter2", "[7 bytes of non-JSON body omitted]"},
		{"bare JSON string", "application/json", `"hunter2"`, "[9 bytes of non-JSON body omitted]"},
		{"binary", "", "\x00\xff\xfe", "[3 bytes of non-JSON body omitted]"},
		{"invalid JSON", "application/json", `{"a":1,"password":hunter2}`, `{"a":1,"password":"[REDACTED]"…[incomplete or invalid JSON]`},
		{"text after JSON", "application/json", `{"a":1} hunter2`, `{"a":1}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := redactBody([]byte(tt.in), tt.contentType); got != tt.want {
				t.Errorf("got  %s\nwant %s", got, tt.want)
			}
		})
	}
}

func TestRedactText(t *testing.T) {
	tests := []struct{ in, want string }{
		{"Mozilla/5.0 (X11; rv:1)", "Mozilla/5.0 (X11; rv:1)"},
		{"Authorization: Bearer abc.def", "Authorization: Bearer [REDACTED]"},
		{"https://k.vn/set-password#token=s", "https://k.vn/set-password#token=[REDACTED]"},
		{"https://k.vn/f/s?tab=1", "https://k.vn/f/[REDACTED]?tab=1"},
		{"https://s3/a.png?X-Amz-Date=1&X-Amz-Signature=s", "https://s3/a.png?X-Amz-Date=1&X-Amz-Signature=[REDACTED]"},
	}
	for _, tt := range tests {
		if got := RedactText(tt.in); got != tt.want {
			t.Errorf("RedactText(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
	// A URL inside a parameter.
	if got := redactQuery("redirectUri=https%3A%2F%2Fx%2Fcb%3Fcode%3Dhunter2&q=a%20b"); strings.Contains(got, "hunter2") || !strings.HasSuffix(got, "&q=a%20b") {
		t.Errorf("redactQuery = %q", got)
	}
}
