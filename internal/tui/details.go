package tui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ninlil/kubectl-curio/internal/clip"
	"github.com/ninlil/kubectl-curio/internal/term"
)

// overlay is a modal box over the tree screen.
type overlay int

const (
	overlayNone overlay = iota
	overlayHelp
	overlayDetails
	overlayCopy
	overlayView      // the view dialog; layered over the screen, not a replacement
	overlayNewObject // the prompt for the file of a new object; layered like the view dialog
)

// truncate cuts a styled line to the screen width.
func (m Model) truncate(s string) string {
	return ansi.Truncate(s, m.width, m.glyphs.Ellipsis)
}

// description is the one-line description of the selected field, for the
// compact layout.
func (m Model) description() string {
	f := m.tv.t.Selected().Field
	if d := strings.Join(strings.Fields(f.Description), " "); d != "" {
		return f.Name + ": " + d
	}
	return f.Name + ": " + f.Type
}

// syncDetail fills the details viewport for the selected field, wrapped to
// the width of the pane or overlay that shows it.
func (m *Model) syncDetail(force bool) {
	g := m.geometry()
	w, h := g.detailW, g.detailH
	if m.tv.overlay == overlayDetails {
		w, h = g.overlayW-2, g.overlayH-3 // inside the box, minus the hint line
	}
	w, h = max(w, 1), max(h, 1)

	src := m.tv.t.Selected().Field.Detail()
	if src != m.tv.detail.src && (m.drag.pane == paneDetails || m.drag.pane == paneOverlay) {
		m.clearSelection()
	}
	if force {
		m.tv.detail.lines = nil // wrap again
	}
	m.tv.detail.set(src, w, h)
}

// openDetails opens the details overlay; the full layout always shows the
// details, so it has none.
func (m *Model) openDetails() {
	if m.geometry().layout != term.Full {
		m.clearSelection()
		m.tv.overlay = overlayDetails
		m.syncTree()
	}
}

// overlayRect is the screen rectangle of the open overlay's box.
func (m Model) overlayRect() clip.Rect {
	switch m.tv.overlay {
	case overlayCopy:
		return m.copyBox()
	case overlayView:
		return m.viewRect()
	}
	return m.geometry().overlayBox
}

// closeOverlay closes the open overlay and fits the details to the pane
// again.
func (m *Model) closeOverlay() {
	m.clearSelection()
	m.tv.overlay = overlayNone
	m.syncTree()
	m.syncDetail(true)
}

// overlayKey handles keys while an overlay is open: esc or the key that
// opened it closes it, up and down scroll the details.
func (m Model) overlayKey(msg tea.KeyPressMsg) Model {
	switch {
	case key.Matches(msg, m.keys.Back, m.keys.Quit),
		m.tv.overlay == overlayHelp && key.Matches(msg, m.keys.Help),
		m.tv.overlay == overlayDetails && key.Matches(msg, m.keys.Details):
		m.closeOverlay()
	case m.tv.overlay == overlayDetails && key.Matches(msg, m.keys.Down):
		m.tv.detail.scroll(1)
	case m.tv.overlay == overlayDetails && key.Matches(msg, m.keys.Up):
		m.tv.detail.scroll(-1)
	case m.tv.overlay == overlayDetails && key.Matches(msg, m.keys.PageDown):
		m.tv.detail.vp.PageDown()
	case m.tv.overlay == overlayDetails && key.Matches(msg, m.keys.PageUp):
		m.tv.detail.vp.PageUp()
	}
	return m
}

// overlayView draws the open overlay in the area below the header, in the
// double-line border role of modal boxes.
func (m Model) overlayView(g geometry) string {
	if m.tv.overlay == overlayCopy {
		return m.copyView()
	}
	innerW, innerH := g.overlayW-2, g.overlayH-2
	var body, hint string
	switch m.tv.overlay {
	case overlayHelp:
		h := m.help
		h.SetWidth(innerW)
		body = h.FullHelpView(m.keys.FullHelp())
		body += "\n" + m.theme.Dim.Render(ansi.Wrap(viewHelp, innerW, ""))
		body += "\n\n" + m.theme.Dim.Render(ansi.Wrap(mouseHelp, innerW, ""))
		body += "\n\n" + m.theme.Dim.Render(ansi.Wrap(clipboardHelp, innerW, ""))
		body += m.failureLines()
		hint = "esc close"
	default:
		body = strings.Join(m.tv.detail.renderMarked(innerW, innerH-1, m.detailMark(), m.selectionFor(paneOverlay)), "\n")
		hint = "esc close, " + m.keys.Down.Help().Key + " scroll"
	}
	content := fit(body, innerW, innerH-1) + "\n" + m.theme.Dim.Render(ansi.Truncate(hint, innerW, ""))
	box := m.theme.Overlay.Width(g.overlayW).Height(g.overlayH).Render(content)
	return m.belowHeader(box, g.overlayBox)
}

// belowHeader draws box at its screen rectangle r on the area below the
// header.
func (m Model) belowHeader(box string, r clip.Rect) string {
	r.Y--
	return placeAt(box, r, m.width, m.height-1)
}

// viewHelp is the paragraph about the view settings below the keys of the
// help overlay.
const viewHelp = "View: T hides the type text of the rows, v opens the view dialog."

// mouseHelp is the paragraph about the mouse below the keys of the help
// overlay.
const mouseHelp = "Mouse: the wheel scrolls, a click selects a row and toggles it on its expander, " +
	"a drag selects text and copies it, m switches the mouse off and on. Shift-drag (Option-drag in iTerm2) " +
	"selects with the terminal while the mouse is on."

// clipboardHelp is the paragraph about copying below the mouse paragraph.
const clipboardHelp = "Copy: y copies parts of the selected field. Copying uses OSC 52, which the terminal " +
	"must support; in tmux it needs set -g set-clipboard on. --clipboard selects the mechanism."

// failureLines lists the API groups whose discovery failed, for the help
// overlay.
func (m Model) failureLines() string {
	if len(m.failures) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n\nUnavailable API groups:")
	for _, f := range m.failures {
		fmt.Fprintf(&b, "\n  %s: %s", f.GroupVersion, f.Reason)
	}
	return b.String()
}
