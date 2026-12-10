package tui

import (
	"charm.land/lipgloss/v2"

	"github.com/ninlil/kubectl-curio/internal/edit"
)

// add runs a on the selected row (RUL-003, RUL-004): an element of a list
// (then edit mode when the new row takes text), the key step of a map
// entry, or a notice.
func (m *Model) add() {
	s := m.ed.s
	before := s.Row()
	if s.Add() {
		m.syncEdit()
		if s.Stage() == edit.StageKey {
			m.startKeyStep()
		} else {
			m.startEdit()
		}
		return
	}
	if s.Err() != "" || s.Row().Path.String() != before.Path.String() {
		return // an error, or an element whose first field takes no text
	}
	m.ed.status, m.ed.statusErr = "nothing to add here", true
	if p := before.Path; len(p) > 1 && isElementSeg(p[len(p)-2]) {
		m.ed.status = "press a on the list row"
	}
}

func isElementSeg(seg string) bool { return len(seg) > 2 && seg[0] == '[' && seg[len(seg)-1] == ']' }

// moveElement moves the selected list element up or down.
func (m *Model) moveElement(a editAct) {
	d := 1
	if a == actMoveUp {
		d = -1
	}
	m.ed.s.MoveElement(d)
}

// keyPrompt is the label of the key step.
const keyPrompt = "key: "

// startKeyStep opens the input for the key of a new or renamed map entry.
func (m *Model) startKeyStep() {
	s := m.ed.s
	m.ed.editing, m.ed.failed, m.ed.inputErr = true, false, ""
	st := m.theme.EditInputFor(edit.MarkNone, edit.RoleKey)
	st.Focused.Prompt, st.Blurred.Prompt = m.theme.Prompt, m.theme.Prompt
	m.ed.input.SetStyles(st)
	m.ed.input.Prompt = keyPrompt
	m.ed.input.SetValue(s.Text())
	m.ed.input.CursorEnd()
	m.ed.input.Focus()
	m.layoutInput()
}

// keyStepKey handles a key at the key step: enter, up, down and tab commit
// the key (an add goes on to the value), esc cancels, other keys are text.
func (m Model) keyStepKey(key string) (Model, bool) {
	s := m.ed.s
	switch key {
	case "enter", "up", "down", "tab", "shift+tab":
		if s.CommitKey(m.ed.input.Value()) != nil {
			m.ed.failed, m.ed.inputErr = true, s.Err()
			return m, true
		}
		m.ed.input.Prompt = ""
		m.stopEdit()
		m.syncEdit()
		if s.Stage() == edit.StageValue {
			if !s.CanEdit() {
				s.Cancel()
				m.ed.status, m.ed.statusErr = "the values of this map are not text", true
				return m, true
			}
			notice := s.Notice()
			m.startEdit()
			if notice != "" {
				m.ed.status = notice
			}
		}
		return m, true
	case "esc":
		s.Cancel()
		m.ed.input.Prompt = ""
		m.stopEdit()
		m.syncEdit()
		return m, true
	case "ctrl+s":
		m.ed.status, m.ed.statusErr = "finish the entry first", false
		return m, true
	}
	return m, false
}

// keyStepRow is where the placeholder row of a new entry goes: after the
// rows of its map, one level deeper.
func (m Model) keyStepRow() (at, depth int, ok bool) {
	s := m.ed.s
	if s.Stage() != edit.StageKey || s.Renaming() {
		return 0, 0, false
	}
	mp := s.EntryMap().String()
	rows := s.Rows()
	at = -1
	for i, r := range rows {
		p := r.Path.String()
		switch {
		case p == mp:
			at, depth = i+1, r.Depth+1
		case at >= 0 && len(p) > len(mp) && p[:len(mp)+1] == mp+".":
			at = i + 1
		}
	}
	return at, depth, at >= 0
}

// keyStepLine draws the row of the key step: the indent, the prompt and
// the input.
func (m Model) keyStepLine(depth, width int) string {
	indent := lipgloss.NewStyle().Render(spaces(2*depth + 2))
	in := m.ed.input.View()
	used := lipgloss.Width(indent) + lipgloss.Width(in)
	return indent + in + m.theme.RowPad(edit.MarkNone, true, width-used)
}

func spaces(n int) string {
	if n <= 0 {
		return ""
	}
	b := make([]byte, n)
	for i := range b {
		b[i] = ' '
	}
	return string(b)
}
