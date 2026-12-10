// Package term holds presentation helpers that do not depend on the TUI
// library: responsive layout steps, symbol sets and scrolling.
package term

import (
	"os"
	"strings"
)

// Layout is the responsive layout step (REQ-012).
type Layout int

// Layout steps, smallest first.
const (
	TooSmall Layout = iota // below 60x10
	Minimal                // header + tree; details/help as overlays
	Compact                // one-line description, "? help" hint
	Full                   // details pane, full help line
)

// Minimum terminal size (REQ-012).
const (
	MinWidth  = 60
	MinHeight = 10
)

// LayoutFor picks the layout step for a terminal size.
func LayoutFor(width, height int) Layout {
	switch {
	case width < MinWidth || height < MinHeight:
		return TooSmall
	case width >= 100 && height >= 20:
		return Full
	case height >= 13:
		return Compact
	}
	return Minimal
}

// UTF8 reports whether the locale is UTF-8, using libc precedence.
func UTF8() bool {
	for _, k := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		if v := strings.ToLower(os.Getenv(k)); v != "" {
			return strings.Contains(v, "utf-8") || strings.Contains(v, "utf8")
		}
	}
	return false
}

// Glyphs holds every non-ASCII character the UIs draw.
type Glyphs struct {
	Collapsed, Expanded, Ellipsis string
	Branch, LastBranch, Vert      string
	// Editor marker column: a value changed since loading or saving, and a
	// value that cannot be edited (fixed or hidden fields).
	Modified, ReadOnly string
	// Problem markers: an error and a warning. One cell wide.
	Error, Warning string
	// Decoded leads the decoded text of a base64 value.
	Decoded string
}

var (
	// UnicodeGlyphs is the default symbol set.
	UnicodeGlyphs = Glyphs{
		Collapsed: "▸", Expanded: "▾", Ellipsis: "…",
		Branch: "├── ", LastBranch: "└── ", Vert: "│   ",
		Modified: "●", ReadOnly: "=",
		Error: "✗", Warning: "!",
		Decoded: "→",
	}
	// ASCIIGlyphs is the fallback for non-UTF-8 locales.
	ASCIIGlyphs = Glyphs{
		Collapsed: ">", Expanded: "v", Ellipsis: "...",
		Branch: "|-- ", LastBranch: "`-- ", Vert: "|   ",
		Modified: "*", ReadOnly: "=",
		Error: "x", Warning: "!",
		Decoded: "->",
	}
)

// ScrollTop returns the first visible row so that cursor stays inside a
// window of height rows over n rows.
func ScrollTop(top, cursor, height, n int) int {
	if height <= 0 {
		return 0
	}
	if cursor < top {
		top = cursor
	}
	if cursor >= top+height {
		top = cursor - height + 1
	}
	return max(0, min(top, max(n-height, 0)))
}

// ScrollWindow moves a window of height rows over n rows by delta, without
// regard to the cursor, and keeps it inside the rows.
func ScrollWindow(top, delta, height, n int) int {
	return max(0, min(top+delta, max(n-height, 0)))
}
