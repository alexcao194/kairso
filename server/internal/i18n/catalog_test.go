package i18n

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

var vietnamese = regexp.MustCompile(`[àáảãạăằắẳẵặâầấẩẫậđèéẻẽẹêềếểễệìíỉĩịòóỏõọôồốổỗộơờớởỡợùúủũụưừứửữựỳýỷỹỵÀÁẢÃẠĂẰẮẲẴẶÂẦẤẨẪẬĐÈÉẺẼẸÊỀẾỂỄỆÌÍỈĨỊÒÓỎÕỌÔỒỐỔỖỘƠỜỚỞỠỢÙÚỦŨỤƯỪỨỬỮỰỲÝỶỸỴ]`)

// Vietnamese that is data rather than text shown to people: number words, search synonyms, and
// Vietnamese-only documents and descriptions for AI assistants.
var skipFiles = []string{
	"internal/features/quote/money.go", "internal/features/quote/admin_excel.go", "pkg/currency/",
	"internal/features/mcp/", "internal/config/", "docs/",
}

// Labels in tables without Vietnamese letters, which look like any other word to the scan.
var abbreviations = []string{"Backlog", "CK", "CK (%)", "MST", "SL", "STK", "V/v"}

// Words the code looks for in Jira's data or in its own messages, never shown.
var keywords = []string{"bắt buộc", "nhiệm vụ con", "sử thi", "tối đa"}

// messageIDs finds every text the server may show: string literals in Vietnamese, and the
// literals given to T, tr and t.
func messageIDs(t *testing.T) []string {
	t.Helper()
	root := filepath.Join("..", "..")
	ids := map[string]bool{}
	for _, a := range abbreviations {
		ids[a] = true
	}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if d.IsDir() || !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") ||
			slices.ContainsFunc(skipFiles, func(p string) bool { return strings.HasPrefix(rel, p) }) {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		text := func(e ast.Expr) string {
			if l, ok := e.(*ast.BasicLit); ok && l.Kind == token.STRING {
				s, _ := strconv.Unquote(l.Value)
				return strings.TrimPrefix(s, "%w: ")
			}
			return ""
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.ImportSpec, *ast.Field:
				_, isImport := n.(*ast.ImportSpec)
				return !isImport
			case *ast.BasicLit:
				if s := text(n); utf8.RuneCountInString(s) > 1 && vietnamese.MatchString(s) {
					ids[s] = true
				}
			case *ast.CallExpr:
				name := ""
				switch f := n.Fun.(type) {
				case *ast.Ident:
					name = f.Name
				case *ast.SelectorExpr:
					name = f.Sel.Name
				}
				if name == "t" || name == "T" || name == "tr" {
					for _, a := range n.Args {
						if s := text(a); s != "" && !IsSupported(s) {
							ids[s] = true
						}
					}
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range keywords {
		delete(ids, k)
	}
	out := make([]string, 0, len(ids))
	for id := range ids {
		out = append(out, id)
	}
	slices.Sort(out)
	return out
}

var placeholderRe = regexp.MustCompile(`\{\w+\}`)

func verbs(s string) []string {
	out := placeholderRe.FindAllString(s, -1)
	for _, v := range verbRe.FindAllStringSubmatch(strings.ReplaceAll(s, "%%", ""), -1) {
		out = append(out, "%"+v[0][len(v[0])-1:])
	}
	slices.Sort(out)
	return out
}

// Every language has every text, with the same placeholders. KAIRSO_I18N_IDS=file writes the
// list of texts there, to translate.
func TestCatalogs(t *testing.T) {
	ids := messageIDs(t)
	if out := os.Getenv("KAIRSO_I18N_IDS"); out != "" {
		data, _ := json.MarshalIndent(ids, "", "  ")
		if err := os.WriteFile(out, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, lang := range Languages[1:] {
		c := load()[lang]
		if c == nil {
			t.Errorf("%s: no catalog", lang)
			continue
		}
		for _, id := range ids {
			switch v := c.text[id]; {
			case v == "":
				t.Errorf("%s: missing %q", lang, id)
			case !slices.Equal(verbs(id), verbs(v)):
				t.Errorf("%s: placeholders of %q differ: %q", lang, id, v)
			}
		}
		for id := range c.text {
			if !slices.Contains(ids, id) {
				t.Errorf("%s: %q is no longer in the code", lang, id)
			}
		}
	}
}
