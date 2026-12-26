package middleware

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

const redacted = "[REDACTED]"

// loggedHeaders are the only headers whose values are logged. Any other header is logged by name
// alone, so a new credential header stays out of the logs without a change here.
var loggedHeaders = map[string]bool{
	"Accept":            true,
	"Accept-Encoding":   true,
	"Accept-Language":   true,
	"Content-Encoding":  true,
	"Content-Length":    true,
	"Content-Type":      true,
	"Origin":            true,
	"User-Agent":        true,
	"X-Forwarded-For":   true,
	"X-Forwarded-Proto": true,
	"X-Github-Event":    true,
	"X-Gitlab-Event":    true,
	"X-Real-Ip":         true,
	"X-Request-Id":      true,
}

// A field is secret when its name, in lower case without "_" and "-", contains one of
// secretNameParts or equals one of secretNames.
var secretNameParts = []string{
	"password", "passwd", "secret", "token", "apikey", "credential", "cookie", "authorization",
	"signature", "privatekey", "setupcode", "codeverifier", "salary", "bank", "accountnumber",
	"accountholder", "uploadurl",
}

var secretNames = map[string]bool{
	"otp": true, "pin": true, "jwt": true, "iban": true, "qrurl": true,
	"pay": true, "hourlypay": true, "gross": true, "net": true,
}

// "code" is a task code in JSON bodies, but an authorization code in a query or a form.
var secretParamNames = map[string]bool{"code": true, "key": true, "auth": true}

var (
	// Kairso API keys, refresh tokens and authorization codes (ksk_, ksr_, kac_), and JWTs.
	tokenRe  = regexp.MustCompile(`\bk[a-z]{2}_[A-Za-z0-9_\-]{8,}|\beyJ[A-Za-z0-9_\-]+(?:\.[A-Za-z0-9_\-]*)*`)
	bearerRe = regexp.MustCompile(`(?i)\b(bearer|basic)\s+[^\s",;]+`)
	// The token in the address of a public project board: API path and web page.
	boardRe = regexp.MustCompile(`(?i)(/public/+projects/+|://[^/\s"]+/f/+)[^/?#\s"]+`)
	// Parameters of a URL inside a longer text.
	urlParamRe = regexp.MustCompile(`([?&;#])([^=&;#?\s"]+)=([^&;#\s"]*)`)
)

func isSecretName(name string) bool {
	name = strings.NewReplacer("_", "", "-", "").Replace(strings.ToLower(name))
	if secretNames[name] {
		return true
	}
	for _, part := range secretNameParts {
		if strings.Contains(name, part) {
			return true
		}
	}
	return false
}

func isSecretParam(name string) bool {
	return isSecretName(name) || secretParamNames[strings.ToLower(name)]
}

// RedactText removes credentials that are recognizable by their shape.
func RedactText(s string) string {
	s = bearerRe.ReplaceAllString(s, "$1 "+redacted)
	s = tokenRe.ReplaceAllString(s, redacted)
	s = boardRe.ReplaceAllString(s, "${1}"+redacted)
	return urlParamRe.ReplaceAllStringFunc(s, func(m string) string {
		g := urlParamRe.FindStringSubmatch(m)
		if !isSecretParam(g[2]) {
			return m
		}
		return g[1] + g[2] + "=" + redacted
	})
}

func redactHeaders(h http.Header) map[string][]string {
	out := make(map[string][]string, len(h))
	for name, values := range h {
		if !loggedHeaders[http.CanonicalHeaderKey(name)] {
			out[name] = []string{redacted}
			continue
		}
		safe := make([]string, len(values))
		for i, v := range values {
			safe[i] = RedactText(v)
		}
		out[name] = safe
	}
	return out
}

// redactQuery cleans a query string or a form body, keeping the order of the pairs.
func redactQuery(raw string) string {
	if raw == "" {
		return ""
	}
	pairs := strings.Split(raw, "&")
	for i, pair := range pairs {
		rawName, rawValue, found := strings.Cut(pair, "=")
		if !found {
			// A lone word may be the secret itself.
			if pair != "" {
				pairs[i] = redacted
			}
			continue
		}
		name, nameErr := url.QueryUnescape(rawName)
		value, valueErr := url.QueryUnescape(rawValue)
		if nameErr != nil || valueErr != nil || isSecretParam(name) {
			pairs[i] = RedactText(rawName) + "=" + redacted
			continue
		}
		if safe := redactValue(value); safe != value {
			pairs[i] = RedactText(rawName) + "=" + url.QueryEscape(safe)
		}
	}
	return strings.Join(pairs, "&")
}

// redactValue cleans a string value, which may itself hold a JSON document.
func redactValue(s string) string {
	if looksLikeJSON([]byte(s)) {
		return redactJSON([]byte(s))
	}
	return RedactText(s)
}

func looksLikeJSON(b []byte) bool {
	b = bytes.TrimSpace(b)
	return len(b) > 0 && (b[0] == '{' || b[0] == '[')
}

// redactBody makes a body safe to log. The body may be cut at any byte. What is neither JSON nor
// a form cannot be checked field by field, so only its size is logged.
func redactBody(body []byte, contentType string) string {
	if len(bytes.TrimSpace(body)) == 0 {
		return ""
	}
	// Handlers do not check the content type, so the body itself decides whether it is JSON.
	if looksLikeJSON(body) {
		return redactJSON(body)
	}
	mediaType, _, _ := mime.ParseMediaType(contentType)
	if mediaType == "application/x-www-form-urlencoded" {
		return redactQuery(string(body))
	}
	return fmt.Sprintf("[%d bytes of non-JSON body omitted]", len(body))
}

// redactJSON rewrites a JSON document with the secret fields replaced. It copies token by token
// and stops at the first incomplete or invalid one, so nothing it could not parse gets out.
func redactJSON(body []byte) string {
	const stopped = "…[incomplete or invalid JSON]"
	type level struct {
		object  bool
		isValue bool // in an object: the next token is a value, not a name
		count   int
	}
	var (
		out   strings.Builder
		stack []level
		dec   = json.NewDecoder(bytes.NewReader(body))
	)
	dec.UseNumber()
	for {
		tok, err := dec.Token()
		if err != nil {
			return out.String() + stopped
		}
		if d, ok := tok.(json.Delim); ok && (d == '}' || d == ']') {
			out.WriteString(d.String())
			stack = stack[:len(stack)-1]
			if len(stack) == 0 {
				return out.String()
			}
			continue
		}

		if len(stack) > 0 {
			top := &stack[len(stack)-1]
			if top.object && !top.isValue {
				name, _ := tok.(string)
				if top.count > 0 {
					out.WriteByte(',')
				}
				top.count++
				out.WriteString(jsonString(RedactText(name)) + ":")
				if !isSecretName(name) {
					top.isValue = true
					continue
				}
				out.WriteString(jsonString(redacted))
				var skipped json.RawMessage
				if err := dec.Decode(&skipped); err != nil {
					return out.String() + stopped
				}
				continue
			}
			if !top.object && top.count > 0 {
				out.WriteByte(',')
			}
			if !top.object {
				top.count++
			}
			top.isValue = false
		}

		switch v := tok.(type) {
		case json.Delim:
			out.WriteString(v.String())
			stack = append(stack, level{object: v == '{'})
		case string:
			out.WriteString(jsonString(redactValue(v)))
		case json.Number:
			out.WriteString(v.String())
		case bool:
			fmt.Fprintf(&out, "%t", v)
		default:
			out.WriteString("null")
		}
	}
}

func jsonString(s string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s) // a string always encodes
	return strings.TrimSuffix(b.String(), "\n")
}

// isAuthPath reports the sign-in and OAuth routes, where the body is the credential.
func isAuthPath(path string) bool {
	path = apiPath(path)
	return strings.HasPrefix(path, "/v1/auth/") || strings.HasPrefix(path, "/v1/oauth/") ||
		strings.HasPrefix(path, "/oauth/")
}

// isSensitivePath reports the routes whose request bodies are never logged: credentials, pay and
// bank accounts (plain names there, such as "amount", are private too), and webhooks, whose
// addresses often hold a key.
func isSensitivePath(path string) bool {
	if isAuthPath(path) {
		return true
	}
	path = apiPath(path)
	for _, prefix := range []string{"/v1/users/me/api-keys", "/v1/devices", "/public/telemetry/"} {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	if strings.HasPrefix(path, "/v1/workspaces/") {
		for _, segment := range strings.Split(path, "/") {
			switch segment {
			case "payroll", "bank-accounts", "webhooks":
				return true
			}
		}
	}
	return false
}

func apiPath(path string) string {
	return strings.TrimPrefix(strings.ToLower(path), "/api")
}
