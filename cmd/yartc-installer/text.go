package main

import (
	"strings"
	"unicode/utf8"
)

// span is a run of text in one SGR style ("" is the default style).
type span struct {
	style string
	text  string
}

// parseANSI splits text painted with SGR sequences into spans. Other escape
// sequences carry no text and are dropped: the screen positions the cursor
// itself.
func parseANSI(s string) []span {
	var spans []span
	var style []string
	var text strings.Builder
	flush := func() {
		if text.Len() > 0 {
			spans = append(spans, span{strings.Join(style, ";"), text.String()})
			text.Reset()
		}
	}
	for i := 0; i < len(s); {
		if s[i] != 0x1b {
			r, size := utf8.DecodeRuneInString(s[i:])
			switch {
			case r == '\t':
				text.WriteString("    ")
			case r == '\r' || r < 0x20 && r != '\n':
			default:
				text.WriteRune(r)
			}
			i += size
			continue
		}
		// ESC [ params final
		j := i + 1
		if j < len(s) && s[j] == '[' {
			j++
			for j < len(s) && (s[j] < 0x40 || s[j] > 0x7e) {
				j++
			}
			if j < len(s) && s[j] == 'm' {
				flush()
				code := s[i+2 : j]
				if code == "" || code == "0" {
					style = nil
				} else {
					style = append(style, code)
				}
			}
			i = j + 1
			continue
		}
		i = j + 1
	}
	flush()
	return spans
}

// width is the number of terminal cells of the spans. Every rune the installer
// prints takes one cell.
func width(spans []span) int {
	n := 0
	for _, s := range spans {
		n += utf8.RuneCountInString(s.text)
	}
	return n
}

// wrap breaks spans into rows of at most limit cells, preferring spaces.
func wrap(spans []span, limit int) [][]span {
	if limit < 1 {
		limit = 1
	}
	type cell struct {
		r     rune
		style string
	}
	var cells []cell
	for _, s := range spans {
		for _, r := range s.text {
			cells = append(cells, cell{r, s.style})
		}
	}
	toSpans := func(cs []cell) []span {
		var out []span
		for _, c := range cs {
			if n := len(out); n > 0 && out[n-1].style == c.style {
				out[n-1].text += string(c.r)
			} else {
				out = append(out, span{c.style, string(c.r)})
			}
		}
		return out
	}
	if len(cells) == 0 {
		return [][]span{nil}
	}
	var rows [][]span
	for len(cells) > limit {
		cut := limit
		for i := limit; i > limit/2; i-- {
			if cells[i].r == ' ' {
				cut = i
				break
			}
		}
		rows = append(rows, toSpans(cells[:cut]))
		cells = cells[cut:]
		if cut < limit || cells[0].r == ' ' {
			// Continuation rows keep the indent of a detail line but not the
			// space where the line was broken.
			for len(cells) > 0 && cells[0].r == ' ' {
				cells = cells[1:]
			}
		}
	}
	return append(rows, toSpans(cells))
}

// truncate cuts spans to limit cells, marking the cut with an ellipsis.
func truncate(spans []span, limit int) []span {
	if width(spans) <= limit {
		return spans
	}
	var out []span
	left := max(limit-1, 0)
	for _, s := range spans {
		runes := []rune(s.text)
		if len(runes) >= left {
			out = append(out, span{s.style, string(runes[:left])})
			break
		}
		out = append(out, s)
		left -= len(runes)
	}
	if limit > 0 {
		out = append(out, span{"2", "…"})
	}
	return out
}

// encode turns spans back into text with SGR sequences.
func encode(spans []span, color bool) string {
	var b strings.Builder
	for _, s := range spans {
		style := s.style
		if !color {
			style = monochrome(style)
		}
		if style == "" {
			b.WriteString(s.text)
			continue
		}
		b.WriteString("\x1b[" + style + "m" + s.text + "\x1b[0m")
	}
	return b.String()
}

// monochrome keeps bold, dim and reverse video and drops colors, for NO_COLOR.
func monochrome(style string) string {
	var kept []string
	for _, code := range strings.Split(style, ";") {
		switch code {
		case "1", "2", "7":
			kept = append(kept, code)
		}
	}
	return strings.Join(kept, ";")
}

// pad fills spans with spaces up to n cells.
func pad(spans []span, n int) []span {
	if w := width(spans); w < n {
		return append(spans, span{"", strings.Repeat(" ", n-w)})
	}
	return spans
}
