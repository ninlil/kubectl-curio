package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ninlil/kubectl-curio/internal/clip"
	"github.com/ninlil/kubectl-curio/internal/edit"
	"github.com/ninlil/kubectl-curio/internal/term"
)

// yamlView is the read-only YAML of the object as it would be saved, with
// the lines changed since loading or saving marked.
type yamlView struct {
	lines []string
	marks []bool
	top   int
	h     int // visible lines
}

// openYAML opens the YAML view of the current object.
func (m *Model) openYAML() {
	text := m.ed.obj.Text()
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	marks := make([]bool, len(lines))
	if m.ed.obj.Dirty() {
		marks = edit.ChangedLines(m.ed.obj.TextBase(), text)
	}
	m.clearSelection()
	m.ed.yaml = yamlView{lines: lines, marks: marks}
	m.ed.yaml.resize(m.geometry())
	m.ed.overlay = editOverlayYAML
}

func (y *yamlView) resize(g geometry) {
	y.h = max(g.overlayH-3, 1)
	y.scroll(0)
}

func (y *yamlView) scroll(n int) { y.top = term.ScrollWindow(y.top, n, y.h, len(y.lines)) }

// yamlKey scrolls the YAML view; esc, q or Y closes it.
func (m Model) yamlKey(msg tea.KeyPressMsg) Model {
	k := m.editKeys
	y := &m.ed.yaml
	switch {
	case keyIs(msg, k.Back.Keys()...), keyIs(msg, k.Quit.Keys()...), keyIs(msg, "Y"):
		m.closeEditOverlay()
	case keyIs(msg, k.Down.Keys()...):
		y.scroll(1)
	case keyIs(msg, k.Up.Keys()...):
		y.scroll(-1)
	case keyIs(msg, k.PageDown.Keys()...), keyIs(msg, "space"):
		y.scroll(y.h - 1)
	case keyIs(msg, k.PageUp.Keys()...):
		y.scroll(1 - y.h)
	case keyIs(msg, k.Top.Keys()...):
		y.top = 0
	case keyIs(msg, k.Bottom.Keys()...):
		y.scroll(len(y.lines))
	}
	return m
}

func keyIs(msg tea.KeyPressMsg, keys ...string) bool {
	s := msg.String()
	for _, k := range keys {
		if s == k {
			return true
		}
	}
	return false
}

// yamlMarkerWidth is the marker column of the YAML view: a glyph and a space.
const yamlMarkerWidth = 2

// yamlView draws the YAML view in the overlay box.
func (m Model) yamlView(g geometry) string {
	innerW, innerH := g.overlayW-2, g.overlayH-2
	y := m.ed.yaml
	ls := make([]string, 0, innerH)
	for i := y.top; i < len(y.lines) && len(ls) < innerH-1; i++ {
		marker := strings.Repeat(" ", yamlMarkerWidth)
		if y.marks[i] {
			marker = m.theme.Modified.Render(m.glyphs.Modified) + strings.Repeat(" ", yamlMarkerWidth-lipgloss.Width(m.glyphs.Modified))
		}
		ls = append(ls, marker+ansi.Truncate(y.lines[i], innerW-yamlMarkerWidth, m.glyphs.Ellipsis))
	}
	changed := 0
	for _, c := range y.marks {
		if c {
			changed++
		}
	}
	hint := "esc close, " + m.editKeys.Down.Help().Key + " scroll"
	if changed > 0 {
		hint = m.glyphs.Modified + " " + plural(changed, "changed line") + ", " + hint
	}
	content := fit(strings.Join(ls, "\n"), innerW, innerH-1) + "\n" + m.theme.Dim.Render(ansi.Truncate(hint, innerW, ""))
	box := m.theme.Overlay.Width(g.overlayW).Height(g.overlayH).Render(content)
	return m.belowHeader(box, g.overlayBox)
}

// confirmAction is what a choice of a confirmation does.
type confirmAction int

const (
	confirmStay             confirmAction = iota // close the box
	confirmSaveQuit                              // save, then quit
	confirmQuit                                  // quit without saving
	confirmSaveAnyway                            // save although there are errors
	confirmOverwrite                             // save over a file changed on disk
	confirmReload                                // read the file again, dropping changes
	confirmSaveQuitForce                         // save with errors, then quit
	confirmDeleteObject                          // remove the object from the file
	confirmNormalizeAll                          // normalize the confirmed editable objects
	confirmCleanAll                              // clean the confirmed editable objects for apply
	confirmSaveFileOrder                         // save without reordering keys
	confirmSaveDisplayOrder                      // reorder keys using each object's display order, then save
)

type confirmChoice struct {
	key, label string
	action     confirmAction
}

// confirm is a question with a few keyed answers (RUL-008, RUL-009).
type confirm struct {
	text    string
	choices []confirmChoice
	then    afterSave // what a save started from the box does afterwards
	saveOpt edit.SaveOptions
}

func (c *confirm) choice(k string) (confirmChoice, bool) {
	for _, ch := range c.choices {
		if ch.key == k {
			return ch, true
		}
	}
	return confirmChoice{}, false
}

func (c *confirm) line() string {
	parts := make([]string, len(c.choices))
	for i, ch := range c.choices {
		parts[i] = ch.key + " " + ch.label
	}
	return strings.Join(parts, "  ")
}

// openConfirm shows a question.
func (m *Model) openConfirm(c *confirm) {
	m.clearSelection()
	m.ed.confirm = c
	m.ed.overlay = editOverlayConfirm
}

// confirmKey runs the action of a choice; other keys do nothing.
func (m Model) confirmKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	ch, ok := m.ed.confirm.choice(msg.String())
	if !ok {
		return m, nil
	}
	then := m.ed.confirm.then
	opt := m.ed.confirm.saveOpt
	back, at := m.ed.confirmBack, m.highlighted()
	m.ed.confirmBack = false
	m.closeEditOverlay()
	res, cmd := m.runConfirm(ch.action, then, opt)
	if !back {
		return res, cmd
	}
	// the confirmation came from the objects list: it opens again
	rm := res.(Model)
	return rm, tea.Batch(cmd, rm.openObjects(max(min(at, rm.ed.ws.Len()-1), 0)))
}

// confirmBox is the screen rectangle of the confirmation, sized to its text.
func (m Model) confirmBox() clip.Rect {
	c := m.ed.confirm
	w := max(lipgloss.Width(c.line()), min(lipgloss.Width(c.text), 56))
	w = min(w+4, m.width)
	text := ansi.Wrap(c.text, w-4, "")
	h := min(strings.Count(text, "\n")+1+4, m.height-1) // border, text, blank, choices
	return centeredBox(m.width, m.height, w, h)
}

// confirmView draws the confirmation in the overlay border role.
func (m Model) confirmView() string {
	c := m.ed.confirm
	r := m.confirmBox()
	innerW := r.W - 4
	body := ansi.Wrap(c.text, innerW, "")
	parts := make([]string, len(c.choices))
	for i, ch := range c.choices {
		parts[i] = m.theme.Help.FullKey.Render(ch.key) + " " + m.theme.Help.FullDesc.Render(ch.label)
	}
	content := fit(body+"\n\n"+ansi.Truncate(strings.Join(parts, "  "), innerW, m.glyphs.Ellipsis), innerW, r.H-2)
	box := m.theme.Overlay.Width(r.W).Height(r.H).Padding(0, 1).Render(content)
	return m.belowHeader(box, r)
}
