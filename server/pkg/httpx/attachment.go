package httpx

import (
	"net/http"
	"net/url"
	"strings"
)

// SetAttachment names the file a response downloads as. The name may be in any script: clients
// read filename* (RFC 5987), and very old ones the ASCII copy.
func SetAttachment(w http.ResponseWriter, filename string) {
	ascii := strings.Map(func(r rune) rune {
		if r < 0x20 || r > 0x7e || r == '"' || r == '\\' {
			return '_'
		}
		return r
	}, filename)
	escaped := strings.ReplaceAll(url.QueryEscape(filename), "+", "%20")
	w.Header().Set("Content-Disposition", `attachment; filename="`+ascii+`"; filename*=UTF-8''`+escaped)
}
