package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/ninlil/kubectl-curio/internal/term"
)

// wheelStep is how many rows, lines or entries one wheel event moves.
const wheelStep = 3

// wheelDebounce is how long the details wait for the wheel over the tree
// to stop before they follow the cursor.
const wheelDebounce = 100 * time.Millisecond

// wheelTickMsg rebuilds the details after the wheel over the tree; only the
// tick of the latest wheel event counts.
type wheelTickMsg struct{ seq int }

// wheelTick starts the debounce. Tests replace it, because a tick command
// sleeps before it delivers its message.
var wheelTick = func(seq int) tea.Cmd {
	return tea.Tick(wheelDebounce, func(time.Time) tea.Msg { return wheelTickMsg{seq} })
}

// wheelDelta is -wheelStep for the wheel up, +wheelStep for the wheel down
// and 0 for anything else, including the horizontal wheel.
func wheelDelta(msg tea.MouseMsg) int {
	if _, ok := msg.(tea.MouseWheelMsg); !ok {
		return 0
	}
	switch msg.Mouse().Button {
	case tea.MouseWheelUp:
		return -wheelStep
	case tea.MouseWheelDown:
		return wheelStep
	}
	return 0
}

// onMouse handles a mouse message. A left press is remembered and its
// release on the same cell is a click; a motion to another cell over a text
// pane is a drag that selects text and copies it on release; the wheel acts
// at once. Mouse messages are ignored while nothing interactive is shown and
// while capture is off.
func (m Model) onMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if !m.mouse || m.busy() || term.LayoutFor(m.width, m.height) == term.TooSmall ||
		m.state == stateTree && m.tv.find.open {
		return m, nil
	}
	mo := msg.Mouse()
	switch msg.(type) {
	case tea.MouseClickMsg:
		if mo.Button == tea.MouseLeft {
			m.flash, m.flashErr = "", false
			m.press(mo.X, mo.Y)
		}
	case tea.MouseMotionMsg:
		if mo.Button == tea.MouseLeft {
			cmd := m.motion(mo.X, mo.Y)
			return m, cmd
		}
	case tea.MouseReleaseMsg:
		d := m.drag
		if !d.pressed {
			return m, nil
		}
		if d.dragging {
			return m.endDrag(mo.X, mo.Y)
		}
		m.clearSelection()
		if d.pressX == mo.X && d.pressY == mo.Y {
			return m.clickAt(mo.X, mo.Y)
		}
	case tea.MouseWheelMsg:
		if n := wheelDelta(msg); n != 0 {
			if m.drag.dragging {
				return m.dragWheel(mo.X, mo.Y, n)
			}
			return m.wheelAt(mo.X, mo.Y, n)
		}
	}
	return m, nil
}

// clickAt handles a click on the cell x, y, routed by state, then overlay.
func (m Model) clickAt(x, y int) (tea.Model, tea.Cmd) {
	g := m.geometry()
	switch {
	case m.state == statePicker:
		m.pickerClick(x, y)
	case m.state == stateEdit:
		m.editClick(x, y)
	case m.state != stateTree:
	case m.tv.overlay == overlayView:
		m.viewClick(x, y)
	case m.tv.overlay == overlayNewObject: // modal: a click changes nothing
	case m.tv.overlay != overlayNone:
		if !m.overlayRect().Contains(x, y) {
			m.closeOverlay()
		}
	case g.descRect.Contains(x, y):
		m.openDetails()
	default:
		m.treeClick(x, y)
	}
	return m, nil
}

// wheelAt handles n wheel steps with the pointer on x, y, routed by state,
// then overlay.
func (m Model) wheelAt(x, y, n int) (tea.Model, tea.Cmd) {
	switch {
	case m.state == statePicker:
		m.picker.move(n)
	case m.state == stateEdit:
		return m.editWheel(x, y, n)
	case m.state != stateTree:
	case m.tv.overlay == overlayDetails: // anywhere on the screen
		scrollDetail(&m, n)
	case m.tv.overlay == overlayNone:
		return m.treeWheel(x, y, n)
	}
	return m, nil
}

// treeClick selects the row under the pointer; on the expander glyph it
// also toggles the row. A click on the selected row does nothing more.
func (m *Model) treeClick(x, y int) {
	r := m.geometry().treeRect
	t := m.tv.t
	i := m.tv.top + y - r.Y
	if !r.Contains(x, y) || i >= len(t.Rows()) {
		return
	}
	row := t.Rows()[i]
	switch {
	case x-r.X == 2*row.Depth && row.Expandable():
		t.MoveTo(i)
		t.Toggle()
	case i == t.Cursor():
		return
	default:
		t.MoveTo(i)
	}
	m.syncTree()
}

// treeWheel moves the cursor with the wheel over the tree, or scrolls the
// details pane under the pointer. The details follow the cursor only once
// the wheel stops (wheelTickMsg).
func (m Model) treeWheel(x, y, n int) (tea.Model, tea.Cmd) {
	g := m.geometry()
	treeZone := g.treeRect
	if g.layout == term.Full {
		treeZone = g.treePane
	}
	switch {
	case treeZone.Contains(x, y):
		m.tv.t.Move(n)
		m.syncTop()
		m.tv.wheelSeq++
		return m, wheelTick(m.tv.wheelSeq)
	case g.detailPane.Contains(x, y):
		scrollDetail(&m, n)
	}
	return m, nil
}

// onWheelTick lets the details follow the cursor once the wheel stopped.
func (m Model) onWheelTick(msg wheelTickMsg) (tea.Model, tea.Cmd) {
	if m.state == stateTree && msg.seq == m.tv.wheelSeq {
		m.syncDetail(false)
	}
	if m.state == stateEdit && msg.seq == m.ed.wheelSeq {
		m.syncEditDetail(false)
	}
	return m, nil
}

func scrollDetail(m *Model, n int) {
	m.tv.detail.scroll(n)
}
