package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/ninlil/kubectl-curio/internal/term"
)

func TestTreeLinesAreThePlainRowsCutToTheWidth(t *testing.T) {
	tests := []struct {
		name   string
		ascii  bool
		width  int
		path   string
		wantEl string
	}{
		{"deep row fits", false, 80, "spec.template.spec", ""},
		{"cut off row", false, 14, "spec.template.spec", "…"},
		{"ascii glyphs", true, 14, "spec.template.spec", "..."},
		{"ascii row fits", true, 80, "spec.template", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := treeDriver(t, 100, 30, options{resource: "deploy", ascii: tt.ascii})
			goTo(t, d, tt.path)
			m := d.model()
			g := term.UnicodeGlyphs
			if tt.ascii {
				g = term.ASCIIGlyphs
			}
			rows := m.tv.t.Rows()
			lines := treeLines(rows, g, tt.width, false)
			if len(lines) != len(rows) {
				t.Fatalf("%d lines for %d rows", len(lines), len(rows))
			}
			cut := false
			for i, l := range lines {
				if want := rows[i].Text(g); l.Full != want {
					t.Errorf("row %d Full = %q, want %q", i, l.Full, want)
				}
				if l.Glyph != 2*rows[i].Depth {
					t.Errorf("row %d Glyph = %d, want %d", i, l.Glyph, 2*rows[i].Depth)
				}
				if w := ansi.StringWidth(l.Text); w > tt.width {
					t.Errorf("row %d is %d cells wide, want at most %d: %q", i, w, tt.width, l.Text)
				}
				if l.Text != l.Full {
					cut = true
					if !strings.HasSuffix(l.Text, tt.wantEl) {
						t.Errorf("row %d = %q, want the ellipsis %q", i, l.Text, tt.wantEl)
					}
				}
				if strings.Contains(l.Text, "\x1b") {
					t.Errorf("row %d has styles: %q", i, l.Text)
				}
			}
			if cut != (tt.wantEl != "") {
				t.Errorf("a row was cut off: %v, want %v", cut, tt.wantEl != "")
			}
		})
	}
}

func TestDetailViewKeepsTheOffsetForTheSameText(t *testing.T) {
	src := strings.Repeat("word ", 200)
	v := newDetailView()
	v.set(src, 20, 5)
	if len(v.lines) < 10 {
		t.Fatalf("only %d lines", len(v.lines))
	}
	if !v.scroll(3) || v.YOffset() != 3 {
		t.Fatalf("offset = %d after scroll(3)", v.YOffset())
	}
	v.set(src, 20, 5)
	if v.YOffset() != 3 {
		t.Errorf("the same text reset the offset to %d", v.YOffset())
	}
	v.set(src, 30, 5)
	if v.YOffset() == 0 {
		t.Error("a new width reset the offset")
	}
	v.set("other", 30, 5)
	if v.YOffset() != 0 {
		t.Errorf("new text should start at the top, offset = %d", v.YOffset())
	}
	if v.scroll(-3) {
		t.Error("scrolling above the top reports movement")
	}
}

func TestDetailViewRenderPadsAndHighlights(t *testing.T) {
	v := newDetailView()
	v.set("one\ntwo", 6, 4)
	got := v.render(6, 4, func(line string, i, _ int) string {
		if i == 1 {
			return "[" + ansi.Strip(line) + "]"
		}
		return line
	})
	want := []string{"one   ", "[two   ]", "      ", "      "}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("render = %q, want %q", got, want)
	}
}
