package tree

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/ninlil/kubectl-curio/internal/term"
)

// Role says what a piece of a row is, so the UI can map it to its theme
// without knowing about schemas.
type Role int

// The roles a row is built from.
const (
	RoleGlyph    Role = iota // indent and expand/collapse indicator
	RoleName                 // field name
	RoleRequired             // the required marker
	RoleType                 // type name
	RoleNote                 // extension annotations
	RoleCycle                // the cycle marker
	RoleEllipsis             // a cut-off row
	RoleCount                // number of roles
)

// Span is a piece of row text with its role.
type Span struct {
	Text  string
	Role  Role
	Match bool // part of a find match, see MarkMatches
}

// Spans splits the row into styled pieces: indent and glyph, name, required
// marker, type, annotations and cycle marker.
func (r Row) Spans(g term.Glyphs) []Span {
	glyph := " "
	if r.Expandable() {
		glyph = g.Collapsed
		if r.Expanded {
			glyph = g.Expanded
		}
	}
	spans := []Span{
		{Text: strings.Repeat("  ", r.Depth) + glyph + " ", Role: RoleGlyph},
		{Text: r.Field.Name, Role: RoleName},
	}
	if r.Field.Required {
		spans = append(spans, Span{Text: "*", Role: RoleRequired})
	}
	spans = append(spans, Span{Text: "  " + r.Field.Type, Role: RoleType})
	if len(r.Field.Notes) > 0 {
		spans = append(spans, Span{Text: " [" + strings.Join(r.Field.Notes, ", ") + "]", Role: RoleNote})
	}
	if r.Field.Cycle {
		spans = append(spans, Span{Text: " (cycle)", Role: RoleCycle})
	}
	return spans
}

// WithoutTypes drops the type text of a row's spans; names, markers, notes
// and the cycle marker stay.
func WithoutTypes(spans []Span) []Span {
	out := make([]Span, 0, len(spans))
	for _, s := range spans {
		if s.Role != RoleType {
			out = append(out, s)
		}
	}
	return out
}

// Text is the row as plain text.
func (r Row) Text(g term.Glyphs) string { return join(r.Spans(g)) }

func join(spans []Span) string {
	var b strings.Builder
	for _, s := range spans {
		b.WriteString(s.Text)
	}
	return b.String()
}

// Truncate cuts spans to at most width cells. A row that does not fit ends in
// the ellipsis, which counts towards the width.
func Truncate(spans []Span, width int, ellipsis string) []Span {
	if width <= 0 {
		return nil
	}
	if ansi.StringWidth(join(spans)) <= width {
		return spans
	}
	room := max(0, width-ansi.StringWidth(ellipsis))
	var out []Span
	for _, s := range spans {
		w := ansi.StringWidth(s.Text)
		if w <= room {
			out = append(out, s)
			room -= w
			continue
		}
		if room > 0 {
			out = append(out, Span{Text: ansi.Truncate(s.Text, room, ""), Role: s.Role, Match: s.Match})
		}
		break
	}
	return append(out, Span{Text: ansi.Truncate(ellipsis, width, ""), Role: RoleEllipsis})
}
