package tree

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/ninlil/kubectl-curio/internal/schema"
	"github.com/ninlil/kubectl-curio/internal/term"
)

func rowAt(t *testing.T, tr *Tree, path string) Row {
	t.Helper()
	for _, r := range tr.Rows() {
		if joinPath(r.Path) == path {
			return r
		}
	}
	t.Fatalf("row %q not visible", path)
	return Row{}
}

func TestRowText(t *testing.T) {
	tr := deployment(t)
	if err := tr.OpenAt([]string{"spec", "template"}); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		path string
		g    term.Glyphs
		want string
	}{
		{"", term.UnicodeGlyphs, "▾ Deployment  Object"},
		{"spec", term.UnicodeGlyphs, "  ▾ spec  DeploymentSpec"},
		{"spec", term.ASCIIGlyphs, "  v spec  DeploymentSpec"},
		{"spec.template", term.UnicodeGlyphs, "    ▾ template*  PodTemplateSpec"},
		{"spec.selector", term.UnicodeGlyphs, "    ▸ selector*  LabelSelector"},
		{"spec.replicas", term.UnicodeGlyphs, "      replicas  integer(int32)"},
		{"spec.selector", term.ASCIIGlyphs, "    > selector*  LabelSelector"},
	}
	for _, tt := range tests {
		t.Run(tt.path+tt.want, func(t *testing.T) {
			if tt.path == "spec.selector" {
				_ = tr.OpenAt([]string{"spec", "template"}) // keeps selector closed
			}
			if got := rowAt(t, tr, tt.path).Text(tt.g); got != tt.want {
				t.Errorf("text = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRowSpansCarryRoles(t *testing.T) {
	r := Row{
		Depth: 1,
		Field: schema.Field{Name: "port", Type: "IntOrString", Required: true, Notes: []string{"int-or-string", "preserve-unknown-fields"}, Cycle: true},
	}
	spans := r.Spans(term.UnicodeGlyphs)
	want := []Role{RoleGlyph, RoleName, RoleRequired, RoleType, RoleNote, RoleCycle}
	if len(spans) != len(want) {
		t.Fatalf("spans = %+v", spans)
	}
	for i, s := range spans {
		if s.Role != want[i] {
			t.Errorf("span %d = %+v, want role %d", i, s, want[i])
		}
	}
	if got := join(spans); got != "    port*  IntOrString [int-or-string, preserve-unknown-fields] (cycle)" {
		t.Errorf("text = %q", got)
	}
}

func TestWithoutTypesKeepsEverythingButTheType(t *testing.T) {
	r := Row{
		Depth: 1,
		Field: schema.Field{Name: "port", Type: "IntOrString", Required: true, Notes: []string{"int-or-string"}, Cycle: true},
	}
	spans := r.Spans(term.UnicodeGlyphs)
	got := WithoutTypes(spans)
	if text := join(got); text != "    port* [int-or-string] (cycle)" {
		t.Errorf("text = %q", text)
	}
	if again := WithoutTypes(got); join(again) != join(got) {
		t.Errorf("a second pass changed %q to %q", join(got), join(again))
	}
	if join(spans) != r.Text(term.UnicodeGlyphs) {
		t.Errorf("the input spans changed")
	}
}

func TestTruncate(t *testing.T) {
	r := Row{Depth: 2, Field: schema.Field{Name: "terminationGracePeriodSeconds", Type: "integer(int64)"}}
	spans := r.Spans(term.UnicodeGlyphs)
	full := join(spans)

	for _, width := range []int{1, 5, 10, 20, 30, len([]rune(full)), 200} {
		for _, ell := range []string{"…", "..."} {
			got := Truncate(spans, width, ell)
			text := join(got)
			if w := ansi.StringWidth(text); w > width {
				t.Errorf("width %d ellipsis %q: %q is %d cells", width, ell, text, w)
			}
			if ansi.StringWidth(full) > width && !strings.HasSuffix(text, ell) && width >= len(ell) {
				t.Errorf("width %d: %q should end in %q", width, text, ell)
			}
			if ansi.StringWidth(full) <= width && text != full {
				t.Errorf("width %d: %q should be untouched", width, text)
			}
		}
	}
	if got := Truncate(spans, 0, "…"); got != nil {
		t.Errorf("width 0 = %+v", got)
	}
	cut := Truncate(spans, 12, "…")
	if last := cut[len(cut)-1]; last.Role != RoleEllipsis || last.Text != "…" {
		t.Errorf("last span = %+v", last)
	}
}
