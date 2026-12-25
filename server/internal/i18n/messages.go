package i18n

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
)

//go:embed locales/*.json
var localeFiles embed.FS

// catalog is one language's texts by their Vietnamese original.
type catalog struct {
	text      map[string]string
	templates []template
}

// template recognises a text that was already formatted, e.g. "Mật khẩu cần ít nhất 8 ký tự".
type template struct {
	re  *regexp.Regexp
	out string
}

var verbRe = regexp.MustCompile(`%(?:\[(\d+)\])?[-+#0-9.]*[a-zA-Z]`)

var load = sync.OnceValue(func() map[string]*catalog {
	all := map[string]*catalog{}
	for _, lang := range Languages {
		data, err := localeFiles.ReadFile("locales/" + lang + ".json")
		if err != nil {
			continue // Vietnamese has no file
		}
		c := &catalog{}
		if err := json.Unmarshal(data, &c.text); err != nil {
			panic("i18n: locales/" + lang + ".json: " + err.Error())
		}
		ids := make([]string, 0, len(c.text))
		for id := range c.text {
			if verbRe.MatchString(id) {
				ids = append(ids, id)
			}
		}
		// The most specific template first.
		slices.SortFunc(ids, func(a, b string) int {
			if d := len(verbRe.ReplaceAllString(b, "")) - len(verbRe.ReplaceAllString(a, "")); d != 0 {
				return d
			}
			return strings.Compare(a, b)
		})
		for _, id := range ids {
			var re strings.Builder
			re.WriteString(`(?s)^`)
			last := 0
			for _, m := range verbRe.FindAllStringIndex(id, -1) {
				re.WriteString(regexp.QuoteMeta(id[last:m[0]]))
				if strings.HasSuffix(id[m[0]:m[1]], "d") {
					re.WriteString(`(-?\d+)`)
				} else {
					re.WriteString(`(.+?)`)
				}
				last = m[1]
			}
			re.WriteString(regexp.QuoteMeta(id[last:]) + `$`)
			c.templates = append(c.templates, template{regexp.MustCompile(re.String()), c.text[id]})
		}
		all[lang] = c
	}
	return all
})

// T is a text of the code in locale: vi is the Vietnamese original, formatted with args if given.
// A text nobody translated stays Vietnamese.
func T(locale, vi string, args ...any) string {
	if c := load()[Normalize(locale)]; c != nil {
		if v := c.text[vi]; v != "" {
			vi = v
		}
	}
	if len(args) == 0 {
		return vi
	}
	return fmt.Sprintf(vi, args...)
}

// Translate is T for a text that is already put together, such as an error message: it looks up
// the whole, then the templates, then the parts around ": ". What it does not know is kept.
func Translate(locale, text string) string {
	c := load()[Normalize(locale)]
	if c == nil {
		return text
	}
	return c.translate(text, 0)
}

func (c *catalog) translate(text string, depth int) string {
	if v := c.text[text]; v != "" {
		return v
	}
	if depth > 4 || text == "" {
		return text
	}
	for _, t := range c.templates {
		m := t.re.FindStringSubmatch(text)
		if m == nil {
			continue
		}
		next := 0
		return verbRe.ReplaceAllStringFunc(t.out, func(verb string) string {
			next++
			i := next
			if n := verbRe.FindStringSubmatch(verb)[1]; n != "" {
				i, _ = strconv.Atoi(n)
			}
			if i >= len(m) {
				return ""
			}
			return c.translate(m[i], depth+1)
		})
	}
	if head, tail, ok := strings.Cut(text, ": "); ok {
		if v := c.text[head+": "]; v != "" {
			return v + c.translate(tail, depth+1)
		}
		return c.translate(head, depth+1) + ": " + c.translate(tail, depth+1)
	}
	return text
}

type ctxKey struct{}

// WithLocale stores the language of the person asking.
func WithLocale(ctx context.Context, locale string) context.Context {
	return context.WithValue(ctx, ctxKey{}, Normalize(locale))
}

// FromContext is the language of the person asking; Default when the client did not say.
func FromContext(ctx context.Context) string {
	if l, ok := ctx.Value(ctxKey{}).(string); ok {
		return l
	}
	return Default
}

// FromHeader reads Accept-Language: the first supported language in it, or Default.
func FromHeader(h string) string {
	for _, part := range strings.Split(h, ",") {
		tag, _, _ := strings.Cut(part, ";")
		if l, ok := match(tag); ok {
			return l
		}
	}
	return Default
}
