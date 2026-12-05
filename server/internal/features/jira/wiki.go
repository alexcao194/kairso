package jira

import (
	"fmt"
	"regexp"
	"strings"
)

// Jira stores descriptions and comments in its wiki markup (the CSV export and REST API v2 both
// return it). wikiToMarkdown converts what Kairso's Markdown can show; markdownToWiki goes back
// for the export. Neither aims to be complete: anything unknown passes through as text.

var (
	reWikiHeading  = regexp.MustCompile(`^h([1-6])\.\s+(.*)$`)
	reWikiList     = regexp.MustCompile(`^([*#-]+)\s+(.*)$`)
	reWikiCodeOpen = regexp.MustCompile(`^\s*\{(code|noformat)(?::([^}]*))?\}(.*)$`)
	reWikiQuote    = regexp.MustCompile(`^\s*\{quote\}(.*)$`)
	reWikiPanel    = regexp.MustCompile(`\{(panel|color|section|column|expand)(:[^}]*)?\}`)
	reWikiMono     = regexp.MustCompile(`\{\{(.+?)\}\}`)
	reWikiLink     = regexp.MustCompile(`\[([^\[\]|]*?)\|([^\[\]]+?)\]`)
	reWikiBareLink = regexp.MustCompile(`\[((?:https?|mailto|ftp):[^\[\]\s]+)\]`)
	reWikiMention  = regexp.MustCompile(`\[~(?:accountid:)?([^\]]+)\]`)
	reWikiAttLink  = regexp.MustCompile(`\[\^([^\]]+)\]`)
	reWikiImage    = regexp.MustCompile(`!([^!\s|][^!|\n]*?)(?:\|[^!\n]*)?!`)
	reWikiBold     = regexp.MustCompile(`(^|[^\w*])\*([^*\s](?:[^*\n]*?[^*\s])?)\*($|[^\w*])`)
	reWikiItalic   = regexp.MustCompile(`(^|[^\w_])_([^_\s](?:[^_\n]*?[^_\s])?)_($|[^\w_])`)
	reWikiStrike   = regexp.MustCompile(`(^|[^\w-])-([^-\s](?:[^-\n]*?[^-\s])?)-($|[^\w-])`)
	reWikiUnder    = regexp.MustCompile(`(^|[^\w+])\+([^+\s](?:[^+\n]*?[^+\s])?)\+($|[^\w+])`)
	reWikiCite     = regexp.MustCompile(`\?\?(.+?)\?\?`)
	reWikiBreak    = regexp.MustCompile(`\\\\\s*`)
)

// wikiToMarkdown converts Jira wiki markup to Markdown. names resolves user mentions
// ([~accountid:…] / [~name]) to display names; unknown ones keep the raw ID.
func wikiToMarkdown(s string, names func(string) string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	if strings.TrimSpace(s) == "" {
		return ""
	}
	lines := strings.Split(s, "\n")
	var out []string
	inCode := "" // "code" or "noformat" while inside such a block
	inQuote := false
	tableHeaderDone := false

	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if inCode != "" {
			end := "{" + inCode + "}"
			if idx := strings.Index(line, end); idx >= 0 {
				if before := line[:idx]; strings.TrimSpace(before) != "" {
					out = append(out, before)
				}
				out = append(out, "```")
				inCode = ""
				if rest := strings.TrimSpace(line[idx+len(end):]); rest != "" {
					out = append(out, wikiInline(rest, names))
				}
				continue
			}
			out = append(out, line)
			continue
		}
		if m := reWikiCodeOpen.FindStringSubmatch(line); m != nil {
			lang := ""
			if m[1] == "code" && m[2] != "" {
				// {code:java} or {code:title=x|language=go}
				for _, part := range strings.Split(m[2], "|") {
					if k, v, ok := strings.Cut(part, "="); ok {
						if strings.EqualFold(strings.TrimSpace(k), "language") || strings.EqualFold(strings.TrimSpace(k), "lang") {
							lang = strings.TrimSpace(v)
						}
					} else if !strings.Contains(part, "=") {
						lang = strings.TrimSpace(part)
					}
				}
			}
			out = append(out, "```"+lang)
			rest := m[3]
			end := "{" + m[1] + "}"
			if idx := strings.Index(rest, end); idx >= 0 { // one-line block
				out = append(out, rest[:idx], "```")
				continue
			}
			if strings.TrimSpace(rest) != "" {
				out = append(out, rest)
			}
			inCode = m[1]
			continue
		}
		if m := reWikiQuote.FindStringSubmatch(line); m != nil {
			rest := m[1]
			if idx := strings.Index(rest, "{quote}"); idx >= 0 { // one-line quote
				out = append(out, "> "+wikiInline(rest[:idx], names))
				continue
			}
			inQuote = !inQuote
			if strings.TrimSpace(rest) != "" {
				out = append(out, "> "+wikiInline(rest, names))
			}
			continue
		}
		if inQuote {
			if idx := strings.Index(line, "{quote}"); idx >= 0 {
				if before := strings.TrimSpace(line[:idx]); before != "" {
					out = append(out, "> "+wikiInline(before, names))
				}
				inQuote = false
				continue
			}
			out = append(out, "> "+wikiBlockLine(line, names, &tableHeaderDone))
			continue
		}
		out = append(out, wikiBlockLine(line, names, &tableHeaderDone))
	}
	if inCode != "" {
		out = append(out, "```")
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// wikiBlockLine converts one line outside code blocks: headings, lists, tables, rules.
func wikiBlockLine(line string, names func(string) string, tableHeaderDone *bool) string {
	trim := strings.TrimSpace(line)
	if !strings.HasPrefix(trim, "|") {
		*tableHeaderDone = false
	}
	switch {
	case trim == "----" || trim == "---":
		return "---"
	case strings.HasPrefix(trim, "bq. "):
		return "> " + wikiInline(strings.TrimPrefix(trim, "bq. "), names)
	case strings.HasPrefix(trim, "||"):
		cells := splitTableRow(strings.Trim(trim, "|"), "||")
		row := "| " + strings.Join(inlineAll(cells, names), " | ") + " |"
		*tableHeaderDone = true
		return row + "\n|" + strings.Repeat(" --- |", len(cells))
	case strings.HasPrefix(trim, "|"):
		cells := splitTableRow(strings.Trim(trim, "|"), "|")
		row := "| " + strings.Join(inlineAll(cells, names), " | ") + " |"
		if !*tableHeaderDone {
			// Markdown tables need a header row; give the first row an empty one.
			*tableHeaderDone = true
			return "|" + strings.Repeat("   |", len(cells)) + "\n|" + strings.Repeat(" --- |", len(cells)) + "\n" + row
		}
		return row
	}
	if m := reWikiHeading.FindStringSubmatch(trim); m != nil {
		return strings.Repeat("#", int(m[1][0]-'0')) + " " + wikiInline(m[2], names)
	}
	if m := reWikiList.FindStringSubmatch(trim); m != nil && !(len(m[1]) == 1 && m[1] == "-" && strings.HasPrefix(m[2], "-")) {
		depth := len(m[1])
		marker := "-"
		if m[1][depth-1] == '#' {
			marker = "1."
		}
		return strings.Repeat("  ", depth-1) + marker + " " + wikiInline(m[2], names)
	}
	return wikiInline(line, names)
}

func splitTableRow(s, sep string) []string {
	parts := strings.Split(s, sep)
	for i := range parts {
		parts[i] = strings.TrimSpace(strings.Trim(parts[i], "|"))
	}
	return parts
}

func inlineAll(cells []string, names func(string) string) []string {
	out := make([]string, len(cells))
	for i, c := range cells {
		out[i] = strings.ReplaceAll(wikiInline(c, names), "|", `\|`)
	}
	return out
}

// wikiInline converts inline markup: emphasis, monospace, links, mentions, images.
func wikiInline(s string, names func(string) string) string {
	if s == "" {
		return s
	}
	// Monospace first, and keep it out of the emphasis rules.
	var codes []string
	s = reWikiMono.ReplaceAllStringFunc(s, func(m string) string {
		codes = append(codes, "`"+reWikiMono.FindStringSubmatch(m)[1]+"`")
		return fmt.Sprintf("\x00%d\x00", len(codes)-1)
	})
	s = reWikiPanel.ReplaceAllString(s, "")
	s = reWikiMention.ReplaceAllStringFunc(s, func(m string) string {
		id := reWikiMention.FindStringSubmatch(m)[1]
		if names != nil {
			if n := names(id); n != "" {
				return "@" + n
			}
		}
		return "@" + id
	})
	s = reWikiAttLink.ReplaceAllString(s, "`$1`")
	s = reWikiImage.ReplaceAllStringFunc(s, func(m string) string {
		src := strings.TrimSpace(reWikiImage.FindStringSubmatch(m)[1])
		if strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") {
			return "![](" + src + ")"
		}
		// An attached image: the importer swaps the reference for the uploaded file's URL.
		return "![" + src + "](" + attachmentRef(src) + ")"
	})
	var links []string
	hold := func(md string) string {
		links = append(links, md)
		return fmt.Sprintf("\x01%d\x01", len(links)-1)
	}
	s = reWikiLink.ReplaceAllStringFunc(s, func(m string) string {
		p := reWikiLink.FindStringSubmatch(m)
		text, href := strings.TrimSpace(p[1]), strings.TrimSpace(p[2])
		if text == "" {
			text = href
		}
		return hold("[" + text + "](" + href + ")")
	})
	s = reWikiBareLink.ReplaceAllStringFunc(s, func(m string) string {
		return hold("<" + reWikiBareLink.FindStringSubmatch(m)[1] + ">")
	})
	for _, rule := range []struct {
		re   *regexp.Regexp
		repl string
	}{
		{reWikiBold, "$1**$2**$3"},
		{reWikiItalic, "$1*$2*$3"},
		{reWikiStrike, "$1~~$2~~$3"},
		{reWikiUnder, "$1$2$3"},
	} {
		// A match eats the character after it, so adjacent spans need a second pass.
		for range 3 {
			next := rule.re.ReplaceAllString(s, rule.repl)
			if next == s {
				break
			}
			s = next
		}
	}
	s = reWikiCite.ReplaceAllString(s, "*$1*")
	s = reWikiBreak.ReplaceAllString(s, "  \n")
	for i, l := range links {
		s = strings.Replace(s, fmt.Sprintf("\x01%d\x01", i), l, 1)
	}
	for i, c := range codes {
		s = strings.Replace(s, fmt.Sprintf("\x00%d\x00", i), c, 1)
	}
	return s
}

const attachmentScheme = "jira-attachment:"

func attachmentRef(name string) string {
	return attachmentScheme + strings.ReplaceAll(name, " ", "%20")
}

// resolveAttachmentRefs swaps image references to Jira attachments for where the files are: as
// images when they were copied into Kairso (asImage), else as links to Jira, which needs a sign-in
// to show them. Images with no known file become their file name.
func resolveAttachmentRefs(md string, urls map[string]string, asImage bool) string {
	if !strings.Contains(md, attachmentScheme) {
		return md
	}
	re := regexp.MustCompile(`!\[([^\]]*)\]\(` + regexp.QuoteMeta(attachmentScheme) + `([^)]*)\)`)
	return re.ReplaceAllStringFunc(md, func(m string) string {
		p := re.FindStringSubmatch(m)
		name := strings.ReplaceAll(p[2], "%20", " ")
		if u, ok := urls[name]; ok {
			if asImage {
				return "![" + p[1] + "](" + u + ")"
			}
			return "[" + name + "](" + u + ")"
		}
		return "`" + name + "`"
	})
}

var (
	reMdFence     = regexp.MustCompile("^\\s*```\\s*([\\w+-]*)\\s*$")
	reMdHeading   = regexp.MustCompile(`^(#{1,6})\s+(.*)$`)
	reMdList      = regexp.MustCompile(`^(\s*)([-*+]|\d+[.)])\s+(.*)$`)
	reMdTableSep  = regexp.MustCompile(`^\s*\|?\s*:?-{3,}:?\s*(\|\s*:?-{3,}:?\s*)*\|?\s*$`)
	reMdImage     = regexp.MustCompile(`!\[([^\]]*)\]\(([^)\s]+)[^)]*\)`)
	reMdLink      = regexp.MustCompile(`\[([^\]]+)\]\(([^)\s]+)[^)]*\)`)
	reMdAutoLink  = regexp.MustCompile(`<((?:https?|mailto):[^>\s]+)>`)
	reMdCode      = regexp.MustCompile("`([^`\n]+)`")
	reMdBold      = regexp.MustCompile(`(\*\*|__)([^\s*_](?:.*?[^\s*_])?)(\*\*|__)`)
	reMdItalic    = regexp.MustCompile(`(^|[^\w*])\*([^*\s](?:[^*\n]*?[^*\s])?)\*($|[^\w*])`)
	reMdStrike    = regexp.MustCompile(`~~(.+?)~~`)
	reMdMentionTk = regexp.MustCompile(`@\[([^\]]+)\]\([^)]+\)`)
)

// markdownToWiki converts Kairso Markdown (descriptions, comments) to Jira wiki markup.
func markdownToWiki(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	if strings.TrimSpace(s) == "" {
		return ""
	}
	lines := strings.Split(s, "\n")
	var out []string
	inCode := false
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if m := reMdFence.FindStringSubmatch(line); m != nil {
			if inCode {
				out = append(out, "{code}")
				inCode = false
			} else {
				if m[1] != "" {
					out = append(out, "{code:"+m[1]+"}")
				} else {
					out = append(out, "{code}")
				}
				inCode = true
			}
			continue
		}
		if inCode {
			out = append(out, line)
			continue
		}
		trim := strings.TrimSpace(line)
		// A table: header row followed by a |---| row.
		if strings.HasPrefix(trim, "|") && i+1 < len(lines) && reMdTableSep.MatchString(lines[i+1]) {
			cells := splitTableRow(strings.Trim(trim, "|"), "|")
			out = append(out, "||"+strings.Join(mdInlineAll(cells), "||")+"||")
			i++
			continue
		}
		if strings.HasPrefix(trim, "|") && strings.HasSuffix(trim, "|") {
			cells := splitTableRow(strings.Trim(trim, "|"), "|")
			out = append(out, "|"+strings.Join(mdInlineAll(cells), "|")+"|")
			continue
		}
		if trim == "---" || trim == "***" || trim == "___" {
			out = append(out, "----")
			continue
		}
		if m := reMdHeading.FindStringSubmatch(trim); m != nil {
			out = append(out, fmt.Sprintf("h%d. %s", len(m[1]), mdInline(m[2])))
			continue
		}
		if strings.HasPrefix(trim, ">") {
			out = append(out, "bq. "+mdInline(strings.TrimSpace(strings.TrimPrefix(trim, ">"))))
			continue
		}
		if m := reMdList.FindStringSubmatch(line); m != nil {
			depth := len(strings.ReplaceAll(m[1], "\t", "  "))/2 + 1
			marker := "*"
			if m[2][0] >= '0' && m[2][0] <= '9' {
				marker = "#"
			}
			out = append(out, strings.Repeat(marker, depth)+" "+mdInline(m[3]))
			continue
		}
		out = append(out, mdInline(strings.TrimSuffix(line, "  ")))
	}
	if inCode {
		out = append(out, "{code}")
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

func mdInlineAll(cells []string) []string {
	out := make([]string, len(cells))
	for i, c := range cells {
		out[i] = mdInline(strings.ReplaceAll(c, `\|`, "|"))
	}
	return out
}

func mdInline(s string) string {
	var held []string
	hold := func(v string) string {
		held = append(held, v)
		return fmt.Sprintf("\x00%d\x00", len(held)-1)
	}
	s = reMdCode.ReplaceAllStringFunc(s, func(m string) string { return hold("{{" + reMdCode.FindStringSubmatch(m)[1] + "}}") })
	s = reMdMentionTk.ReplaceAllString(s, "@$1")
	s = reMdImage.ReplaceAllStringFunc(s, func(m string) string { return hold("!" + reMdImage.FindStringSubmatch(m)[2] + "!") })
	s = reMdLink.ReplaceAllStringFunc(s, func(m string) string {
		p := reMdLink.FindStringSubmatch(m)
		return hold("[" + p[1] + "|" + p[2] + "]")
	})
	s = reMdAutoLink.ReplaceAllStringFunc(s, func(m string) string { return hold("[" + reMdAutoLink.FindStringSubmatch(m)[1] + "]") })
	// Bold goes through a placeholder so the italic rule does not see its asterisks.
	s = reMdBold.ReplaceAllStringFunc(s, func(m string) string { return hold("*" + reMdBold.FindStringSubmatch(m)[2] + "*") })
	for range 3 {
		next := reMdItalic.ReplaceAllString(s, "${1}_${2}_${3}")
		if next == s {
			break
		}
		s = next
	}
	s = reMdStrike.ReplaceAllString(s, "-$1-")
	// Placeholders may nest (a link inside bold), so resolve from the last one held.
	for i := len(held) - 1; i >= 0; i-- {
		s = strings.Replace(s, fmt.Sprintf("\x00%d\x00", i), held[i], 1)
	}
	return s
}
