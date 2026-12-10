package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ninlil/kubectl-curio/internal/clip"
	"github.com/ninlil/kubectl-curio/internal/term"
)

// autoscrollEvery is the pace of the autoscroll while a drag is held past
// the top or bottom edge of its pane.
const autoscrollEvery = 50 * time.Millisecond

// autoTickMsg scrolls the drag pane one line; ticks with an old seq are
// ignored.
type autoTickMsg struct{ seq int }

// autoTick starts the next autoscroll step. Tests replace it, because a tick
// command sleeps before it delivers its message.
var autoTick = func(seq int) tea.Cmd {
	return tea.Tick(autoscrollEvery, func(time.Time) tea.Msg { return autoTickMsg{seq} })
}

// paneID names the panes a selection can live in.
type paneID int

const (
	paneNone paneID = iota
	paneTree
	paneDetails
	paneOverlay
	paneObject // the rows of the edit screen
)

// dragState follows the left button from press to release: a release on the
// cell of the press is a click (RUL-002); a motion to another cell over a
// text pane starts a drag that selects text in that pane. It lives in the
// model, not in a screen, so that every screen with text panes can use it.
type dragState struct {
	pressed        bool
	pressX, pressY int
	pane           paneID   // the pane of the press, and of the selection
	press          clip.Pos // content position of the press
	dragging       bool
	sel            clip.Selection

	autoDir int // -1 above the pane, +1 below, 0 inside
	autoSeq int // never reset, so that an old tick stays old
	ptrX    int // pointer column during the drag
}

// textPane is a pane of text that a drag can select in. The tree pane, the
// details pane and the details overlay implement it.
type textPane interface {
	rect(m *Model) clip.Rect // screen cells of the text
	lines(m *Model) int      // content lines
	top(m *Model) int        // first visible content line
	scroll(m *Model, n int) bool
	text(m *Model, sel clip.Selection) string
}

// treeText is the rows of the tree.
type treeText struct{}

func (treeText) rect(m *Model) clip.Rect { return m.geometry().treeRect }
func (treeText) lines(m *Model) int      { return len(m.tv.t.Rows()) }
func (treeText) top(m *Model) int        { return m.tv.top }

// scroll moves the window over the rows and leaves the cursor where it is.
func (p treeText) scroll(m *Model, n int) bool {
	top := term.ScrollWindow(m.tv.top, n, p.rect(m).H, p.lines(m))
	moved := top != m.tv.top
	m.tv.top = top
	return moved
}

func (p treeText) text(m *Model, sel clip.Selection) string {
	return clip.TreeText(treeLines(m.tv.t.Rows(), m.glyphs, p.rect(m).W, m.view.hideTypes), sel)
}

// detailsText is the details pane of the full layout.
type detailsText struct{}

func (detailsText) rect(m *Model) clip.Rect { return m.geometry().detailRect }

// overlayText is the details overlay of the compact and minimal layouts.
type overlayText struct{}

func (overlayText) rect(m *Model) clip.Rect { return m.geometry().overlayRect }

func (detailsText) lines(m *Model) int                     { return len(m.details().lines) }
func (detailsText) top(m *Model) int                       { return m.details().YOffset() }
func (detailsText) scroll(m *Model, n int) bool            { return m.details().scroll(n) }
func (detailsText) text(m *Model, s clip.Selection) string { return detailSelection(m, s) }
func (overlayText) lines(m *Model) int                     { return len(m.details().lines) }
func (overlayText) top(m *Model) int                       { return m.details().YOffset() }
func (overlayText) scroll(m *Model, n int) bool            { return m.details().scroll(n) }
func (overlayText) text(m *Model, s clip.Selection) string { return detailSelection(m, s) }

// details is the details text of the screen shown.
func (m *Model) details() *detailView {
	if m.state == stateEdit {
		return &m.ed.detail
	}
	return &m.tv.detail
}

func detailSelection(m *Model, sel clip.Selection) string {
	d := m.details()
	return clip.DetailText(d.src, d.lines, sel)
}

// pane is the text pane with the given id; paneNone has none.
func (m *Model) pane(id paneID) textPane {
	switch id {
	case paneTree:
		return treeText{}
	case paneDetails:
		return detailsText{}
	case paneOverlay:
		return overlayText{}
	case paneObject:
		return objectText{}
	}
	return nil
}

// paneAt is the text pane under the cell x, y. With the details overlay open
// only the overlay counts, and the help and copy overlays have no text pane.
func (m *Model) paneAt(x, y int) paneID {
	if m.state == stateEdit {
		return m.editPaneAt(x, y)
	}
	if m.state != stateTree {
		return paneNone
	}
	g := m.geometry()
	switch {
	case m.tv.overlay == overlayDetails:
		if g.overlayRect.Contains(x, y) {
			return paneOverlay
		}
	case m.tv.overlay != overlayNone:
	case g.treeRect.Contains(x, y):
		return paneTree
	case g.detailRect.Contains(x, y):
		return paneDetails
	}
	return paneNone
}

// posAt is the content position under the cell x, y of pane p, limited to
// the last content line.
func (m *Model) posAt(p textPane, x, y int) clip.Pos {
	r := p.rect(m)
	line := max(0, min(p.top(m)+y-r.Y, p.lines(m)-1))
	return clip.Pos{Line: line, Col: x - r.X}
}

// clearSelection drops the highlight and any drag in progress; a pending
// autoscroll tick becomes stale.
func (m *Model) clearSelection() {
	m.drag = dragState{autoSeq: m.drag.autoSeq + 1}
}

// hasSelection reports whether a drag or a highlight is on screen.
func (m Model) hasSelection() bool { return m.drag.dragging || m.drag.sel.Active }

// press starts a click, and a drag when the press is on a line of a text
// pane.
func (m *Model) press(x, y int) {
	m.clearSelection()
	m.drag.pressed, m.drag.pressX, m.drag.pressY = true, x, y
	id := m.paneAt(x, y)
	if id == paneNone {
		return
	}
	p := m.pane(id)
	if p.top(m)+y-p.rect(m).Y >= p.lines(m) {
		return // below the last line
	}
	m.drag.pane, m.drag.press = id, m.posAt(p, x, y)
}

// motion follows the pointer with the left button held: the first motion to
// another cell starts the selection.
func (m *Model) motion(x, y int) tea.Cmd {
	d := &m.drag
	if !d.pressed || d.pane == paneNone {
		return nil
	}
	if !d.dragging {
		if x == d.pressX && y == d.pressY {
			return nil
		}
		d.dragging = true
		d.sel = clip.Selection{Anchor: d.press, End: d.press, Active: true}
	}
	return m.dragTo(x, y)
}

// dragTo moves the selection end to the pointer, kept inside the pane, and
// starts the autoscroll when the pointer is above or below it.
func (m *Model) dragTo(x, y int) tea.Cmd {
	d := &m.drag
	p := m.pane(d.pane)
	d.ptrX = x
	cx, cy, dir := p.rect(m).Clamp(x, y)
	d.sel.End = m.posAt(p, cx, cy)
	if dir == d.autoDir {
		return nil
	}
	d.autoDir = dir
	d.autoSeq++
	if dir == 0 {
		return nil
	}
	return autoTick(d.autoSeq)
}

// onAutoTick scrolls the drag pane one line while the pointer is held past
// its edge.
func (m Model) onAutoTick(msg autoTickMsg) (tea.Model, tea.Cmd) {
	d := &m.drag
	if msg.seq != d.autoSeq || !d.dragging || d.autoDir == 0 {
		return m, nil
	}
	p := m.pane(d.pane)
	if !p.scroll(&m, d.autoDir) {
		d.autoDir = 0
		return m, nil
	}
	r := p.rect(&m)
	y := r.Y
	if d.autoDir > 0 {
		y = r.Y + r.H - 1
	}
	cx, _, _ := r.Clamp(d.ptrX, y)
	d.sel.End = m.posAt(p, cx, y)
	return m, autoTick(d.autoSeq)
}

// endDrag finishes a drag at the release: the highlight stays and its text
// is copied.
func (m Model) endDrag(x, y int) (tea.Model, tea.Cmd) {
	d := &m.drag
	p := m.pane(d.pane)
	if cx, cy, dir := p.rect(&m).Clamp(x, y); dir == 0 {
		d.sel.End = m.posAt(p, cx, cy)
	}
	d.pressed, d.dragging, d.autoDir = false, false, 0
	d.autoSeq++
	text := p.text(&m, d.sel)
	if text == "" {
		m.clearSelection()
		return m, nil
	}
	cmd := m.copyText("", text)
	return m, cmd
}

// dragWheel scrolls the drag pane by n wherever the pointer is; the
// selection end follows the pointer, kept inside the pane.
func (m Model) dragWheel(x, y, n int) (tea.Model, tea.Cmd) {
	d := &m.drag
	p := m.pane(d.pane)
	p.scroll(&m, n)
	cx, cy, _ := p.rect(&m).Clamp(x, y)
	d.sel.End = m.posAt(p, cx, cy)
	d.ptrX = x
	return m, nil
}

// selectionFor styles the selected cells of lines of pane id, or is nil when
// the pane holds no selection.
func (m Model) selectionFor(id paneID) func(line string, i, width int) string {
	if m.drag.pane != id || !m.drag.sel.Active {
		return nil
	}
	sel := m.drag.sel
	return func(line string, i, width int) string { return m.highlight(line, sel, i, width) }
}

// highlight draws the selected cells of content line i, which has width
// text cells, in the Selection style.
func (m Model) highlight(line string, sel clip.Selection, i, width int) string {
	a, b, ok := sel.Cols(i, width)
	if !ok {
		return line
	}
	return ansi.Cut(line, 0, a) + ansi.ResetStyle +
		m.theme.Selection.Render(ansi.Strip(ansi.Cut(line, a, b))) +
		ansi.TruncateLeft(line, b, "")
}
