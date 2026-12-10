package tui

import (
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ninlil/kubectl-curio/internal/clip"
	"github.com/ninlil/kubectl-curio/internal/edit"
)

// copyMenu is the copy overlay: one key per section of the selected row.
// The first section is also bound to y, so yy copies it.
type copyMenu struct {
	sections []clip.Section
	// reg is the register of the editor's "v" entry, stored when it is
	// picked (yy); the other entries copy text only (RUL-008).
	reg *edit.Register
}

const copyHint = "esc close"

// section is the section copied by key k.
func (c copyMenu) section(k string) (clip.Section, bool) {
	if k == "y" && len(c.sections) > 0 {
		return c.sections[0], true
	}
	for _, s := range c.sections {
		if s.Key == k {
			return s, true
		}
	}
	return clip.Section{}, false
}

// lines are the entries of the menu, without styles.
func (c copyMenu) lines() []string {
	out := make([]string, len(c.sections))
	for i, s := range c.sections {
		keys := "  " + s.Key
		if i == 0 {
			keys = "y " + s.Key
		}
		out[i] = keys + "  " + s.Label
	}
	return out
}

// openCopy opens the copy overlay for the selected row; the root row's path
// is the qualified resource name.
func (m *Model) openCopy() {
	row := m.tv.t.Selected()
	path := row.Path
	if len(path) == 0 {
		path = []string{m.tv.req.entry.QualifiedName()}
	}
	m.tv.copy = copyMenu{sections: clip.FieldSections(row.Field, path)}
	m.tv.overlay = overlayCopy
}

// copyKey handles keys in the copy overlay: a section key copies that
// section and closes the overlay, esc closes it, other keys do nothing.
func (m Model) copyKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if key.Matches(msg, m.keys.Back) {
		m.closeOverlay()
		return m, nil
	}
	s, ok := m.tv.copy.section(msg.String())
	if !ok {
		return m, nil
	}
	m.closeOverlay()
	return m, m.copyText(s.Label, s.Text)
}

// copyBox is the screen rectangle of the copy overlay, sized to its lines.
func (m Model) copyBox() clip.Rect { return m.copyBoxOf(m.tv.copy) }

func (m Model) copyBoxOf(c copyMenu) clip.Rect {
	w := ansi.StringWidth(copyHint)
	for _, l := range c.lines() {
		w = max(w, ansi.StringWidth(l))
	}
	w = min(w+4, m.width)                   // border and a space on each side
	h := min(len(c.sections)+3, m.height-1) // border and the hint line
	return centeredBox(m.width, m.height, w, h)
}

// copyView draws the copy overlay below the header.
func (m Model) copyView() string { return m.copyViewOf(m.tv.copy) }

func (m Model) copyViewOf(c copyMenu) string {
	r := m.copyBoxOf(c)
	innerW := r.W - 4
	ls := make([]string, 0, len(c.sections)+1)
	for _, l := range c.lines() {
		k, label := l[:3], l[3:]
		ls = append(ls, m.theme.Help.FullKey.Render(k)+m.theme.Help.FullDesc.Render(ansi.Truncate(label, innerW-3, m.glyphs.Ellipsis)))
	}
	if len(ls) < r.H-2 { // every entry first; the hint only when it fits
		ls = append(ls, m.theme.Dim.Render(ansi.Truncate(copyHint, innerW, "")))
	}
	content := fit(strings.Join(ls, "\n"), innerW, r.H-2)
	box := m.theme.Overlay.Width(r.W).Height(r.H).Padding(0, 1).Render(content)
	return m.belowHeader(box, r)
}
