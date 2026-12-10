package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"

	"github.com/ninlil/kubectl-curio/internal/clip"
	"github.com/ninlil/kubectl-curio/internal/term"
)

// detailCell is the screen cell of column col of line i of the details pane.
func (d *driver) detailCell(i, col int) (x, y int) {
	r := d.model().geometry().detailRect
	return r.X + col, r.Y + i
}

// overlayCell is the screen cell of column col of line i of the details
// overlay.
func (d *driver) overlayCell(i, col int) (x, y int) {
	r := d.model().geometry().overlayRect
	return r.X + col, r.Y + i
}

// reversed reports whether the rendered screen has reverse video, the
// Selection role.
func reversed(d *driver) bool { return hasReverse(d.m.View().Content) }

func hasReverse(s string) bool { return strings.Contains(s, "[7") || strings.Contains(s, ";7") }

func (d *driver) wantNoSelection() {
	d.t.Helper()
	if m := d.model(); m.hasSelection() || m.drag.pressed {
		d.t.Errorf("a selection or drag is left: %+v", m.drag)
	}
	if reversed(d) {
		d.t.Error("the screen still shows a highlight")
	}
}

func TestPaneAtAndPosAt(t *testing.T) {
	for _, tt := range []struct {
		name string
		w, h int
	}{
		{"full 200x50", 200, 50},
		{"full 100x30", 100, 30},
		{"compact 80x24", 80, 24},
		{"minimal 60x10", 60, 10},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d := treeDriver(t, tt.w, tt.h, options{resource: "deploy"})
			m := d.model()
			g := m.geometry()
			at := func(x, y int, want paneID, what string) {
				t.Helper()
				if got := m.paneAt(x, y); got != want {
					t.Errorf("%s (%d,%d): pane %d, want %d", what, x, y, got, want)
				}
			}
			at(g.treeRect.X, g.treeRect.Y, paneTree, "first tree cell")
			at(g.treeRect.X+g.treeRect.W-1, g.treeRect.Y+g.treeRect.H-1, paneTree, "last tree cell")
			at(g.treeRect.X, 0, paneNone, "header")
			if g.layout == term.Full {
				at(g.treeRect.X-1, g.treeRect.Y, paneNone, "tree border")
				at(g.detailRect.X, g.detailRect.Y, paneDetails, "first details cell")
				at(g.detailRect.X-1, g.detailRect.Y, paneNone, "details border")
			}

			p := m.pane(paneTree)
			if got, want := m.posAt(p, g.treeRect.X+3, g.treeRect.Y+2), (clip.Pos{Line: 2, Col: 3}); got != want {
				t.Errorf("posAt = %+v, want %+v", got, want)
			}
			last := len(m.tv.t.Rows()) - 1
			if got := m.posAt(p, g.treeRect.X, g.treeRect.Y+g.treeRect.H-1); got.Line != last {
				t.Errorf("a position below the last row is on line %d, want %d", got.Line, last)
			}
			if g.layout == term.Full {
				if got, want := m.posAt(m.pane(paneDetails), g.detailRect.X+4, g.detailRect.Y+1), (clip.Pos{Line: 1, Col: 4}); got != want {
					t.Errorf("details posAt = %+v, want %+v", got, want)
				}
				return
			}

			d.press("i")
			m = d.model()
			g = m.geometry()
			at(g.overlayRect.X, g.overlayRect.Y, paneOverlay, "first overlay cell")
			at(g.overlayRect.X-1, g.overlayRect.Y, paneNone, "overlay border")
			at(0, g.treeRect.Y, paneNone, "tree under the overlay")
			if got, want := m.posAt(m.pane(paneOverlay), g.overlayRect.X+2, g.overlayRect.Y+1), (clip.Pos{Line: 1, Col: 2}); got != want {
				t.Errorf("overlay posAt = %+v, want %+v", got, want)
			}
			d.press("<esc>?")
			m = d.model()
			at(g.overlayRect.X, g.overlayRect.Y, paneNone, "help overlay")
			d.press("<esc>y")
			m = d.model()
			at(g.overlayRect.X, g.overlayRect.Y, paneNone, "copy overlay")
		})
	}
}

func TestDragInTheTreeCopiesTheRows(t *testing.T) {
	for _, tt := range []struct {
		name           string
		r1, c1, r2, c2 int
		want           string
	}{
		{"two rows", 1, 0, 2, 40, "apiVersion  string\nkind  string"},
		{"backward", 2, 40, 1, 0, "apiVersion  string\nkind  string"},
		{"glyphs blanked, siblings aligned", 3, 0, 4, 40, "metadata  ObjectMeta\nspec  DeploymentSpec"},
		{"partial first row", 1, 8, 2, 40, "ersion  string\n    kind  string"},
		{"one row", 4, 0, 4, 40, "spec  DeploymentSpec"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := recordCopies(t)
			d := treeDriver(t, 100, 30, options{resource: "deploy"})
			x1, y1 := rowCell(d, tt.r1, tt.c1)
			x2, y2 := rowCell(d, tt.r2, tt.c2)
			d.drag(x1, y1, x2, y2)

			if len(*got) != 1 || (*got)[0].text != tt.want {
				t.Fatalf("copied %+v, want %q", *got, tt.want)
			}
			d.wantCursor("") // a drag never moves the cursor
			if want := fmt.Sprintf("copied %d bytes", len(tt.want)); d.model().flash != want {
				t.Errorf("flash = %q, want %q", d.model().flash, want)
			}
			if !reversed(d) {
				t.Error("the selection is not highlighted")
			}
			checkFits(t, d, 100, 30)
		})
	}
}

func TestDragOverACutOffRowCopiesItsFullText(t *testing.T) {
	got := recordCopies(t)
	d := treeDriver(t, 60, 10, options{resource: "deploy"})
	goTo(t, d, "spec.template.spec.topologySpreadConstraints")
	m := d.model()
	r := m.geometry().treeRect
	lines := treeLines(m.tv.t.Rows(), m.glyphs, r.W, false)
	row := -1
	for i := m.tv.top; i < min(m.tv.top+r.H, len(lines)); i++ {
		if lines[i].Text != lines[i].Full {
			row = i
			break
		}
	}
	if row < 0 {
		t.Fatal("no visible row is cut off at 60 columns")
	}
	full := []rune(lines[row].Full)
	full[lines[row].Glyph] = ' '
	want := strings.TrimSpace(string(full))

	x, y := rowCell(d, row, 0)
	d.drag(x, y, r.X+r.W-1, y)
	if len(*got) != 1 || (*got)[0].text != want {
		t.Errorf("copied %+v, want %q", *got, want)
	}
}

func TestDragInTheDetailsKeepsTheSourceText(t *testing.T) {
	for _, tt := range []struct {
		name           string
		l1, c1, l2, c2 int
		want           string
	}{
		{"hard line break", 0, 0, 2, 40, "Deployment: Object\ntype defined in io.k8s.api.apps.v1.Deployment"},
		{"soft break keeps its space", 1, 0, 2, 40, "type defined in io.k8s.api.apps.v1.Deployment"},
		{"paragraph", 4, 0, 5, 40, "Deployment enables declarative updates for Pods and ReplicaSets."},
		{"backward", 5, 40, 4, 0, "Deployment enables declarative updates for Pods and ReplicaSets."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := recordCopies(t)
			d := treeDriver(t, 100, 30, options{resource: "deploy"})
			if !strings.Contains(d.model().tv.detail.src, tt.want) {
				t.Fatalf("the source lacks %q", tt.want)
			}
			x1, y1 := d.detailCell(tt.l1, tt.c1)
			x2, y2 := d.detailCell(tt.l2, tt.c2)
			d.drag(x1, y1, x2, y2)
			if len(*got) != 1 || (*got)[0].text != tt.want {
				t.Fatalf("copied %+v, want %q", *got, tt.want)
			}
			d.wantCursor("")
			if !reversed(d) {
				t.Error("the selection is not highlighted")
			}
		})
	}
}

func TestDragInTheDetailsOverlay(t *testing.T) {
	for _, sz := range [][2]int{{80, 15}, {60, 10}} {
		t.Run(fmt.Sprintf("%dx%d", sz[0], sz[1]), func(t *testing.T) {
			got := recordCopies(t)
			d := treeDriver(t, sz[0], sz[1], options{resource: "deploy"})
			d.press("i")
			r := d.model().geometry().overlayRect
			want := "Deployment: Object\ntype defined in io.k8s.api.apps.v1.Deployment"

			d.down(r.X-1, r.Y) // the border starts nothing
			d.move(r.X+5, r.Y+1)
			d.release(r.X+5, r.Y+1)
			if len(*got) != 0 {
				t.Fatalf("a press on the border copied %+v", *got)
			}

			x1, y1 := d.overlayCell(0, 0)
			x2, y2 := d.overlayCell(1, r.W-1)
			d.drag(x1, y1, x2, y2)
			if len(*got) != 1 || (*got)[0].text != want {
				t.Fatalf("copied %+v, want %q", *got, want)
			}
			d.wantCursor("")
			if d.model().tv.overlay != overlayDetails {
				t.Error("the drag closed the overlay")
			}
			if !reversed(d) {
				t.Error("the selection is not highlighted")
			}
			checkFits(t, d, sz[0], sz[1])
		})
	}
}

func TestDragStaysInsideItsPane(t *testing.T) {
	got := recordCopies(t)
	d := treeDriver(t, 100, 30, options{resource: "deploy"})
	g := d.model().geometry()
	x, y := rowCell(d, 1, 0)
	d.down(x, y)
	d.move(g.detailRect.X+5, g.treeRect.Y+2) // into the other pane, on row 2
	m := d.model()
	if end := m.drag.sel.End; end != (clip.Pos{Line: 2, Col: g.treeRect.W - 1}) {
		t.Errorf("selection end = %+v, want the last cell of row 2", end)
	}
	d.move(g.treeRect.X-1, g.treeRect.Y+2) // over the border
	if end := d.model().drag.sel.End; end != (clip.Pos{Line: 2, Col: 0}) {
		t.Errorf("selection end = %+v, want the first cell of row 2", end)
	}
	d.move(g.detailRect.X+5, g.treeRect.Y+2)
	d.release(g.detailRect.X+5, g.treeRect.Y+2)
	if want := "apiVersion  string\nkind  string"; len(*got) != 1 || (*got)[0].text != want {
		t.Errorf("copied %+v, want %q", *got, want)
	}
}

func TestPressesThatStartNoDrag(t *testing.T) {
	got := recordCopies(t)
	d := treeDriver(t, 100, 30, options{resource: "deploy"})
	g := d.model().geometry()
	below, belowY := rowCell(d, 8, 3) // the tree has six rows
	for _, c := range []struct {
		name string
		x, y int
	}{
		{"border", g.treeRect.X - 1, g.treeRect.Y},
		{"header", 5, 0},
		{"below the last row", below, belowY},
		{"footer", 5, 29},
	} {
		d.down(c.x, c.y)
		if m := d.model(); m.drag.pane != paneNone {
			t.Errorf("%s: the press started a drag in pane %d", c.name, m.drag.pane)
		}
		d.move(c.x+4, c.y)
		d.release(c.x+4, c.y)
		if m := d.model(); m.hasSelection() {
			t.Errorf("%s: the motion selected text: %+v", c.name, m.drag)
		}
	}
	if len(*got) != 0 || reversed(d) {
		t.Errorf("copied %+v", *got)
	}
	d.wantCursor("")
}

func TestAClickIsNotADrag(t *testing.T) {
	got := recordCopies(t)
	d := treeDriver(t, 100, 30, options{resource: "deploy"})
	d.click(rowCell(d, 2, 6))
	d.wantCursor("kind")
	if len(*got) != 0 || reversed(d) {
		t.Errorf("a click copied %+v", *got)
	}
}

// expandedTree opens all nodes below the root, so that the tree is longer
// than its pane.
func expandedTree(t *testing.T, w, h int) *driver {
	t.Helper()
	d := treeDriver(t, w, h, options{resource: "deploy"})
	d.press("*")
	if m := d.model(); len(m.tv.t.Rows()) <= m.geometry().treeH+3 {
		t.Fatalf("%d rows do not need scrolling in %d", len(m.tv.t.Rows()), m.geometry().treeH)
	}
	return d
}

func TestAutoscrollInTheTree(t *testing.T) {
	got := recordCopies(t)
	d := expandedTree(t, 80, 15)
	r := d.model().geometry().treeRect
	rows := len(d.model().tv.t.Rows())

	d.down(r.X+2, r.Y+r.H-1)
	d.move(r.X+10, r.Y+r.H) // below the pane
	if d.cmd == nil {
		t.Fatal("no autoscroll tick")
	}
	m := d.model()
	top := m.tv.top
	d.tick()
	m = d.model()
	if m.tv.top != top+1 {
		t.Errorf("top = %d, want %d", m.tv.top, top+1)
	}
	if m.drag.sel.End.Line != m.tv.top+r.H-1 {
		t.Errorf("selection end on line %d, want the last visible line %d", m.drag.sel.End.Line, m.tv.top+r.H-1)
	}
	if d.cmd == nil {
		t.Fatal("the autoscroll stopped early")
	}
	pending := d.cmd

	d.send(autoTickMsg{seq: m.drag.autoSeq - 1}) // a stale tick
	if d.model().tv.top != m.tv.top {
		t.Error("a stale tick scrolled")
	}
	d.cmd = pending

	for i := 0; d.cmd != nil; i++ {
		if i > rows {
			t.Fatal("the autoscroll never stops")
		}
		d.tick()
	}
	m = d.model()
	if m.tv.top != rows-r.H || m.drag.sel.End.Line != rows-1 {
		t.Errorf("top = %d end = %+v, want the window at the end", m.tv.top, m.drag.sel.End)
	}
	if m.tv.t.Cursor() != 0 {
		t.Errorf("the cursor moved to %d", m.tv.t.Cursor())
	}

	d.release(r.X+10, r.Y+r.H)
	// from the pressed row (line r.H-1) to the last row
	if len(*got) != 1 || strings.Count((*got)[0].text, "\n")+1 != rows-(r.H-1) {
		t.Errorf("copied %+v, want %d lines", *got, rows-(r.H-1))
	}
	seq, top := d.model().drag.autoSeq, d.model().tv.top
	d.send(autoTickMsg{seq: seq - 1})
	d.send(autoTickMsg{seq: seq})
	if d.model().tv.top != top || d.cmd != nil {
		t.Error("a tick after the release scrolled")
	}
}

func TestAutoscrollUpInTheTree(t *testing.T) {
	d := expandedTree(t, 80, 15)
	r := d.model().geometry().treeRect
	d.press("G") // the cursor and the window go to the end
	top := d.model().tv.top
	if top == 0 {
		t.Fatal("the tree did not scroll")
	}
	cursor := d.model().tv.t.Cursor()

	d.down(r.X+2, r.Y)
	d.move(r.X+10, 0) // above the pane
	for i := 0; d.cmd != nil; i++ {
		if i > 2000 {
			t.Fatal("the autoscroll never stops")
		}
		d.tick()
	}
	m := d.model()
	if m.tv.top != 0 || m.drag.sel.End.Line != 0 {
		t.Errorf("top = %d end = %+v, want the window at the start", m.tv.top, m.drag.sel.End)
	}
	if m.tv.t.Cursor() != cursor {
		t.Error("the cursor moved")
	}
	if m.drag.sel.Anchor.Line != top {
		t.Errorf("the anchor moved to line %d, want %d", m.drag.sel.Anchor.Line, top)
	}
}

func TestAutoscrollInTheDetailsPaneAndOverlay(t *testing.T) {
	tests := []struct {
		name    string
		w, h    int
		overlay bool
	}{
		{"details pane", 100, 20, false},
		{"overlay in the compact layout", 80, 15, true},
		{"overlay in the minimal layout", 60, 10, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := recordCopies(t)
			d := treeDriver(t, tt.w, tt.h, options{resource: "deploy"})
			goTo(t, d, "spec.template.spec.volumes.ephemeral.volumeClaimTemplate.spec.dataSourceRef")
			if tt.overlay {
				d.press("i")
			}
			m := d.model()
			r := m.geometry().detailRect
			cell := d.detailCell
			if tt.overlay {
				r, cell = m.geometry().overlayRect, d.overlayCell
			}
			if len(m.tv.detail.lines) <= r.H+2 {
				t.Fatalf("%d lines do not need scrolling in %d", len(m.tv.detail.lines), r.H)
			}
			cursor := m.tv.t.Cursor()

			x, y := cell(0, 0)
			d.down(x, y)
			right := r.X + r.W - 1
			d.move(right, r.Y+r.H) // below the text, at its right edge
			for i := 0; d.cmd != nil; i++ {
				if i > 500 {
					t.Fatal("the autoscroll never stops")
				}
				d.tick()
			}
			m = d.model()
			n := len(m.tv.detail.lines)
			if m.tv.detail.YOffset() != n-r.H || m.drag.sel.End.Line != n-1 {
				t.Errorf("offset = %d end = %+v, want the end of the %d lines", m.tv.detail.YOffset(), m.drag.sel.End, n)
			}
			if m.tv.t.Cursor() != cursor {
				t.Error("the cursor moved")
			}
			d.release(right, r.Y+r.H)
			if len(*got) != 1 {
				t.Fatalf("copied %+v", *got)
			}
			src := strings.Split(m.tv.detail.src, "\n")
			for i, l := range src {
				src[i] = strings.TrimRight(l, " ")
			}
			if want := strings.Join(src, "\n"); (*got)[0].text != want {
				t.Errorf("copied %q, want the whole text %q", (*got)[0].text, want)
			}
		})
	}
}

func TestWheelWhileDragging(t *testing.T) {
	got := recordCopies(t)
	d := expandedTree(t, 80, 15)
	r := d.model().geometry().treeRect

	d.down(r.X+2, r.Y+1)
	d.move(r.X+10, r.Y+3)
	d.wheel(r.X+10, r.Y+3, wheelDown) // the pointer stays on the third row
	m := d.model()
	if m.tv.top != 3 || m.tv.t.Cursor() != 0 || d.cmd != nil {
		t.Errorf("top = %d cursor = %d cmd = %v, want the window scrolled by 3 only", m.tv.top, m.tv.t.Cursor(), d.cmd != nil)
	}
	if end := m.drag.sel.End; end.Line != 3+3 { // the pointer is on the third row of the window
		t.Errorf("selection end on line %d, want 6", end.Line)
	}
	d.wheel(0, 0, wheelUp) // anywhere on the screen; the end follows the pointer, kept inside the pane
	m = d.model()
	if m.tv.top != 0 || m.drag.sel.End.Line != 0 {
		t.Errorf("top = %d end = %+v after the wheel up, want the pointer on the first row", m.tv.top, m.drag.sel.End)
	}
	d.release(r.X, r.Y)
	if len(*got) != 1 {
		t.Errorf("copied %+v", *got)
	}
}

func TestSelectionIsClearedByKeysResizeToggleAndTextChange(t *testing.T) {
	selected := func(t *testing.T) *driver {
		t.Helper()
		recordCopies(t)
		d := treeDriver(t, 100, 30, options{resource: "deploy"})
		x1, y1 := rowCell(d, 1, 0)
		x2, y2 := rowCell(d, 2, 40)
		d.drag(x1, y1, x2, y2)
		if !reversed(d) {
			t.Fatal("no highlight to clear")
		}
		return d
	}

	t.Run("a key", func(t *testing.T) {
		d := selected(t)
		d.press("j")
		d.wantNoSelection()
	})
	t.Run("the mouse toggle", func(t *testing.T) {
		d := selected(t)
		d.press("m")
		d.wantNoSelection()
		if d.model().mouse {
			t.Error("capture is still on")
		}
	})
	t.Run("a resize", func(t *testing.T) {
		d := selected(t)
		d.send(sizeMsg(90, 30))
		d.wantNoSelection()
	})
	t.Run("a new press", func(t *testing.T) {
		d := selected(t)
		d.down(rowCell(d, 4, 3))
		if reversed(d) {
			t.Error("a press left the highlight")
		}
	})
	t.Run("esc is consumed", func(t *testing.T) {
		d := selected(t)
		d.press("<esc>")
		d.wantNoSelection()
		if d.model().state != stateTree {
			t.Fatal("esc with a highlight left the tree")
		}
		d.press("<esc>")
		if d.model().state != statePicker {
			t.Error("the next esc should go back to the picker")
		}
	})
	t.Run("a key during the drag copies nothing", func(t *testing.T) {
		got := recordCopies(t)
		d := treeDriver(t, 100, 30, options{resource: "deploy"})
		x1, y1 := rowCell(d, 1, 0)
		x2, y2 := rowCell(d, 2, 40)
		d.down(x1, y1)
		d.move(x2, y2)
		d.press("j")
		d.release(x2, y2)
		d.wantNoSelection()
		if len(*got) != 0 {
			t.Errorf("copied %+v", *got)
		}
	})
	t.Run("a change of the details text", func(t *testing.T) {
		got := recordCopies(t)
		d := treeDriver(t, 100, 30, options{resource: "deploy"})
		x1, y1 := d.detailCell(4, 0)
		x2, y2 := d.detailCell(5, 40)
		d.drag(x1, y1, x2, y2)
		if len(*got) != 1 || !reversed(d) {
			t.Fatal("no selection in the details")
		}
		g := d.model().geometry()
		d.wheel(g.treeRect.X, g.treeRect.Y, wheelDown) // the cursor moves, the details do not follow yet
		if !reversed(d) {
			t.Error("the highlight went away before the text changed")
		}
		d.tick()
		d.wantNoSelection()
	})
	t.Run("closing the overlay", func(t *testing.T) {
		recordCopies(t)
		d := treeDriver(t, 80, 15, options{resource: "deploy"})
		d.press("i")
		x1, y1 := d.overlayCell(0, 0)
		x2, y2 := d.overlayCell(1, 30)
		d.drag(x1, y1, x2, y2)
		d.click(0, 14) // outside the box
		if d.model().tv.overlay != overlayNone {
			t.Fatal("the overlay is still open")
		}
		d.wantNoSelection()
	})
}

func TestDragEverywhere(t *testing.T) {
	for _, tt := range []struct {
		name  string
		w, h  int
		ascii bool
	}{
		{"full", 100, 30, false},
		{"full wide", 200, 50, false},
		{"full ascii", 100, 30, true},
		{"compact", 80, 15, false},
		{"compact ascii", 80, 15, true},
		{"minimal", 60, 10, false},
		{"minimal ascii", 60, 10, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := recordCopies(t)
			d := treeDriver(t, tt.w, tt.h, options{resource: "deploy", ascii: tt.ascii})
			x1, y1 := rowCell(d, 1, 0)
			x2, y2 := rowCell(d, 2, 40)
			d.drag(x1, y1, x2, y2)
			if want := "apiVersion  string\nkind  string"; len(*got) != 1 || (*got)[0].text != want {
				t.Fatalf("copied %+v, want %q", *got, want)
			}
			d.wantCursor("")
			checkFits(t, d, tt.w, tt.h)
			raw := d.m.View().Content
			if out := through(colorprofile.ASCII, raw); !hasReverse(out) {
				t.Error("the highlight is lost without colors")
			}

			if g := d.model().geometry(); g.layout == term.Full {
				x1, y1 = d.detailCell(4, 0)
				x2, y2 = d.detailCell(5, 40)
			} else {
				d.press("i")
				x1, y1 = d.overlayCell(0, 0)
				x2, y2 = d.overlayCell(1, 40)
			}
			d.drag(x1, y1, x2, y2)
			if len(*got) != 2 || (*got)[1].text == "" {
				t.Fatalf("copied %+v", *got)
			}
			d.wantCursor("")
			checkFits(t, d, tt.w, tt.h)
			if !reversed(d) {
				t.Error("the details selection is not highlighted")
			}
		})
	}
}
