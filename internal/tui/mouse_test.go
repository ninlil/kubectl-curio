package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/ninlil/kubectl-curio/internal/clip"
	"github.com/ninlil/kubectl-curio/internal/cluster"
)

// longDetails opens a field whose details are taller than the pane at
// 100x20 and the overlay at 60x10.
const longDetails = "deploy.metadata.finalizers"

func TestWheelScrollsTheDetailsPaneOnlyUnderThePointer(t *testing.T) {
	d := treeDriver(t, 100, 20, options{resource: longDetails})
	g := d.model().geometry()
	d.wheel(g.detailRect.X+2, 19, wheelDown) // the help line below the panes
	if yoffset(d) != 0 {
		t.Fatal("the wheel outside the details pane must not scroll it")
	}
	d.wheel(g.detailRect.X+2, g.detailRect.Y+2, wheelDown)
	if yoffset(d) != wheelStep {
		t.Errorf("offset = %d, want %d", yoffset(d), wheelStep)
	}
	d.wheel(g.detailPane.X, g.detailPane.Y, wheelDown) // on the border of the details pane
	if yoffset(d) != 2*wheelStep {
		t.Errorf("offset = %d after a wheel over the border", yoffset(d))
	}
	d.wheel(g.detailRect.X, g.detailRect.Y, wheelUp)
	if yoffset(d) != wheelStep {
		t.Errorf("offset = %d after wheel up", yoffset(d))
	}
	d.wheel(0, 0, wheelUp) // the header
	if yoffset(d) != wheelStep {
		t.Error("the wheel over the header does nothing")
	}
	d.wantCursor("metadata.finalizers")
}

func TestWheelScrollsTheDetailsOverlayAnywhere(t *testing.T) {
	d := treeDriver(t, 60, 10, options{resource: longDetails})
	d.press("i")
	d.wheel(0, 9, wheelDown) // outside the box
	if yoffset(d) != wheelStep {
		t.Errorf("offset = %d", yoffset(d))
	}
	d.wheel(30, 5, wheelUp)
	if yoffset(d) != 0 {
		t.Errorf("offset = %d", yoffset(d))
	}
	d.wantCursor("metadata.finalizers")

	d.press("<esc>?")
	before := d.screen()
	d.wheel(30, 5, wheelDown)
	if d.screen() != before {
		t.Error("the help overlay ignores the wheel")
	}
}

func TestWheelMovesThePickerByThreeAndClamps(t *testing.T) {
	d := pickerDriver(t, 80, 24, options{})
	d.wheel(10, 5, wheelDown)
	if got := d.model().picker.cursor; got != 3 {
		t.Errorf("cursor = %d, want 3", got)
	}
	d.wheel(10, 0, wheelUp) // anywhere on the picker
	d.wheel(10, 0, wheelUp)
	if got := d.model().picker.cursor; got != 0 {
		t.Errorf("cursor = %d, want 0", got)
	}
	d.press("rol")
	n := len(d.model().picker.matches)
	if n < 4 {
		t.Fatalf("%d matches", n)
	}
	for range n {
		d.wheel(10, 5, wheelDown)
	}
	if got := d.model().picker.cursor; got != n-1 {
		t.Errorf("cursor = %d, want the last of %d", got, n)
	}
}

func TestOtherButtonsAndTheHorizontalWheelAreIgnored(t *testing.T) {
	d := treeDriver(t, 100, 20, options{resource: longDetails})
	g := d.model().geometry()
	x, y := g.detailRect.X+2, g.detailRect.Y+2
	d.wheel(x, y, wheelLeft)
	d.wheel(x, y, wheelRight)
	d.send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseRight})
	d.send(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseRight})
	if yoffset(d) != 0 || d.cmd != nil {
		t.Errorf("offset = %d", yoffset(d))
	}

	p := pickerDriver(t, 80, 24, options{})
	p.wheel(10, 5, wheelRight)
	if p.model().picker.cursor != 0 {
		t.Error("the horizontal wheel moved the picker")
	}
}

func TestMouseIsIgnoredWhenNothingInteractiveIsShown(t *testing.T) {
	t.Run("loading", func(t *testing.T) {
		d := newDriver(t, 80, 24, options{})
		d.wheel(10, 5, wheelDown)
		if d.cmd != nil || d.model().state != stateLoading {
			t.Error("the wheel acted while loading")
		}
	})
	t.Run("opening", func(t *testing.T) {
		d := pickerDriver(t, 80, 24, options{})
		d.press("<enter>") // the document request is pending
		d.wheel(10, 5, wheelDown)
		if !d.model().opening || d.model().picker.cursor != 0 {
			t.Error("the wheel acted while opening")
		}
	})
	t.Run("failed", func(t *testing.T) {
		d := newDriver(t, 80, 24, options{source: failingSource{Source: cluster.NewFixture(testdata), err: errBoom}})
		d.start()
		d.wheel(10, 5, wheelDown)
		d.click(10, 5)
		if d.model().state != stateFailed || d.cmd != nil {
			t.Error("the mouse acted after a failure")
		}
	})
	t.Run("too small", func(t *testing.T) {
		d := treeDriver(t, 100, 20, options{resource: longDetails})
		g := d.model().geometry()
		d.send(sizeMsg(59, 10))
		d.wheel(g.detailRect.X+1, g.detailRect.Y+1, wheelDown)
		d.send(sizeMsg(100, 20))
		if yoffset(d) != 0 {
			t.Error("the wheel acted below 60x10")
		}
	})
	t.Run("capture off", func(t *testing.T) {
		d := treeDriver(t, 100, 20, options{resource: longDetails, noMouse: true})
		g := d.model().geometry()
		d.wheel(g.detailRect.X+1, g.detailRect.Y+1, wheelDown)
		if yoffset(d) != 0 {
			t.Error("the wheel acted with capture off")
		}
		d.press("m")
		d.wheel(g.detailRect.X+1, g.detailRect.Y+1, wheelDown)
		if yoffset(d) != wheelStep {
			t.Error("the wheel should act once m turns capture on")
		}
	})
}

type boom struct{}

func (boom) Error() string { return "boom" }

var errBoom = boom{}

// tick delivers the debounce tick the last wheel event returned.
func (d *driver) tick() {
	d.t.Helper()
	if d.cmd == nil {
		d.t.Fatal("no tick pending")
	}
	cmd := d.cmd
	d.cmd = nil
	d.send(cmd())
}

func TestWheelOverTheTreeMovesThreeRowsAndClamps(t *testing.T) {
	for _, s := range []struct {
		name string
		w, h int
	}{{"full", 100, 30}, {"compact", 60, 13}, {"minimal", 60, 10}} {
		t.Run(s.name, func(t *testing.T) {
			d := treeDriver(t, s.w, s.h, options{resource: "deploy"})
			g := d.model().geometry()
			x, y := g.treeRect.X+3, g.treeRect.Y+1
			d.wheel(x, y, wheelDown)
			if got := d.model().tv.t.Cursor(); got != 3 {
				t.Errorf("cursor = %d, want 3", got)
			}
			if _, ok := d.cmd().(wheelTickMsg); !ok {
				t.Error("the wheel should start the debounce tick")
			}
			d.wheel(x, y, wheelUp)
			d.wheel(x, y, wheelUp)
			if got := d.model().tv.t.Cursor(); got != 0 {
				t.Errorf("cursor = %d, want 0", got)
			}
			n := len(d.model().tv.t.Rows())
			for range n {
				d.wheel(x, y, wheelDown)
			}
			if got := d.model().tv.t.Cursor(); got != n-1 {
				t.Errorf("cursor = %d, want the last row %d", got, n-1)
			}
			checkFits(t, d, s.w, s.h)
			if !strings.Contains(d.screen(), d.model().tv.t.Selected().Field.Name) {
				t.Errorf("the window should follow the cursor:\n%s", d.screen())
			}
		})
	}
}

func TestWheelOverTheTreePaneBorderMovesTheTree(t *testing.T) {
	d := treeDriver(t, 100, 30, options{resource: "deploy"})
	g := d.model().geometry()
	d.wheel(g.treePane.X, g.treePane.Y+3, wheelDown)
	if got := d.model().tv.t.Cursor(); got != 3 {
		t.Errorf("cursor = %d, want 3", got)
	}
}

func TestDetailsFollowTheWheelOnlyAfterTheLatestTick(t *testing.T) {
	d := treeDriver(t, 100, 30, options{resource: "deploy"})
	g := d.model().geometry()
	x, y := g.treeRect.X+3, g.treeRect.Y+1
	before := d.model().tv.detail.src

	d.wheel(x, y, wheelDown)
	first := d.cmd
	d.wheel(x, y, wheelDown)
	if d.model().tv.detail.src != before {
		t.Fatal("the details must not follow each wheel event")
	}
	d.cmd = first
	d.tick() // an older tick
	if d.model().tv.detail.src != before {
		t.Error("an older tick must not rebuild the details")
	}
	d.wheel(x, y, wheelUp)
	d.tick()
	want := d.model().tv.t.Selected().Field.Detail()
	if got := d.model().tv.detail.src; got != want || got == before {
		t.Errorf("the latest tick should rebuild the details, got %q", got)
	}
	if !strings.Contains(d.screen(), strings.SplitN(want, "\n", 2)[0]) {
		t.Errorf("details not shown:\n%s", d.screen())
	}

	d.wheel(x, y, wheelDown)
	d.press("<down>") // keys update at once
	if got, want := d.model().tv.detail.src, d.model().tv.t.Selected().Field.Detail(); got != want {
		t.Errorf("a key after the wheel should update the details at once, got %q", got)
	}
}

// rowCell is the screen cell of column col of visible tree row i.
func rowCell(d *driver, i, col int) (x, y int) {
	m := d.model()
	r := m.geometry().treeRect
	return r.X + col, r.Y + i - m.tv.top
}

// checkTreeClicks runs the click cases on a fresh deploy tree: rows are
// 0 Deployment, 1 apiVersion, 2 kind, 3 metadata (closed), 4 spec, 5 status.
func checkTreeClicks(t *testing.T, d *driver) {
	t.Helper()
	d.click(rowCell(d, 2, 6))
	d.wantCursor("kind")

	before := d.screen()
	d.click(rowCell(d, 2, 4)) // the selected row again
	if d.screen() != before {
		t.Error("a click on the selected row must change nothing")
	}

	d.click(rowCell(d, 1, 2)) // the glyph cell of a leaf only selects
	d.wantCursor("apiVersion")

	d.click(rowCell(d, 3, 2)) // the expander of metadata
	d.wantCursor("metadata")
	if !d.model().tv.t.Selected().Expanded {
		t.Error("a click on the expander should open the row")
	}
	d.click(rowCell(d, 3, 2))
	if d.model().tv.t.Selected().Expanded {
		t.Error("a second click on the expander should close the row")
	}
	if got := d.model().tv.detail.src; !strings.HasPrefix(got, "metadata:") {
		t.Errorf("the details should follow a click at once: %q", got)
	}

	d.click(rowCell(d, 0, 0)) // the root's expander selects it; the root stays open, as with enter
	d.wantCursor("")
	if n := len(d.model().tv.t.Rows()); n != 6 {
		t.Errorf("rows = %d, want 6", n)
	}
}

func TestClicksOnTheTreeRows(t *testing.T) {
	for _, s := range []struct {
		name string
		w, h int
	}{{"full", 100, 30}, {"compact", 60, 13}, {"minimal", 60, 10}} {
		t.Run(s.name, func(t *testing.T) {
			checkTreeClicks(t, treeDriver(t, s.w, s.h, options{resource: "deploy"}))
		})
	}
	t.Run("after a resize", func(t *testing.T) {
		d := treeDriver(t, 100, 30, options{resource: "deploy"})
		d.send(sizeMsg(60, 10))
		checkTreeClicks(t, d)
		d.send(sizeMsg(100, 30))
		d.press("g")
		checkTreeClicks(t, d)
	})
}

func TestClickOnAScrolledTree(t *testing.T) {
	d := treeDriver(t, 60, 10, options{resource: "deploy.spec.template.spec"})
	top := d.model().tv.top
	if top == 0 {
		t.Fatal("the tree should be scrolled")
	}
	want := d.model().tv.t.Rows()[top+1]
	x, y := rowCell(d, top+1, 2*want.Depth+2)
	d.click(x, y)
	d.wantCursor(joinPath(want.Path))
}

func TestClicksOutsideTheRowsDoNothing(t *testing.T) {
	d := treeDriver(t, 100, 30, options{resource: "deploy"})
	g := d.model().geometry()
	before := d.screen()
	for _, c := range []struct {
		name string
		x, y int
	}{
		{"header", 5, 0},
		{"top border", 5, 1},
		{"left border", 0, 4},
		{"right border of the tree pane", g.treeRect.X + g.treeRect.W, 4},
		{"past the last row", 5, g.treeRect.Y + 7},
		{"details pane", g.detailRect.X + 3, g.detailRect.Y + 2},
		{"footer", 5, 29},
	} {
		d.click(c.x, c.y)
		d.wantCursor("")
		if d.screen() != before {
			t.Errorf("%s: the screen changed", c.name)
		}
	}
}

func TestPressAndReleaseOnDifferentCellsIsNoClick(t *testing.T) {
	d := treeDriver(t, 100, 30, options{resource: "deploy"})
	x, y := rowCell(d, 2, 4)
	d.down(x, y)
	d.release(x+1, y)
	d.wantCursor("")
	d.drag(x, y, x, y+1)
	d.wantCursor("")
	x, y = rowCell(d, 3, 2)
	d.drag(x, y, x+1, y) // from the expander
	if d.model().tv.t.Rows()[3].Expanded {
		t.Error("a drag from the expander must not toggle")
	}
	d.release(x, y) // a release without a press
	d.wantCursor("")
}

func TestClickClearsTheFlashButTheWheelDoesNot(t *testing.T) {
	d := treeDriver(t, 100, 30, options{resource: "deploy"})
	d.press("mm")
	x, y := rowCell(d, 1, 3)
	d.wheel(x, y, wheelDown)
	if d.model().flash == "" {
		t.Error("the wheel must keep the flash")
	}
	d.click(5, 0)
	if d.model().flash != "" {
		t.Error("a click should clear the flash")
	}
}

func TestClickOnTheDescriptionLineOpensTheDetails(t *testing.T) {
	for _, s := range []struct{ w, h int }{{80, 24}, {60, 13}} {
		d := treeDriver(t, s.w, s.h, options{resource: "deploy"})
		r := d.model().geometry().descRect
		d.click(r.X+r.W/2, r.Y)
		if d.model().tv.overlay != overlayDetails {
			t.Errorf("%dx%d: the description line should open the details", s.w, s.h)
		}
		checkFits(t, d, s.w, s.h)
		if g := d.model().geometry(); d.at(g.overlayRect.X, g.overlayRect.Y) != "D" {
			t.Errorf("%dx%d: details not shown:\n%s", s.w, s.h, d.screen())
		}
	}
	d := treeDriver(t, 100, 30, options{resource: "deploy"})
	if r := d.model().geometry().descRect; r != (clip.Rect{}) {
		t.Errorf("the full layout has no description line: %+v", r)
	}
}

func TestClickOutsideAnOverlayClosesIt(t *testing.T) {
	for _, open := range []string{"i", "?"} {
		d := treeDriver(t, 60, 10, options{resource: "deploy"})
		d.press(open)
		want := d.model().tv.overlay
		b := d.model().geometry().overlayBox
		d.click(b.X+b.W/2, b.Y+b.H/2)
		d.click(b.X, b.Y) // the border is inside the box
		if d.model().tv.overlay != want {
			t.Errorf("%s: a click inside the box must keep the overlay", open)
		}
		d.wantCursor("")
		d.click(b.X+b.W, b.Y+1) // right of the box
		if d.model().tv.overlay != overlayNone {
			t.Errorf("%s: a click outside the box should close the overlay", open)
		}
		d.wantCursor("")
		checkFits(t, d, 60, 10)
	}

	d := treeDriver(t, 80, 24, options{resource: "deploy"})
	d.press("<down>?")
	d.click(0, 0) // the header is outside the box too
	if d.model().tv.overlay != overlayNone {
		t.Error("a click on the header should close the help")
	}
	d.wantCursor("apiVersion")
}
