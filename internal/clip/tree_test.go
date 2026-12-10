package clip

import (
	"strings"
	"testing"

	"github.com/ninlil/kubectl-curio/internal/term"
	"github.com/ninlil/kubectl-curio/internal/tree"
)

// rowLines mirrors the adapter of the tree screen (treeLines in internal/tui).
func rowLines(rows []tree.Row, g term.Glyphs, width int) []Line {
	out := make([]Line, len(rows))
	for i, r := range rows {
		var b strings.Builder
		for _, s := range tree.Truncate(r.Spans(g), width, g.Ellipsis) {
			b.WriteString(s.Text)
		}
		out[i] = Line{Text: b.String(), Full: r.Text(g), Glyph: 2 * r.Depth}
	}
	return out
}

func TestTreeText(t *testing.T) {
	tr := deploymentTree(t)
	if err := tr.OpenAt([]string{"metadata"}); err != nil {
		t.Fatal(err)
	}
	// Rows: 0 Deployment, 1 apiVersion, 2 kind, 3 metadata (open),
	// 4 name, 5 namespace, 6 labels, ..., 9 deletionGracePeriodSeconds.
	rows := tr.Rows()
	tests := []struct {
		name  string
		g     term.Glyphs
		width int
		s     Selection
		want  string
	}{
		{
			"glyph becomes a space and siblings align", term.UnicodeGlyphs, 40, sel(2, 0, 4, 99),
			"kind  string\nmetadata  ObjectMeta\n  name  string",
		},
		{"root glyph", term.UnicodeGlyphs, 40, sel(0, 0, 1, 99), "Deployment  Object\n  apiVersion  string"},
		{"ascii glyphs", term.ASCIIGlyphs, 40, sel(2, 0, 4, 99), "kind  string\nmetadata  ObjectMeta\n  name  string"},
		{"truncated row gives its full text", term.UnicodeGlyphs, 20, sel(9, 0, 9, 30), "deletionGracePeriodSeconds  integer(int64)"},
		{"truncated row with ascii ellipsis", term.ASCIIGlyphs, 20, sel(9, 0, 9, 30), "deletionGracePeriodSeconds  integer(int64)"},
		{"truncated row cut before its end", term.UnicodeGlyphs, 20, sel(9, 6, 9, 10), "delet"},
		{"partial first and last row", term.UnicodeGlyphs, 40, sel(4, 8, 6, 9), "me  string\n      namespace  string\n      labe"},
		{"upward", term.UnicodeGlyphs, 40, sel(6, 9, 4, 8), "me  string\n      namespace  string\n      labe"},
		{"only the glyph", term.UnicodeGlyphs, 40, sel(3, 0, 3, 1), ""},
		{"past the last row", term.UnicodeGlyphs, 40, sel(len(rows)-1, 0, len(rows)+5, 0), "status  DeploymentStatus"},
		{"inactive", term.UnicodeGlyphs, 40, Selection{}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := TreeText(rowLines(rows, tt.g, tt.width), tt.s); got != tt.want {
				t.Errorf("TreeText =\n%q\nwant\n%q", got, tt.want)
			}
		})
	}
}

func TestTreeTextOverPlainLines(t *testing.T) {
	lines := []Line{
		{Text: "  > a  1", Full: "  > a  1", Glyph: 2},
		{Text: "      b  2   ", Full: "      b  2   ", Glyph: -1},
	}
	if got, want := TreeText(lines, sel(0, 0, 1, 99)), "a  1\n  b  2"; got != want {
		t.Errorf("TreeText = %q, want %q", got, want)
	}
}
