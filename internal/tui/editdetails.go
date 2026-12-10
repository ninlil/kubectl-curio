package tui

import (
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ninlil/kubectl-curio/internal/term"
)

// openEditDetails opens the details overlay; the full layout shows the
// details pane instead.
func (m *Model) openEditDetails() {
	if m.geometry().layout != term.Full {
		m.clearSelection()
		m.ed.overlay = editOverlayDetails
		m.syncEditDetail(true)
	}
}

// closeEditOverlay closes the open overlay and fits the details to the pane
// again.
func (m *Model) closeEditOverlay() {
	m.clearSelection()
	m.ed.overlay = editOverlayNone
	m.ed.pick, m.ed.confirm = nil, nil
	m.syncEdit()
	m.syncEditDetail(true)
}

// editOverlayKey handles keys of the help and details overlays: esc, q or
// the key that opened it closes it; the arrows scroll the details.
func (m Model) editOverlayKey(msg tea.KeyPressMsg) Model {
	k := m.editKeys
	details := m.ed.overlay == editOverlayDetails
	switch {
	case key.Matches(msg, k.Back, k.Quit),
		!details && key.Matches(msg, k.Help),
		details && key.Matches(msg, k.Details):
		m.closeEditOverlay()
	case details && key.Matches(msg, k.Down):
		m.ed.detail.scroll(1)
	case details && key.Matches(msg, k.Up):
		m.ed.detail.scroll(-1)
	case key.Matches(msg, k.Down):
		m.scrollHelp(1)
	case key.Matches(msg, k.Up):
		m.scrollHelp(-1)
	case key.Matches(msg, k.PageDown):
		m.scrollHelp(m.geometry().overlayH - 4)
	case key.Matches(msg, k.PageUp):
		m.scrollHelp(4 - m.geometry().overlayH)
	case details && key.Matches(msg, k.PageDown):
		m.ed.detail.vp.PageDown()
	case details && key.Matches(msg, k.PageUp):
		m.ed.detail.vp.PageUp()
	}
	return m
}

// editOverlayView draws the open overlay below the header.
func (m Model) editOverlayView(g geometry) string {
	switch m.ed.overlay {
	case editOverlayCopy:
		return m.editCopyView()
	case editOverlayYAML:
		return m.yamlView(g)
	case editOverlayDiff:
		return m.diffView(g)
	case editOverlayConfirm:
		return m.confirmView()
	case editOverlayProblems:
		return m.problemsView()
	case editOverlayCommand:
		return m.cmdView()
	case editOverlayObjects:
		return m.objectsView()
	case editOverlayKind:
		return m.kindView()
	}
	innerW, innerH := g.overlayW-2, g.overlayH-2
	var body, hint string
	if m.ed.overlay == editOverlayHelp {
		ls := m.helpLines(innerW)
		top := min(m.ed.helpTop, max(len(ls)-(innerH-1), 0))
		body = strings.Join(ls[top:], "\n")
		hint = "esc close"
		if len(ls) > innerH-1 {
			hint += ", " + m.editKeys.Down.Help().Key + " scroll"
		}
	} else {
		body = strings.Join(m.ed.detail.render(innerW, innerH-1, m.selectionFor(paneOverlay)), "\n")
		hint = "esc close, " + m.editKeys.Down.Help().Key + " scroll"
	}
	content := fit(body, innerW, innerH-1) + "\n" + m.theme.Dim.Render(ansi.Truncate(hint, innerW, ""))
	box := m.theme.Overlay.Width(g.overlayW).Height(g.overlayH).Render(content)
	return m.belowHeader(box, g.overlayBox)
}

// editModeHelp explains the two modes in the help overlay.
const editModeHelp = "Edit mode: enter on a value opens an input; enter commits, esc reverts, up/down commit and move, " +
	"tab commits and edits the next value, ctrl+s commits and saves. Invalid text stays in the input until it is " +
	"fixed or reverted. ctrl+c quits at once without saving."

// editViewHelp is the paragraph about the view settings in the editor's help.
const editViewHelp = "View settings (T, z, .) change what the tree shows, not the file. " +
	"Find only searches shown fields; show unset or hidden fields to find them."

// editMouseHelp is the paragraph about the mouse in the editor's help.
const editMouseHelp = "Mouse: the wheel moves the cursor, a click selects a row and toggles it on its expander, " +
	"a drag selects text and copies it. In edit mode clicks are ignored and the wheel steps numbers."

// editStatus is the session state the help overlay lists on its Status
// line, because it has no other place on screen.
func (m Model) editStatus() []string {
	var out []string
	if m.cfg.Relax {
		out = append(out, "rules relaxed (--relax): curated Kubernetes rules are warnings")
	}
	return out
}

// helpLines are the Status line, the keys of the edit screen in as many
// columns as fit, and the paragraphs about the modes and the mouse.
func (m Model) helpLines(w int) []string {
	var status []string
	if st := m.editStatus(); len(st) > 0 {
		text := m.theme.Help.FullKey.Render("Status:") + " " + strings.Join(st, "; ")
		status = append(strings.Split(ansi.Wrap(text, w, ""), "\n"), "")
	}
	var entries []string
	keyW := 0
	for _, group := range m.editKeys.fullHelp() {
		for _, b := range group {
			keyW = max(keyW, ansi.StringWidth(b.Help().Key))
		}
	}
	colW := 0
	for _, group := range m.editKeys.fullHelp() {
		for _, b := range group {
			e := m.theme.Help.FullKey.Render(padRight(b.Help().Key, keyW)) + " " + m.theme.Help.FullDesc.Render(b.Help().Desc)
			entries = append(entries, e)
			colW = max(colW, ansi.StringWidth(e)+2)
		}
	}
	cols := max(1, min(w/max(colW, 1), 3))
	rows := (len(entries) + cols - 1) / cols
	out := status
	for r := range rows {
		var b strings.Builder
		for c := range cols {
			i := c*rows + r
			if i >= len(entries) {
				break
			}
			b.WriteString(padRight(entries[i], colW))
		}
		out = append(out, ansi.Truncate(strings.TrimRight(b.String(), " "), w, m.glyphs.Ellipsis))
	}
	for _, p := range []string{editModeHelp, editViewHelp, editMouseHelp} {
		out = append(out, "")
		out = append(out, strings.Split(m.theme.Dim.Render(ansi.Wrap(p, w, "")), "\n")...)
	}
	return out
}

func padRight(s string, w int) string {
	if n := w - ansi.StringWidth(s); n > 0 {
		return s + strings.Repeat(" ", n)
	}
	return s
}

// scrollHelp scrolls the help overlay by n lines.
func (m *Model) scrollHelp(n int) {
	g := m.geometry()
	total := len(m.helpLines(g.overlayW - 2))
	m.ed.helpTop = term.ScrollWindow(m.ed.helpTop, n, g.overlayH-3, total)
}
