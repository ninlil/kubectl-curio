package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/ninlil/kubectl-curio/internal/clip"
	"github.com/ninlil/kubectl-curio/internal/term"
)

func lines(d *driver) []string { return strings.Split(d.screen(), "\n") }

func TestFullLayoutShowsTreeAndDetailsSideBySide(t *testing.T) {
	d := treeDriver(t, 100, 30, options{resource: "deploy"})
	if g := d.model().geometry(); g.layout != term.Full {
		t.Fatalf("layout = %v", g.layout)
	}
	checkFits(t, d, 100, 30)
	screen := d.screen()
	for _, want := range []string{"┏", "┌", "Deployment: Object", "Deployment enables declarative updates", "↓/j"} {
		if !strings.Contains(screen, want) {
			t.Errorf("screen lacks %q:\n%s", want, screen)
		}
	}

	// The details follow the selection and are wrapped to the pane.
	goTo(t, d, "spec")
	if got := d.screen(); !strings.Contains(got, "spec: DeploymentSpec") || !strings.Contains(got, "Specification of the desired behavior") {
		t.Errorf("details did not follow the selection:\n%s", got)
	}
	checkFits(t, d, 100, 30)
}

func TestFullLayoutHasNoDetailsOverlayAndScrollsTheDetails(t *testing.T) {
	d := treeDriver(t, 100, 20, options{resource: "deploy"})
	d.press("i")
	if d.model().tv.overlay != overlayNone {
		t.Error("the full layout always shows the details, i must not open an overlay")
	}

	// Find a field whose details are taller than the pane.
	goTo(t, d, "spec")
	d.press("*")
	g := d.model().geometry()
	long := -1
	for i, r := range d.model().tv.t.Rows() {
		if n := len(strings.Split(ansi.Wrap(r.Field.Detail(), g.detailW, ""), "\n")); n > g.detailH {
			long = i
			break
		}
	}
	if long < 0 {
		t.Skip("no field with details taller than the pane in this fixture")
	}
	for d.model().tv.t.Cursor() < long {
		d.press("<down>")
	}
	if yoffset(d) != 0 {
		t.Fatal("a new selection starts at the top")
	}
	d.press("]")
	if yoffset(d) != 1 {
		t.Errorf("] should scroll the details, offset = %d", yoffset(d))
	}
	d.press("[")
	if yoffset(d) != 0 {
		t.Error("[ should scroll back")
	}
	d.press("]]]<up>")
	if yoffset(d) != 0 {
		t.Error("a new selection should show its details from the top")
	}
}

func TestCompactLayoutShowsADescriptionLineAndAHint(t *testing.T) {
	d := treeDriver(t, 80, 24, options{resource: "deploy"})
	if g := d.model().geometry(); g.layout != term.Compact {
		t.Fatalf("layout = %v", g.layout)
	}
	checkFits(t, d, 80, 24)
	ls := lines(d)
	if !strings.Contains(ls[len(ls)-1], "? help") {
		t.Errorf("last line = %q", ls[len(ls)-1])
	}
	if !strings.Contains(ls[len(ls)-2], "Deployment: Deployment enables declarative updates") {
		t.Errorf("description line = %q", ls[len(ls)-2])
	}
	if strings.Contains(d.screen(), "┏") {
		t.Error("the compact layout has no panes")
	}
	d.press("<down>") // apiVersion
	if got := lines(d)[23-1]; !strings.HasPrefix(got, "apiVersion: APIVersion defines") || !strings.HasSuffix(got, "…") {
		t.Errorf("description line = %q", got)
	}
}

func TestMinimalLayoutHasOnlyHeaderAndTree(t *testing.T) {
	d := treeDriver(t, 60, 10, options{resource: "deploy"})
	g := d.model().geometry()
	if g.layout != term.Minimal || g.treeH != 9 {
		t.Fatalf("geometry = %+v", g)
	}
	checkFits(t, d, 60, 10)
	if strings.Contains(d.screen(), "? help") || strings.Contains(d.screen(), "┌") {
		t.Errorf("secondary components must be hidden:\n%s", d.screen())
	}
}

func TestDetailsOverlay(t *testing.T) {
	d := treeDriver(t, 60, 10, options{resource: "deploy"})
	d.press("<down><down><down>i") // metadata
	if d.model().tv.overlay != overlayDetails {
		t.Fatal("i should open the details")
	}
	screen := d.screen()
	for _, want := range []string{"╔", "metadata: ObjectMeta", "esc close"} {
		if !strings.Contains(screen, want) {
			t.Errorf("screen lacks %q:\n%s", want, screen)
		}
	}
	checkFits(t, d, 60, 10)

	d.press("<down><down><down>")
	if yoffset(d) == 0 {
		t.Error("down should scroll the details")
	}
	if got := selectedPath(d); got != "metadata" {
		t.Errorf("the tree selection must not move while the overlay is open: %q", got)
	}
	d.press("<up><up><up><pgdn><pgup>")
	d.press("i")
	if d.model().tv.overlay != overlayNone || !strings.Contains(d.screen(), "Deployment  apps/v1") {
		t.Errorf("i should close the overlay:\n%s", d.screen())
	}
	d.press("i<esc>")
	if d.model().tv.overlay != overlayNone || d.quit {
		t.Error("esc closes the overlay without leaving the tree")
	}
	d.press("i")
	d.press("q") // q closes the overlay too
	if d.model().tv.overlay != overlayNone || d.cmd != nil {
		t.Error("q closes an open overlay")
	}
}

func TestHelpOverlayListsKeysAndUnavailableGroups(t *testing.T) {
	for _, s := range []struct{ w, h int }{{60, 10}, {80, 24}, {100, 30}} {
		d := treeDriver(t, s.w, s.h, options{resource: "deploy"})
		d.press("?")
		if d.model().tv.overlay != overlayHelp {
			t.Fatalf("%dx%d: ? should open the help", s.w, s.h)
		}
		checkFits(t, d, s.w, s.h)
		screen := d.screen()
		for _, want := range []string{"expand", "esc close"} {
			if !strings.Contains(screen, want) {
				t.Errorf("%dx%d: help lacks %q:\n%s", s.w, s.h, want, screen)
			}
		}
		if s.h >= 24 && !strings.Contains(screen, "metrics.k8s.io/v1beta1") {
			t.Errorf("%dx%d: the unavailable group is not listed:\n%s", s.w, s.h, screen)
		}
		d.press("?")
		if d.model().tv.overlay != overlayNone {
			t.Errorf("%dx%d: ? should close the help", s.w, s.h)
		}
	}
}

func TestTreeKeepsFiveRowsAtEverySize(t *testing.T) {
	for _, s := range []struct{ w, h int }{{60, 10}, {60, 12}, {60, 13}, {99, 19}, {100, 20}, {120, 24}, {200, 50}} {
		d := newDriver(t, s.w, s.h, options{resource: "deploy"})
		d.start()
		if g := d.model().geometry(); g.treeH < 5 {
			t.Errorf("%dx%d: only %d tree rows (%+v)", s.w, s.h, g.treeH, g)
		}
		checkFits(t, d, s.w, s.h)
	}
}

func TestResizeRoundTripKeepsTheSelectionVisible(t *testing.T) {
	d := treeDriver(t, 100, 30, options{resource: "deploy"})
	goTo(t, d, "spec")
	d.press("*G")
	sel := d.model().tv.t.Selected().Field.Name

	for _, s := range []struct {
		w, h int
		ok   bool
	}{{80, 24, true}, {60, 10, true}, {59, 10, false}, {60, 9, false}, {60, 10, true}, {100, 30, true}} {
		d.send(sizeMsg(s.w, s.h))
		screen := d.screen()
		if s.ok {
			checkFits(t, d, s.w, s.h)
			if !strings.Contains(screen, sel) {
				t.Errorf("%dx%d: selected row %q not visible:\n%s", s.w, s.h, sel, screen)
			}
		} else if !strings.Contains(screen, "terminal too small (need 60x10)") {
			t.Errorf("%dx%d: expected the too-small message:\n%s", s.w, s.h, screen)
		}
	}
}

func TestOverlaySurvivesAResize(t *testing.T) {
	d := treeDriver(t, 100, 30, options{resource: "deploy"})
	d.press("?")
	d.send(sizeMsg(60, 10))
	checkFits(t, d, 60, 10)
	d.send(sizeMsg(80, 24))
	d.press("<esc>")
	d.press("<down><down><down>i")
	d.send(sizeMsg(60, 10))
	checkFits(t, d, 60, 10)
	d.send(sizeMsg(100, 30)) // the overlay stays open in the full layout, esc still closes it
	checkFits(t, d, 100, 30)
	d.press("<esc>")
	if d.model().tv.overlay != overlayNone {
		t.Error("esc should close the overlay")
	}
}

func TestBordersPerRoleInAsciiMode(t *testing.T) {
	d := treeDriver(t, 100, 30, options{resource: "deploy", ascii: true})
	screen := d.screen()
	if !strings.Contains(screen, "####") { // the focused pane
		t.Errorf("heavy ASCII border missing:\n%s", screen)
	}
	if !strings.Contains(screen, "+-") && !strings.Contains(screen, "+--") { // the details pane
		t.Errorf("single ASCII border missing:\n%s", screen)
	}
	d.press("?")
	if screen = d.screen(); !strings.Contains(screen, "+====") {
		t.Errorf("double ASCII border missing:\n%s", screen)
	}
	for _, r := range screen {
		if r >= 0x80 {
			t.Fatalf("non-ASCII character %q:\n%s", r, screen)
		}
	}
}

func TestCrdWithoutSchemaGetsANotice(t *testing.T) {
	d := treeDriver(t, 120, 30, options{resource: "helmcharts.helm.cattle.io"})
	if strings.Contains(lines(d)[0], "no schema") {
		t.Error("HelmChart has a schema")
	}
}

func yoffset(d *driver) int {
	m := d.model()
	return m.tv.detail.YOffset()
}

func inside(r clip.Rect, w, h int) bool {
	return r.X >= 0 && r.Y >= 0 && r.X+r.W <= w && r.Y+r.H <= h && r.W > 0 && r.H > 0
}

func overlap(a, b clip.Rect) bool {
	return a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H
}

// checkRegions asserts the rectangles of the geometry lie on the screen and
// agree with what is drawn.
func checkRegions(t *testing.T, d *driver) {
	t.Helper()
	m := d.model()
	w, h := m.width, m.height
	g := m.geometry()
	if !inside(g.treeRect, w, h) {
		t.Errorf("%dx%d: tree rect %+v is off the screen", w, h, g.treeRect)
	}
	if got := d.at(g.treeRect.X, g.treeRect.Y); got != "▾" {
		t.Errorf("%dx%d: %q at the tree rect origin, want the root glyph", w, h, got)
	}
	if g.layout == term.Full {
		for name, r := range map[string]clip.Rect{"detail": g.detailRect, "tree pane": g.treePane, "detail pane": g.detailPane} {
			if !inside(r, w, h) {
				t.Errorf("%dx%d: %s rect %+v is off the screen", w, h, name, r)
			}
		}
		if overlap(g.treeRect, g.detailRect) || overlap(g.treePane, g.detailPane) {
			t.Errorf("%dx%d: tree and details overlap", w, h)
		}
		if got := d.at(g.detailRect.X, g.detailRect.Y); got != "D" {
			t.Errorf("%dx%d: %q at the detail rect origin, want the first letter of Deployment", w, h, got)
		}
		if got := d.at(g.treePane.X, g.treePane.Y) + d.at(g.detailPane.X, g.detailPane.Y); got != "┏┌" {
			t.Errorf("%dx%d: pane corners = %q", w, h, got)
		}
	} else if g.detailRect != (clip.Rect{}) || g.treePane != (clip.Rect{}) {
		t.Errorf("%dx%d: pane rects outside the full layout", w, h)
	}
	if g.layout == term.Compact {
		if !inside(g.descRect, w, h) || overlap(g.descRect, g.treeRect) {
			t.Errorf("%dx%d: description rect %+v", w, h, g.descRect)
		}
		if got := d.at(g.descRect.X, g.descRect.Y); got != "D" {
			t.Errorf("%dx%d: %q at the description origin", w, h, got)
		}
	}

	d.press("?")
	g = d.model().geometry()
	if !inside(g.overlayBox, w, h) || !inside(g.overlayRect, w, h) {
		t.Errorf("%dx%d: overlay %+v / %+v is off the screen", w, h, g.overlayBox, g.overlayRect)
	}
	if got := d.at(g.overlayBox.X, g.overlayBox.Y); got != "╔" {
		t.Errorf("%dx%d: %q at the overlay origin\n%s", w, h, got, d.screen())
	}
	if got := d.at(g.overlayBox.X+g.overlayBox.W-1, g.overlayBox.Y+g.overlayBox.H-1); got != "╝" {
		t.Errorf("%dx%d: %q at the overlay's last cell", w, h, got)
	}
	d.press("<esc>")
	if g.layout != term.Full {
		d.press("i")
		if got := d.at(g.overlayRect.X, g.overlayRect.Y); got != "D" {
			t.Errorf("%dx%d: %q at the details overlay text origin\n%s", w, h, got, d.screen())
		}
		d.press("<esc>")
	}
}

func TestRegionsAgreeWithTheScreen(t *testing.T) {
	for _, s := range []struct{ w, h int }{{60, 10}, {80, 24}, {100, 20}, {100, 30}, {200, 50}} {
		d := treeDriver(t, s.w, s.h, options{resource: "deploy"})
		checkRegions(t, d)
	}
	d := treeDriver(t, 100, 30, options{resource: "deploy"})
	for _, s := range []struct{ w, h int }{{60, 10}, {100, 30}} {
		d.send(sizeMsg(s.w, s.h))
		checkRegions(t, d)
	}
	d.send(sizeMsg(59, 10))
	if g := d.model().geometry(); g.treeRect != (clip.Rect{}) || g.overlayBox != (clip.Rect{}) {
		t.Errorf("too small: %+v", g)
	}
}

func TestPickerRectAgreesWithTheScreen(t *testing.T) {
	for _, s := range []struct{ w, h int }{{60, 10}, {80, 24}, {200, 50}} {
		d := pickerDriver(t, s.w, s.h, options{})
		m := d.model()
		r := m.pickerRect()
		if r.H != m.picker.rows || !inside(r, s.w, s.h) {
			t.Errorf("%dx%d: picker rect %+v, rows %d", s.w, s.h, r, m.picker.rows)
		}
		first, _ := m.picker.selected()
		if got := strings.TrimSpace(ansi.Cut(lines(d)[r.Y], 0, s.w)); !strings.HasPrefix(got, first.Name) {
			t.Errorf("%dx%d: first list row = %q, want %q", s.w, s.h, got, first.Name)
		}
	}
}

func TestHelpOverlayExplainsTheMouse(t *testing.T) {
	d := treeDriver(t, 80, 24, options{resource: "deploy"})
	d.press("?")
	var text []string // the box's lines without the border, joined like a paragraph
	for _, l := range lines(d) {
		text = append(text, strings.Fields(strings.ReplaceAll(l, "║", " "))...)
	}
	screen := strings.Join(text, " ")
	for _, want := range []string{
		"Mouse: the wheel scrolls", "a drag selects text and copies it", "Shift-drag (Option-drag in iTerm2) selects",
		"Copying uses OSC 52", "in tmux it needs set -g set-clipboard on.", "--clipboard selects the mechanism",
	} {
		if !strings.Contains(screen, want) {
			t.Errorf("help lacks %q:\n%s", want, d.screen())
		}
	}
	for _, s := range []struct{ w, h int }{{60, 10}, {100, 30}} {
		d := treeDriver(t, s.w, s.h, options{resource: "deploy"})
		d.press("?")
		checkFits(t, d, s.w, s.h)
	}
}
