package middleware

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"time"
)

const (
	maxLoggedRequestBodyBytes  = 4096
	maxLoggedResponseBodyBytes = 4096
)

type ErrorLogMiddleware struct{}

func NewErrorLogMiddleware() *ErrorLogMiddleware {
	return &ErrorLogMiddleware{}
}

func (m *ErrorLogMiddleware) Handle(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		requestBody := readRequestBody(r)
		recorder := &errorLogResponseWriter{
			ResponseWriter: w,
			status:         http.StatusOK,
		}
		defer func() {
			recovered := recover()
			if recovered == nil {
				return
			}

			if !recorder.wroteHeader {
				recorder.status = http.StatusInternalServerError
			}
			m.write(r, recorder, requestBody, time.Since(start), "panic", RedactText(fmt.Sprint(recovered)))
			panic(recovered)
		}()

		next.ServeHTTP(recorder, r)

		if recorder.status < http.StatusBadRequest {
			return
		}

		m.write(r, recorder, requestBody, time.Since(start))
	})
}

// write logs a failed request. Everything the client or a handler chose goes through the
// redaction in log_redact.go first: the log is also shown in the admin console.
func (m *ErrorLogMiddleware) write(r *http.Request, recorder *errorLogResponseWriter, requestBody loggedBody, duration time.Duration, extra ...any) {
	level := failureLevel(r, recorder.status)
	if len(extra) > 0 { // a panic, whatever status was already sent
		level = slog.LevelError
	}
	query := redactQuery(r.URL.RawQuery)
	params, _ := url.ParseQuery(query)

	const omitted = "[omitted: sensitive route]"
	request := omitted
	response := omitted
	sensitive := isSensitivePath(r.URL.Path)
	if !sensitive {
		request = redactBody(requestBody.data, r.Header.Get("Content-Type"))
	}
	// Error answers hold a message; a success answer cut short by a panic holds the data itself.
	if !sensitive || recorder.status >= http.StatusBadRequest {
		response = redactBody(recorder.body, recorder.Header().Get("Content-Type"))
	}

	args := []any{
		"method", r.Method,
		"path", RedactText(r.URL.Path),
		"query", query,
		"params", params,
		"headers", redactHeaders(r.Header),
		"status", recorder.status,
		"duration", duration,
		"remote_addr", r.RemoteAddr,
		"user_agent", RedactText(r.UserAgent()),
		"request_body", request,
		"request_body_truncated", requestBody.truncated,
		"response_body", response,
	}
	if requestBody.err != nil {
		args = append(args, "request_body_error", requestBody.err)
	}
	slog.Log(r.Context(), level, "API request failed", append(args, extra...)...)
}

// failureLevel keeps ERROR for failures of the server. A refused request is a WARN, or an INFO
// when the caller just was not signed in (expired pages, health checks, scanners).
func failureLevel(r *http.Request, status int) slog.Level {
	switch {
	case status >= http.StatusInternalServerError:
		return slog.LevelError
	case status == http.StatusUnauthorized && !triedToAuthenticate(r):
		return slog.LevelInfo
	default:
		return slog.LevelWarn
	}
}

// triedToAuthenticate reports whether a request carried a credential, so that wrong passwords,
// bad tokens and bad webhook signatures stay visible as warnings.
func triedToAuthenticate(r *http.Request) bool {
	return r.Header.Get("Authorization") != "" ||
		r.Header.Get("X-Gitlab-Token") != "" ||
		r.Header.Get("X-Hub-Signature-256") != "" ||
		r.URL.Query().Get("token") != "" ||
		(r.Method == http.MethodPost && isAuthPath(r.URL.Path))
}

// loggedBody is the start of a request body, not yet redacted.
type loggedBody struct {
	data      []byte
	truncated bool
	err       error
}

func readRequestBody(r *http.Request) loggedBody {
	if r.Body == nil {
		return loggedBody{}
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		r.Body = io.NopCloser(bytes.NewReader(nil))
		return loggedBody{err: err}
	}
	r.Body = io.NopCloser(bytes.NewReader(body))

	if len(body) <= maxLoggedRequestBodyBytes {
		return loggedBody{data: body}
	}
	return loggedBody{data: body[:maxLoggedRequestBodyBytes], truncated: true}
}

type errorLogResponseWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
	body        []byte // the start of the response, not yet redacted
}

func (w *errorLogResponseWriter) WriteHeader(status int) {
	if w.wroteHeader {
		return
	}
	w.status = status
	w.wroteHeader = true
	w.ResponseWriter.WriteHeader(status)
}

func (w *errorLogResponseWriter) Write(data []byte) (int, error) {
	w.wroteHeader = true // without WriteHeader, the first write sends a 200
	w.appendBody(data)
	return w.ResponseWriter.Write(data)
}

func (w *errorLogResponseWriter) appendBody(data []byte) {
	remaining := maxLoggedResponseBodyBytes - len(w.body)
	w.body = append(w.body, data[:min(len(data), remaining)]...)
}

func (w *errorLogResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *errorLogResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hijacker, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, fmt.Errorf("underlying ResponseWriter does not support hijacking")
	}
	return hijacker.Hijack()
}
