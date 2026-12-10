package clip

import (
	"context"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/ninlil/kubectl-curio/internal/schema"
	"github.com/ninlil/kubectl-curio/internal/tree"
)

const openapi = "../../testdata/openapi/"

func loadDoc(t testing.TB, file string) *schema.Document {
	t.Helper()
	doc, err := schema.FixtureLoader(openapi+file, 0)(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func deploymentTree(t testing.TB) *tree.Tree {
	t.Helper()
	doc := loadDoc(t, "apps-v1.json")
	root, ok := doc.Lookup("apps", "v1", "Deployment")
	if !ok {
		t.Fatal("Deployment not found")
	}
	return tree.New(doc, root, schema.OrderConventional)
}

func expandedRows(t testing.TB) []tree.Row {
	tr := deploymentTree(t)
	tr.ExpandAll()
	return tr.Rows()
}

func longestDetail(t testing.TB) string {
	best := ""
	for _, r := range expandedRows(t) {
		if d := r.Field.Detail(); len(d) > len(best) {
			best = d
		}
	}
	return best
}

func trimLines(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n")
}

func TestWrapRoundTrip(t *testing.T) {
	sources := map[string]string{
		"single word":   "word",
		"paragraphs":    "First paragraph has several words that wrap.\n\nSecond paragraph, also long enough to wrap twice over.\n\nThird.",
		"space runs":    "aaa  bbb   ccc ddd  eee   fff  ggg",
		"long word":     strings.Repeat("abcdefghijklmnopqrstuvwxyz", 3) + " short",
		"non-ASCII":     "Ünïcödé — wörds and more Ünïcödé — wörds",
		"wide":          "日本語のテキスト and 日本語 again",
		"empty lines":   "\n\nline after empty lines\n\n\nend",
		"indented":      "  indented text here\n    and more",
		"trailing":      "trailing spaces   \nnext",
		"longest field": longestDetail(t),
	}
	for name, src := range sources {
		for _, w := range []int{7, 20, 60} {
			lines := Wrap(src, w)
			for _, l := range lines {
				if ansi.StringWidth(l.Text) > w {
					t.Errorf("%s/%d: line %q wider than %d", name, w, l.Text, w)
				}
			}
			all := sel(0, 0, len(lines)-1, 1<<20)
			if got, want := DetailText(src, lines, all), trimLines(src); got != want {
				t.Errorf("%s/%d: select all =\n%q\nwant\n%q", name, w, got, want)
			}
		}
	}
}

// The details pane switches from ansi.Wrap to Wrap; it must look the same.
func TestWrapLooksLikeAnsiWrap(t *testing.T) {
	for _, r := range expandedRows(t) {
		src := r.Field.Detail()
		for _, w := range []int{10, 20, 40, 56} {
			texts := make([]string, 0)
			for _, l := range Wrap(src, w) {
				texts = append(texts, l.Text)
			}
			if got, want := strings.Join(texts, "\n"), ansi.Wrap(src, w, ""); got != want {
				t.Fatalf("%v at %d:\n%q\nwant\n%q", r.Path, w, got, want)
			}
		}
	}
}

func TestDetailTextPartial(t *testing.T) {
	tests := []struct {
		name string
		src  string
		w    int
		s    Selection
		want string
	}{
		// "aaa  bbb   ccc" wraps to aaa / bbb / ccc at 7.
		{"inside one line", "aaa  bbb   ccc", 7, sel(1, 0, 1, 1), "bb"},
		{"soft break keeps the space run", "aaa  bbb   ccc", 7, sel(0, 1, 1, 1), "aa  bb"},
		{"over two soft breaks", "aaa  bbb   ccc", 7, sel(0, 2, 2, 0), "a  bbb   c"},
		{"end past the text trims", "aaa  bbb   ccc", 7, sel(0, 0, 0, 6), "aaa"},
		// "abcdefghijklmnop qr" wraps to abcdefg / hijklmn / op qr at 7.
		{"split long word adds no space", "abcdefghijklmnop qr", 7, sel(0, 5, 1, 1), "fghi"},
		{"hard break is kept", "one two\nthree", 20, sel(0, 4, 1, 2), "two\nthr"},
		{"backwards equals forwards", "aaa  bbb   ccc", 7, sel(1, 1, 0, 1), "aa  bb"},
		{"non-ASCII", "Ünïcödé — wörds", 7, sel(0, 2, 1, 0), "ïcödé —"},
		// "日本語 abc" is 10 cells; at width 20 it is one line.
		{"wide characters count two cells", "日本語 abc", 20, sel(0, 2, 0, 5), "本語"},
		{"selection past the last line is clamped", "one two\nthree", 20, sel(1, 1, 9, 0), "hree"},
		{"start past the last line", "one", 20, sel(3, 0, 4, 0), ""},
		{"empty selection", "aaa", 7, Selection{}, ""},
		{"only blank lines", "a\n\n\nb", 7, sel(1, 0, 2, 0), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := DetailText(tt.src, Wrap(tt.src, tt.w), tt.s); got != tt.want {
				t.Errorf("DetailText = %q, want %q", got, tt.want)
			}
			back := Selection{Anchor: tt.s.End, End: tt.s.Anchor, Active: tt.s.Active}
			if got := DetailText(tt.src, Wrap(tt.src, tt.w), back); got != tt.want {
				t.Errorf("backward DetailText = %q, want %q", got, tt.want)
			}
		})
	}
}
