package docpdf

import (
	"strings"

	"github.com/go-pdf/fpdf"
)

const fallbackName = "cjk"

// pen is fpdf writing Chinese, Japanese and Korean in a second font, since the serif family has
// none of those characters. Other text goes to fpdf untouched.
type pen struct {
	*fpdf.Fpdf
	fallback []byte // nil: no such font on the server
	added    bool
	style    string
	size     float64
}

func isCJK(r rune) bool {
	return r >= 0x1100 && r <= 0x11FF || r >= 0x2E80 && r <= 0x9FFF || r >= 0xAC00 && r <= 0xD7AF ||
		r >= 0xF900 && r <= 0xFAFF || r >= 0xFF00 && r <= 0xFFEF
}

func (p *pen) SetFont(family, style string, size float64) {
	p.style, p.size = style, size
	p.Fpdf.SetFont(family, style, size)
}

func (p *pen) mixed(s string) bool { return p.fallback != nil && strings.ContainsFunc(s, isCJK) }

// segments calls fn for each stretch of s with the font that has its characters selected.
func (p *pen) segments(s string, fn func(seg string)) {
	if !p.added {
		p.added = true
		for _, style := range []string{"", "B", "I", "BI"} {
			p.AddUTF8FontFromBytes(fallbackName, style, p.fallback)
		}
	}
	runes := []rune(s)
	for i := 0; i < len(runes); {
		j, cjk := i+1, isCJK(runes[i])
		for j < len(runes) && isCJK(runes[j]) == cjk {
			j++
		}
		if cjk {
			p.Fpdf.SetFont(fallbackName, p.style, p.size)
		} else {
			p.Fpdf.SetFont(fontName, p.style, p.size)
		}
		fn(string(runes[i:j]))
		i = j
	}
	p.Fpdf.SetFont(fontName, p.style, p.size)
}

func (p *pen) GetStringWidth(s string) float64 {
	if !p.mixed(s) {
		return p.Fpdf.GetStringWidth(s)
	}
	w := 0.0
	p.segments(s, func(seg string) { w += p.Fpdf.GetStringWidth(seg) })
	return w
}

func (p *pen) Text(x, y float64, s string) {
	if !p.mixed(s) {
		p.Fpdf.Text(x, y, s)
		return
	}
	p.segments(s, func(seg string) {
		p.Fpdf.Text(x, y, seg)
		x += p.Fpdf.GetStringWidth(seg)
	})
}

// tokens cuts a line where it may wrap: after spaces and around CJK characters.
func tokens(s string) []string {
	var out []string
	start := 0
	runes := []rune(s)
	for i := 1; i < len(runes); i++ {
		closing := strings.ContainsRune("、。，．：；！？）」』】〉》…", runes[i])
		opening := strings.ContainsRune("（「『【〈《", runes[i-1])
		if !closing && !opening && (runes[i-1] == ' ' || isCJK(runes[i-1]) || isCJK(runes[i])) {
			out = append(out, string(runes[start:i]))
			start = i
		}
	}
	return append(out, string(runes[start:]))
}

func (p *pen) SplitText(s string, w float64) []string {
	if !p.mixed(s) {
		return p.Fpdf.SplitText(s, w)
	}
	var lines []string
	line, used := "", 0.0
	for _, t := range tokens(s) {
		tw := p.GetStringWidth(t)
		if line != "" && used+p.GetStringWidth(strings.TrimRight(t, " ")) > w {
			lines = append(lines, strings.TrimRight(line, " "))
			line, used = "", 0
		}
		line += t
		used += tw
	}
	return append(lines, strings.TrimRight(line, " "))
}

func (p *pen) CellFormat(w, h float64, s, border string, ln int, align string, fill bool, link int, linkStr string) {
	if !p.mixed(s) {
		p.Fpdf.CellFormat(w, h, s, border, ln, align, fill, link, linkStr)
		return
	}
	left, _, right, _ := p.GetMargins()
	x := p.GetX()
	if w == 0 {
		pw, _ := p.GetPageSize()
		w = pw - right - x
	}
	p.Fpdf.CellFormat(w, h, "", border, 0, align, fill, link, linkStr) // may start a new page
	y, tw := p.GetY(), p.GetStringWidth(s)
	switch {
	case strings.Contains(align, "R"):
		p.SetX(x + w - tw)
	case strings.Contains(align, "C"):
		p.SetX(x + (w-tw)/2)
	default:
		p.SetX(x)
	}
	p.segments(s, func(seg string) { p.Fpdf.CellFormat(p.Fpdf.GetStringWidth(seg), h, seg, "", 0, "L", false, 0, "") })
	switch ln {
	case 1:
		p.SetXY(left, y+h)
	case 2:
		p.SetXY(x, y+h)
	default:
		p.SetXY(x+w, y)
	}
}

func (p *pen) MultiCell(w, h float64, s, border, align string, fill bool) {
	if !p.mixed(s) {
		p.Fpdf.MultiCell(w, h, s, border, align, fill)
		return
	}
	left, _, right, _ := p.GetMargins()
	if w == 0 {
		pw, _ := p.GetPageSize()
		w = pw - right - p.GetX()
	}
	for _, para := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		for _, line := range p.SplitText(para, w) {
			p.CellFormat(w, h, line, "", 2, align, fill, 0, "")
		}
	}
	p.SetX(left)
}

func (p *pen) Write(h float64, s string) {
	if !p.mixed(s) {
		p.Fpdf.Write(h, s)
		return
	}
	left, _, right, _ := p.GetMargins()
	pw, _ := p.GetPageSize()
	for i, para := range strings.Split(s, "\n") {
		if i > 0 {
			p.Ln(h)
		}
		line, start := "", p.GetX()
		flush := func() {
			if line != "" {
				p.CellFormat(p.GetStringWidth(line), h, line, "", 0, "L", false, 0, "")
			}
			line = ""
		}
		for _, t := range tokens(para) {
			if start+p.GetStringWidth(line+strings.TrimRight(t, " ")) > pw-right && start+p.GetStringWidth(line) > left {
				flush()
				p.Ln(h)
				start = p.GetX()
			}
			line += t
		}
		flush()
	}
}
