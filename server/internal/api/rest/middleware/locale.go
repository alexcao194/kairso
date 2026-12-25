package middleware

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"strings"

	"github.com/alexcao194/kairso/internal/i18n"
)

// Locale reads the caller's language (Accept-Language) into the context and answers errors in
// it. The code writes its messages in Vietnamese; this is the one place that translates them.
func Locale(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lang := i18n.FromHeader(r.Header.Get("Accept-Language"))
		r = r.WithContext(i18n.WithLocale(r.Context(), lang))
		if lang == i18n.Default {
			next.ServeHTTP(w, r)
			return
		}
		lw := &localeWriter{ResponseWriter: w, lang: lang}
		next.ServeHTTP(lw, r)
		lw.finish()
	})
}

// localeWriter holds back JSON error bodies to translate their "error" field.
type localeWriter struct {
	http.ResponseWriter
	lang   string
	status int
	held   bool
	body   bytes.Buffer
}

func (w *localeWriter) WriteHeader(status int) {
	if w.status != 0 {
		return
	}
	w.status = status
	if status >= 400 && strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") {
		w.held = true
		return
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *localeWriter) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	if w.held {
		return w.body.Write(p)
	}
	return w.ResponseWriter.Write(p)
}

func (w *localeWriter) finish() {
	if !w.held {
		return
	}
	out := w.body.Bytes()
	var fields map[string]json.RawMessage
	var msg string
	if json.Unmarshal(out, &fields) == nil && json.Unmarshal(fields["error"], &msg) == nil {
		if text := i18n.Translate(w.lang, msg); text != msg {
			fields["error"], _ = json.Marshal(text)
			if b, err := json.Marshal(fields); err == nil {
				out = append(b, '\n')
			}
		}
	}
	w.Header().Del("Content-Length")
	w.ResponseWriter.WriteHeader(w.status)
	_, _ = w.ResponseWriter.Write(out)
}

func (w *localeWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *localeWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return http.NewResponseController(w.ResponseWriter).Hijack()
}
