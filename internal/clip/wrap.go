package clip

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// WrappedLine is one displayed line of wrapped text. Src is the index of its
// hard line in strings.Split(src, "\n"), and Off is the byte offset of Text
// in that hard line.
type WrappedLine struct {
	Text     string
	Src, Off int
}

// Wrap word-wraps src to width cells and records where each piece came
// from, because ansi.Wrap drops runs of spaces at soft breaks and splits
// long words without a trace.
func Wrap(src string, width int) []WrappedLine {
	width = max(width, 1)
	var out []WrappedLine
	for i, line := range strings.Split(src, "\n") {
		out = append(out, wrapLine(line, i, width)...)
	}
	return out
}

func wrapLine(line string, src, width int) []WrappedLine {
	pieces := strings.Split(ansi.Wrap(line, width, ""), "\n")
	out := make([]WrappedLine, 0, len(pieces))
	pos := 0
	for _, p := range pieces {
		if !strings.HasPrefix(line[pos:], p) {
			pos = len(line) - len(strings.TrimLeft(line[pos:], " "))
		}
		if !strings.HasPrefix(line[pos:], p) {
			return []WrappedLine{{Text: ansi.Truncate(line, width, ""), Src: src}}
		}
		out = append(out, WrappedLine{Text: p, Src: src, Off: pos})
		pos += len(p)
	}
	return out
}

// sourceByte maps the cell boundary col of wrapped line i (before cell col)
// to a byte offset in its hard line. Positions before the text start at the
// beginning of the line's source span, and positions past the text extend to
// the end of the span, so the spaces a wrap dropped are kept.
func sourceByte(hard []string, lines []WrappedLine, i, col int) int {
	l := lines[i]
	switch {
	case col <= 0:
		if i == 0 || lines[i-1].Src != l.Src {
			return 0
		}
		return l.Off
	case col < ansi.StringWidth(l.Text):
		return l.Off + len(ansi.Cut(l.Text, 0, col))
	case i+1 < len(lines) && lines[i+1].Src == l.Src:
		return lines[i+1].Off
	}
	return len(hard[l.Src])
}

// DetailText is the source text covered by sel over the wrapped lines of
// src: hard line breaks and the original whitespace at soft breaks are kept,
// and trailing spaces are trimmed per line.
func DetailText(src string, lines []WrappedLine, sel Selection) string {
	if !sel.Active || len(lines) == 0 {
		return ""
	}
	hard := strings.Split(src, "\n")
	start, end := sel.Ordered()
	last := len(lines) - 1
	if start.Line > last {
		return ""
	}
	if end.Line > last {
		end = Pos{last, ansi.StringWidth(lines[last].Text)}
	}
	sl, sb := lines[start.Line].Src, sourceByte(hard, lines, start.Line, start.Col)
	el, eb := lines[end.Line].Src, sourceByte(hard, lines, end.Line, end.Col+1)

	var parts []string
	if sl == el {
		if eb <= sb {
			return ""
		}
		parts = []string{hard[sl][sb:eb]}
	} else {
		parts = append(parts, hard[sl][sb:])
		parts = append(parts, hard[sl+1:el]...)
		parts = append(parts, hard[el][:eb])
	}
	return joinTrimmed(parts)
}

// joinTrimmed trims trailing spaces per line and joins the lines; text that
// is only whitespace gives "".
func joinTrimmed(lines []string) string {
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	s := strings.Join(lines, "\n")
	if strings.TrimSpace(s) == "" {
		return ""
	}
	return s
}
