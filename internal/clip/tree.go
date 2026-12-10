package clip

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Line is one displayed row of a tree-like pane, as plain text.
type Line struct {
	Text  string // visible text, possibly cut off with an ellipsis; no marker column
	Full  string // the text before it was cut off
	Glyph int    // cell of the expander glyph, or -1
}

// TreeText is the text of the lines covered by sel: one line per row,
// the expander glyph replaced by a space, common indentation removed and
// trailing spaces trimmed. A row cut off with the ellipsis gives its full
// text when the selection reaches its last visible cell.
func TreeText(lines []Line, sel Selection) string {
	if !sel.Active || len(lines) == 0 {
		return ""
	}
	start, end := sel.Ordered()
	var out []string
	for i := max(start.Line, 0); i <= min(end.Line, len(lines)-1); i++ {
		l := lines[i]
		shown, full := blank(l.Text, l.Glyph), blank(l.Full, l.Glyph)
		w := ansi.StringWidth(shown)
		a, b, ok := sel.Cols(i, w)
		switch {
		case !ok:
			out = append(out, "")
		case b == w && l.Full != l.Text:
			out = append(out, ansi.TruncateLeft(full, a, ""))
		default:
			out = append(out, ansi.Cut(shown, a, b))
		}
	}
	dedent(out)
	return joinTrimmed(out)
}

// blank replaces the one-cell glyph at cell col with a space.
func blank(s string, col int) string {
	if col < 0 || col >= ansi.StringWidth(s) {
		return s
	}
	return ansi.Cut(s, 0, col) + " " + ansi.TruncateLeft(s, col+1, "")
}

// dedent removes the leading spaces that all non-blank lines share.
func dedent(lines []string) {
	n := -1
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			continue
		}
		if k := len(l) - len(strings.TrimLeft(l, " ")); n < 0 || k < n {
			n = k
		}
	}
	for i, l := range lines {
		if strings.TrimSpace(l) == "" {
			lines[i] = ""
		} else {
			lines[i] = l[n:]
		}
	}
}
