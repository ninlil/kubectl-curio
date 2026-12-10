package tui

import (
	"strings"
	"testing"

	"github.com/ninlil/kubectl-curio/internal/edit"
)

// rowAt is the screen cell of column col of row i of the edit screen's
// text, after the marker column.
func (d *driver) rowAt(i, col int) (x, y int) {
	m := d.model()
	r := m.geometry().treeRect
	return r.X + markerWidth + col, r.Y + i - m.ed.top
}

func rowIndex(d *driver, path string) int {
	for i, r := range d.model().ed.s.Rows() {
		if r.Path.String() == path {
			return i
		}
	}
	d.t.Fatalf("no row %q", path)
	return -1
}

func TestEditBrowseClicksAndWheel(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml"})
	i := rowIndex(d, "metadata")
	x, y := d.rowAt(i, 10)
	d.click(x, y)
	d.wantEditCursor("metadata")
	if !d.model().ed.s.Row().Expanded {
		t.Fatal("metadata should start expanded")
	}
	x, y = d.rowAt(i, 2) // the expander of a depth-1 row
	d.click(x, y)
	if d.model().ed.s.Row().Expanded {
		t.Error("a click on the expander toggles")
	}
	d.wheel(x, y, wheelDown)
	if got := d.model().ed.s.Cursor(); got != i+wheelStep {
		t.Errorf("wheel moved to row %d, want %d", got, i+wheelStep)
	}
	d.run() // the wheel tick lets the details follow
	if src := d.model().ed.detail.src; !strings.HasPrefix(src, d.model().ed.s.Row().Name) {
		t.Errorf("details = %q", src)
	}
}

func TestEditModeIgnoresClicksAndDragsAndTheWheelSteps(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml"})
	editGoTo(t, d, "spec.replicas")
	d.press("<enter>")
	i := d.model().ed.s.Cursor()
	x, y := d.rowAt(i-3, 4)
	d.click(x, y)
	d.drag(x, y, x+5, y+2)
	if m := d.model(); !m.ed.editing || m.ed.s.Cursor() != i || m.hasSelection() {
		t.Fatalf("a click or drag changed edit mode: editing %v cursor %d", m.ed.editing, m.ed.s.Cursor())
	}
	d.wheel(x, y, wheelUp)
	d.wheel(x, y, wheelUp)
	d.wheel(x, y, wheelDown)
	if got := d.model().ed.input.Value(); got != "2" {
		t.Errorf("input = %q after up, up, down from 1", got)
	}
	if !strings.Contains(yamlOf(d), "replicas: 1") {
		t.Error("the wheel must not commit")
	}
	for range 3 {
		d.wheel(x, y, wheelDown)
	}
	if m := d.model(); m.ed.input.Value() != "-1" || m.ed.status != "" { // replicas >= 0 is a curated rule of E2
		t.Errorf("input = %q status %q", m.ed.input.Value(), m.ed.status)
	}
	d.press("<esc>")

	editGoTo(t, d, "metadata.name")
	d.press("<enter>")
	d.wheel(x, y, wheelUp)
	if m := d.model(); m.ed.input.Value() != "coredns" || m.ed.detail.YOffset() != 0 {
		t.Error("the wheel does nothing on a string in edit mode")
	}
}

func TestWheelStopsAtTheLimit(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml"})
	editGoTo(t, d, "spec.template.spec.containers.ports.containerPort")
	d.press("<enter><bs><bs>2147483647")
	x, y := d.rowAt(0, 0)
	d.wheel(x, y, wheelUp)
	if m := d.model(); m.ed.input.Value() != "2147483647" || !strings.Contains(d.screen(), "at the maximum 2147483647") {
		t.Errorf("input %q:\n%s", m.ed.input.Value(), d.screen())
	}
}

func TestPickerWheelAndClickOnlyHighlight(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml"})
	editGoTo(t, d, "spec.template.spec.dnsPolicy")
	d.press("<enter>")
	p := d.model().ed.pick
	start := p.cursor
	x, y := d.rowAt(0, 0)
	d.wheel(x, y, wheelDown)
	if got := d.model().ed.pick.cursor; got != start+1 {
		t.Errorf("wheel moved the highlight to %d, want %d", got, start+1)
	}
	r := d.model().editOverlayRect()
	d.click(r.X+2, r.Y+2) // the first entry
	m := d.model()
	if m.ed.pick.cursor != 0 || m.ed.overlay != editOverlayPicker || !strings.Contains(yamlOf(d), "dnsPolicy: Default") {
		t.Errorf("a click only highlights: cursor %d overlay %v", m.ed.pick.cursor, m.ed.overlay)
	}
	d.press("<enter>")
	if !strings.Contains(yamlOf(d), "dnsPolicy: ClusterFirst\n") {
		t.Error("enter chooses the highlighted entry")
	}
}

func TestDragInTheObjectPaneSkipsTheMarkers(t *testing.T) {
	copies := recordCopies(t)
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml"})
	editGoTo(t, d, "spec.replicas")
	d.press("+<home>")
	i := rowIndex(d, "spec.replicas")
	x1, y1 := d.rowAt(i, 0)
	x2, y2 := d.rowAt(i+1, 30)
	d.drag(x1, y1, x2, y2)
	if len(*copies) != 1 {
		t.Fatalf("copies = %v", *copies)
	}
	got := (*copies)[0].text
	if got != "replicas: 2\nrevisionHistoryLimit: 0" {
		t.Errorf("copied %q", got)
	}
	if d.at(x1-2, y1) != "●" {
		t.Errorf("marker column = %q", d.at(x1-2, y1))
	}
}

func TestEditCopyOverlay(t *testing.T) {
	copies := recordCopies(t)
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml"})
	editGoTo(t, d, "spec.template.spec.containers.image")
	d.press("y")
	if d.model().ed.overlay != editOverlayCopy || !strings.Contains(d.screen(), "field path") {
		t.Fatalf("copy overlay:\n%s", d.screen())
	}
	d.press("y")
	if len(*copies) != 1 || (*copies)[0].text != "rancher/mirrored-coredns-coredns:1.14.0" {
		t.Errorf("yy copies the value (E3): %v", *copies)
	}
	d.press("yp")
	if len(*copies) != 2 || (*copies)[1].text != "spec.template.spec.containers.image" {
		t.Errorf("yp copied %v", *copies)
	}
}

// TEST-022: the command line takes the wheel and clicks like the
// problems list; prompts ignore the mouse.
func TestMouseOnTheE3Overlays(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml", resource: "metadata.labels"})
	d.press(":")
	r := d.model().cmdRect()
	d.wheel(r.X+2, r.Y+2, wheelDown)
	d.wheel(r.X+2, r.Y+2, wheelDown)
	if c := d.model().ed.cmd.cur; c != 2 {
		t.Errorf("wheel moves one entry per event: %d", c)
	}
	d.click(r.X+2, r.Y+2+4)
	if m := d.model(); m.ed.cmd.cur != 4 || m.ed.overlay != editOverlayCommand {
		t.Errorf("click highlights: %d", m.ed.cmd.cur)
	}
	d.click(0, r.Y+r.H+1)
	if d.model().ed.overlay != editOverlayNone {
		t.Error("a click outside closes")
	}

	d.press("a")
	before := editPath(d)
	d.click(5, 5)
	d.wheel(5, 5, wheelDown)
	if m := d.model(); !m.ed.editing || m.ed.s.Stage() != edit.StageKey || editPath(d) != before {
		t.Error("the key step ignores the mouse")
	}
	d.press("<esc>/x")
	d.click(5, 5)
	d.wheel(5, 5, wheelDown)
	if m := d.model(); !m.ed.find.open || m.ed.find.input.Value() != "x" {
		t.Error("the find prompt ignores the mouse")
	}
}
