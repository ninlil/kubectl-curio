package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ninlil/kubectl-curio/internal/clip"
	"github.com/ninlil/kubectl-curio/internal/edit"
)

// viewSettings are the view settings of the running program: what the trees
// show, not what the file contains. They survive switching objects and
// returning to the resource picker, and end with the program.
type viewSettings struct {
	hideTypes bool // no datatype text in the tree rows
	hideUnset bool // the editor shows only fields the object has
	decode    bool // the editor shows the decoded text of base64 values
}

// decodeToggleMinRows is the number of tree rows from which the dialog has
// the decode row.
const decodeToggleMinRows = 13

// viewToggle is one line of the view dialog.
type viewToggle struct {
	key, label string
	state      func(m Model) string // "shown" or "hidden"
	flip       func(m *Model)
}

// shownWord says whether something is on screen; text, not color, carries
// the state.
func shownWord(shown bool) string {
	if shown {
		return "shown"
	}
	return "hidden"
}

// typesToggle is the type-label row of the dialog, shared by both screens.
func typesToggle() viewToggle {
	return viewToggle{
		key: "T", label: "Type labels",
		state: func(m Model) string { return shownWord(!m.view.hideTypes) },
		flip:  func(m *Model) { m.toggleTypes() },
	}
}

// viewToggles are the toggles of the current screen, in the order of the
// dialog.
func (m Model) viewToggles() []viewToggle {
	switch m.state {
	case stateTree:
		return []viewToggle{typesToggle()}
	case stateEdit:
		toggles := []viewToggle{
			typesToggle(),
			{
				key: "z", label: "Unset fields",
				state: func(m Model) string { return shownWord(!m.view.hideUnset) },
				flip:  func(m *Model) { m.toggleUnset() },
			},
		}
		// the decode row needs room: on small screens it would leave too few
		// tree rows, and :decode always works
		if m.geometry().treeH >= decodeToggleMinRows {
			toggles = append(toggles, viewToggle{
				key: "b", label: "Decode base64",
				state: func(m Model) string { return onOff(m.view.decode) },
				flip:  func(m *Model) { m.toggleDecode() },
			})
		}
		toggles = append(toggles, viewToggle{
			key: ".", label: "Hidden fields",
			state: func(m Model) string { return shownWord(m.ed.s.ShowHidden()) },
			flip:  func(m *Model) { m.toggleHidden() },
		})
		return toggles
	}
	return nil
}

// toggleTypes shows or hides the type text of the tree rows, like the T
// key. Selected text is cleared: the rows change under it.
func (m *Model) toggleTypes() {
	m.view.hideTypes = !m.view.hideTypes
	m.keys.setTypes(m.view.hideTypes)
	m.editKeys.setTypes(m.view.hideTypes)
	m.clearSelection()
}

// toggleHidden shows or hides the server-written fields, like the . key.
func (m *Model) toggleHidden() {
	s := m.ed.s
	s.SetShowHidden(!s.ShowHidden())
	m.editKeys.setHidden(s.ShowHidden())
	m.syncEdit()
	m.syncEditDetail(false)
}

// toggleUnset hides or shows the fields the object has no key for, like the
// z key. The session keeps the selection on the closest visible row.
func (m *Model) toggleUnset() {
	m.view.hideUnset = !m.view.hideUnset
	m.editKeys.setUnset(m.view.hideUnset)
	m.applyView(m.ed.s)
	m.clearSelection()
	m.syncEdit()
	m.syncEditDetail(true)
}

// toggleDecode shows or hides the decoded text of base64 values (:decode).
// It is a view setting like the others: the file never holds the decoded text.
func (m *Model) toggleDecode() {
	m.view.decode = !m.view.decode
	m.applyView(m.ed.s)
	m.clearSelection()
	m.syncEdit()
	m.syncEditDetail(true)
	m.ed.status = "decoded view " + onOff(m.view.decode)
}

// applyView gives a session the view settings it keeps itself. Every object
// that gets bound or shown takes them, so they follow the user from object
// to object (RUL-TV-012).
func (m *Model) applyView(s *edit.Session) {
	s.SetHideUnset(m.view.hideUnset)
	s.SetDecode(m.view.decode)
}

// pullView reads the setting back from the session after a jump to a
// problem, which turns unset fields on when the target needs them.
func (m *Model) pullView() {
	m.view.hideUnset = m.ed.s.HideUnset()
	m.editKeys.setUnset(m.view.hideUnset)
}

const (
	viewTitle = "View"
	viewHint  = "enter/esc/v close"
)

// viewOpen reports that the dialog is open on the current screen.
func (m Model) viewOpen() bool {
	switch m.state {
	case stateTree:
		return m.tv.overlay == overlayView
	case stateEdit:
		return m.ed.overlay == editOverlayView
	}
	return false
}

// openView opens the dialog over the screen. It clears a text selection,
// whose screen coordinates would go stale behind the box.
func (m *Model) openView() {
	m.clearSelection()
	switch m.state {
	case stateTree:
		m.tv.overlay = overlayView
	case stateEdit:
		m.ed.overlay = editOverlayView
	}
}

// closeView closes the dialog; the toggles are already applied.
func (m *Model) closeView() {
	switch m.state {
	case stateTree:
		m.closeOverlay()
	case stateEdit:
		m.closeEditOverlay()
	}
}

// viewKey handles a key while the dialog is open: enter, esc and v close it,
// a listed key toggles its setting and the dialog stays open, any other key
// does nothing, also not in the panels behind it.
func (m Model) viewKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch s := msg.String(); s {
	case "enter", "esc", "v":
		m.closeView()
	default:
		for _, t := range m.viewToggles() {
			if t.key == s {
				t.flip(&m)
				break
			}
		}
	}
	return m, nil
}

// viewClick handles a click while the dialog is open: on a toggle line it
// toggles, elsewhere inside the box it does nothing and outside the box it
// closes the dialog. Either way the click never reaches the panels behind.
func (m *Model) viewClick(x, y int) {
	switch t, ok := m.viewRowAt(x, y); {
	case ok:
		t.flip(m)
	case !m.viewRect().Contains(x, y):
		m.closeView()
	}
}

// viewLines are the text lines of the dialog, without the border: the
// title, one line per toggle, the hint. The title goes when it would leave
// fewer than two tree rows visible.
func (m Model) viewLines(styled bool) (lines []string, title bool) {
	toggles := m.viewToggles()
	keyW, labelW := 0, 0
	for _, t := range toggles {
		keyW = max(keyW, ansi.StringWidth(t.key))
		labelW = max(labelW, ansi.StringWidth(t.label))
	}
	render := func(st lipgloss.Style, s string) string {
		if styled {
			return st.Render(s)
		}
		return s
	}
	for _, t := range toggles {
		key := t.key + strings.Repeat(" ", keyW-ansi.StringWidth(t.key))
		label := t.label + strings.Repeat(" ", labelW-ansi.StringWidth(t.label))
		lines = append(lines, render(m.theme.Help.FullKey, key)+"  "+render(m.theme.Help.FullDesc, label)+"  "+t.state(m))
	}
	hint := render(m.theme.Dim, viewHint)
	title = m.geometry().treeH-(len(lines)+4) >= 2 // with the title: border, title, toggles, hint
	out := make([]string, 0, len(lines)+2)
	if title {
		out = append(out, render(m.theme.Title, viewTitle))
	}
	return append(append(out, lines...), hint), title
}

// viewRect is the screen rectangle of the dialog: centered on the screen
// below the header, like the other overlays. Drawing and the mouse both use
// it.
func (m Model) viewRect() clip.Rect {
	lines, _ := m.viewLines(false)
	inner := 0
	for _, l := range lines {
		inner = max(inner, ansi.StringWidth(l))
	}
	w := min(inner+4, m.width) // border and a space on each side
	return centeredBox(m.width, m.height, w, len(lines)+2)
}

// viewRowAt is the toggle on the cell x, y of the screen, if any.
func (m Model) viewRowAt(x, y int) (viewToggle, bool) {
	r := m.viewRect()
	if !r.Contains(x, y) {
		return viewToggle{}, false
	}
	_, title := m.viewLines(false)
	i := y - r.Y - 1
	if title {
		i--
	}
	toggles := m.viewToggles()
	if i < 0 || i >= len(toggles) {
		return viewToggle{}, false
	}
	return toggles[i], true
}

// viewDialogBox draws the dialog in the border role of modal boxes.
func (m Model) viewDialogBox() string {
	r := m.viewRect()
	lines, _ := m.viewLines(true)
	innerW := r.W - 4
	for i, l := range lines {
		lines[i] = ansi.Truncate(l, innerW, m.glyphs.Ellipsis)
	}
	return m.theme.Overlay.Width(r.W).Height(r.H).Padding(0, 1).Render(strings.Join(lines, "\n"))
}
