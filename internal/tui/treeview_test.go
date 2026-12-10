package tui

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/ninlil/kubectl-curio/internal/schema"
	"github.com/ninlil/kubectl-curio/internal/tree"
)

func treeDriver(t *testing.T, w, h int, o options) *driver {
	t.Helper()
	d := newDriver(t, w, h, o)
	d.start()
	if d.model().state != stateTree {
		t.Fatalf("state = %v err = %v, want the tree", d.model().state, d.model().err)
	}
	return d
}

func joinPath(p []string) string { return strings.Join(p, ".") }

// goTo walks to the row of a dotted path with the keyboard, opening the
// ancestors with right, like a user would.
func goTo(t *testing.T, d *driver, path string) {
	t.Helper()
	segs := strings.Split(path, ".")
	for i := range segs {
		want := joinPath(segs[:i+1])
		for guard := 0; ; guard++ {
			tr := d.model().tv.t
			idx := -1
			for j, r := range tr.Rows() {
				if joinPath(r.Path) == want {
					idx = j
				}
			}
			if idx < 0 {
				t.Fatalf("row %q is not visible", want)
			}
			if idx == tr.Cursor() {
				break
			}
			if guard > 1000 {
				t.Fatalf("cannot reach %q", want)
			}
			if idx > tr.Cursor() {
				d.press("<down>")
			} else {
				d.press("<up>")
			}
		}
		if i < len(segs)-1 && !d.model().tv.t.Selected().Expanded {
			d.press("<right>")
		}
	}
}

func selectedPath(d *driver) string { return joinPath(d.model().tv.t.Selected().Path) }

func TestTreeShowsTheResourceHeaderAndFields(t *testing.T) {
	d := treeDriver(t, 100, 30, options{resource: "deploy"})
	screen := d.screen()
	for _, want := range []string{"Deployment", "apps/v1", "@fixture", "▾ Deployment  Object", "apiVersion  string", "spec  DeploymentSpec"} {
		if !strings.Contains(screen, want) {
			t.Errorf("screen lacks %q:\n%s", want, screen)
		}
	}
}

func TestTreeOpensAtTheFieldPath(t *testing.T) {
	d := treeDriver(t, 100, 30, options{resource: "deploy.spec.template.spec"})
	if got := selectedPath(d); got != "spec.template.spec" {
		t.Fatalf("selected = %q", got)
	}
	screen := d.screen()
	for _, want := range []string{"containers", "[]Container", "activeDeadlineSeconds"} {
		if !strings.Contains(screen, want) {
			t.Errorf("screen lacks %q:\n%s", want, screen)
		}
	}
}

func TestTreeKeysExpandCollapseAndMoveToTheParent(t *testing.T) {
	d := treeDriver(t, 100, 30, options{resource: "deploy"})
	goTo(t, d, "spec")
	d.press("<right>")
	if !d.model().tv.t.Selected().Expanded || !strings.Contains(d.screen(), "▾ spec") {
		t.Fatalf("spec should be open:\n%s", d.screen())
	}
	d.press("<right>") // open already: into the first child
	if got := selectedPath(d); !strings.HasPrefix(got, "spec.") {
		t.Fatalf("selected = %q", got)
	}
	d.press("<left>") // a leaf or closed node: back to the parent
	if got := selectedPath(d); got != "spec" {
		t.Fatalf("selected = %q", got)
	}
	d.press("<left>") // closes spec
	if d.model().tv.t.Selected().Expanded || strings.Contains(d.screen(), "minReadySeconds") {
		t.Errorf("spec should be closed:\n%s", d.screen())
	}
	d.press("<enter>")
	if !d.model().tv.t.Selected().Expanded {
		t.Error("enter should open")
	}
	d.press("<enter>")
	if d.model().tv.t.Selected().Expanded {
		t.Error("enter should close")
	}
	goTo(t, d, "spec")
	d.press("<right><down>p")
	if got := selectedPath(d); got != "spec" {
		t.Errorf("p should jump to the parent, selected = %q", got)
	}
	d.press("G")
	if d.model().tv.t.Cursor() != len(d.model().tv.t.Rows())-1 {
		t.Error("G should select the last row")
	}
	d.press("g")
	if d.model().tv.t.Cursor() != 0 {
		t.Error("g should select the root")
	}
}

func TestTreeExpandAll(t *testing.T) {
	d := treeDriver(t, 100, 30, options{resource: "deploy"})
	goTo(t, d, "spec")
	d.press("*")
	tr := d.model().tv.t
	var found bool
	for _, r := range tr.Rows() {
		if joinPath(r.Path) == "spec.template.spec.containers.image" {
			found = true
		}
	}
	if !found || selectedPath(d) != "spec" {
		t.Errorf("selected = %q found = %v", selectedPath(d), found)
	}
}

func TestTreeShowsCycleMarkersAndAnnotations(t *testing.T) {
	d := treeDriver(t, 120, 40, options{resource: "customresourcedefinitions.spec.versions.schema.openAPIV3Schema"})
	goTo(t, d, "spec.versions.schema.openAPIV3Schema.properties")
	if screen := d.screen(); !strings.Contains(screen, "properties  map[string]JSONSchemaProps (cycle)") {
		t.Errorf("no cycle marker:\n%s", screen)
	}
	// A cycle marker has nothing to open.
	before := len(d.model().tv.t.Rows())
	d.press("<right><enter>")
	if len(d.model().tv.t.Rows()) != before {
		t.Error("a cycle marker must not expand")
	}
}

func TestTreeNoticesAlternativeGroups(t *testing.T) {
	d := treeDriver(t, 120, 30, options{resource: "events"})
	first := strings.Split(d.screen(), "\n")[0]
	if !strings.Contains(first, "Event") || !strings.Contains(first, "also: events.events.k8s.io") {
		t.Errorf("header = %q", first)
	}
}

func TestTreeEscGoesBackToThePicker(t *testing.T) {
	d := treeDriver(t, 100, 30, options{resource: "deploy"})
	d.press("<esc>")
	m := d.model()
	if m.state != statePicker || d.quit {
		t.Fatalf("state = %v", m.state)
	}
	d.press("pods<enter>")
	d.run()
	if m := d.model(); m.state != stateTree || m.tv.req.entry.Name != "pods" {
		t.Fatalf("state = %v entry = %+v", m.state, m.tv.req.entry)
	}
	d.press("q")
	d.run()
	if !d.quit {
		t.Error("q quits from the tree")
	}
}

func TestTreeAtAllSizes(t *testing.T) {
	for _, s := range []struct{ w, h int }{{60, 10}, {80, 24}, {100, 30}, {200, 50}} {
		d := treeDriver(t, s.w, s.h, options{resource: "deploy"})
		goTo(t, d, "spec")
		d.press("*G")
		checkFits(t, d, s.w, s.h)
		tr := d.model().tv.t
		if !strings.Contains(d.screen(), tr.Selected().Field.Name) {
			t.Errorf("%dx%d: selected row %q is not visible:\n%s", s.w, s.h, tr.Selected().Field.Name, d.screen())
		}
		d.press("g")
		if !strings.Contains(d.screen(), "Deployment  Object") {
			t.Errorf("%dx%d: root not visible after g:\n%s", s.w, s.h, d.screen())
		}
	}
}

func TestTreeInAsciiMode(t *testing.T) {
	d := treeDriver(t, 80, 24, options{resource: "deploy.spec", ascii: true})
	screen := d.screen()
	if !utf8.ValidString(screen) {
		t.Fatal("invalid UTF-8")
	}
	for _, r := range screen {
		if r >= 0x80 {
			t.Fatalf("non-ASCII character %q in ASCII mode:\n%s", r, screen)
		}
	}
	if !strings.Contains(screen, "v spec") || !strings.Contains(screen, "> template") {
		t.Errorf("ASCII glyphs missing:\n%s", screen)
	}
}

func TestTreeColorsFollowTheRoles(t *testing.T) {
	d := treeDriver(t, 100, 30, options{resource: "deploy"})
	m := d.model()
	content := m.View().Content
	th := m.theme

	if !strings.Contains(content, th.Row(tree.RoleType, false).Render("  string")) {
		t.Errorf("type role not applied to a string field")
	}
	if !strings.Contains(content, th.Row(tree.RoleGlyph, false).Render("  ▸ ")) {
		t.Errorf("glyph role not applied to a closed node")
	}
	// The current row (the root) has the current-row styles and its
	// background is padded to the pane width.
	g := m.geometry()
	cur := th.Row(tree.RoleName, true).Render("Deployment") + th.Row(tree.RoleType, true).Render("  Object") +
		th.Pad(g.treeW-utf8.RuneCountInString("▾ Deployment  Object"))
	if !strings.Contains(content, cur) {
		t.Errorf("current row style missing")
	}
	// A required field carries the required role.
	goTo(t, d, "spec")
	d.press("<right>")
	if !strings.Contains(d.m.View().Content, th.Row(tree.RoleRequired, false).Render("*")) {
		t.Error("required marker not styled")
	}
}

// rowsBelow returns the paths of the n rows after the row of path.
func rowsBelow(t *testing.T, d *driver, path string, n int) []string {
	t.Helper()
	rows := d.model().tv.t.Rows()
	for i, r := range rows {
		if joinPath(r.Path) == path {
			var out []string
			for _, c := range rows[i+1 : min(len(rows), i+1+n)] {
				out = append(out, joinPath(c.Path))
			}
			return out
		}
	}
	t.Fatalf("row %q is not visible", path)
	return nil
}

func footer(d *driver) string {
	l := lines(d)
	return l[len(l)-1]
}

func TestOrderToggleKeepsSelectionAndExpansion(t *testing.T) {
	d := treeDriver(t, 120, 40, options{resource: "deploy"})
	rows := d.model().tv.t.Rows()
	if last := rows[len(rows)-1].Field.Name; last != "status" {
		t.Errorf("last root row = %q, want status", last)
	}
	if got := footer(d); !strings.Contains(got, "order: conventional") || strings.Contains(got, "details") {
		t.Errorf("footer = %q, want the order and no i (details are always shown)", got)
	}

	d.press("<down><down><down><right>")
	if got := selectedPath(d); got != "metadata" {
		t.Fatalf("selected = %q, want metadata", got)
	}
	if got := rowsBelow(t, d, "metadata", 1); got[0] != "metadata.name" {
		t.Fatalf("first row below metadata = %v, want metadata.name", got)
	}
	goTo(t, d, "metadata.labels")

	d.press("o")
	if got := selectedPath(d); got != "metadata.labels" {
		t.Errorf("selected after o = %q, want metadata.labels", got)
	}
	if got := rowsBelow(t, d, "metadata", 1); got[0] != "metadata.annotations" {
		t.Errorf("first row below metadata = %v, want metadata.annotations", got)
	}
	if got := footer(d); !strings.Contains(got, "order: alpha") {
		t.Errorf("footer = %q, want order: alpha", got)
	}

	d.press("o")
	if got := footer(d); !strings.Contains(got, "order: conventional") {
		t.Errorf("footer = %q, want order: conventional", got)
	}
	if got := d.model().tv.t.Order(); got != schema.OrderConventional {
		t.Errorf("order = %v", got)
	}
}

func TestOrderInHelpOverlayAndFromConfig(t *testing.T) {
	d := treeDriver(t, 100, 30, options{resource: "deploy", order: schema.OrderFile})
	if got := d.model().tv.t.Order(); got != schema.OrderConventional {
		t.Errorf("--order=file browses %v, want conventional", got)
	}
	d.press("?")
	if !strings.Contains(d.screen(), "order: conventional") {
		t.Errorf("help lacks the order:\n%s", d.screen())
	}

	d = treeDriver(t, 100, 30, options{resource: "deploy.metadata", order: schema.OrderAlpha})
	if got := rowsBelow(t, d, "metadata", 1); got[0] != "metadata.annotations" {
		t.Errorf("--order=alpha: first row below metadata = %v", got)
	}
}

func TestOrderToggleAtTheSmallestSize(t *testing.T) {
	d := treeDriver(t, 60, 10, options{resource: "deploy.metadata.labels"})
	d.press("o")
	if got := d.model().tv.t.Order(); got != schema.OrderAlpha {
		t.Errorf("order = %v, want alpha", got)
	}
	if got := selectedPath(d); got != "metadata.labels" {
		t.Errorf("selected = %q", got)
	}
	checkFits(t, d, 60, 10)
}
