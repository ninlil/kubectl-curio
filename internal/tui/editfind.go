package tui

import (
	"fmt"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/ninlil/kubectl-curio/internal/edit"
)

// findPrompt is the find prompt on the status line (S24).
type findPrompt struct {
	open   bool
	input  textinput.Model
	origin edit.View // cursor and expansion before the prompt
	from   edit.Path
}

// openFind opens the find prompt; the cursor follows the first match
// while typing.
func (m *Model) openFind() {
	s := m.ed.s
	in := textinput.New()
	in.Prompt = "/"
	st := m.theme.EditInputFor(edit.MarkNone, edit.RoleString)
	st.Focused.Prompt, st.Blurred.Prompt = m.theme.Prompt, m.theme.Prompt
	in.SetStyles(st)
	in.SetWidth(max(m.width-2, 1))
	in.Focus()
	m.ed.find = findPrompt{open: true, input: in, origin: s.SaveView(), from: s.Row().Path}
}

// findKey handles a key at the find prompt: enter accepts, esc cancels and
// goes back to where the prompt was opened, every other key is text.
func (m Model) findKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	s := m.ed.s
	f := &m.ed.find
	switch msg.String() {
	case "enter":
		q := f.input.Value()
		f.open = false
		switch n := s.Find(q); {
		case q == "":
		case n == 0:
			s.RestoreView(f.origin)
			m.ed.status, m.ed.statusErr = fmt.Sprintf("no match for %q", q), true
		}
		m.syncEdit()
		return m, nil
	case "esc":
		f.open = false
		s.Find("")
		s.RestoreView(f.origin)
		m.syncEdit()
		return m, nil
	case "ctrl+p", "ctrl+x", "alt+up", "alt+down":
		return m, nil
	}
	var cmd tea.Cmd
	before := f.input.Value()
	f.input, cmd = f.input.Update(msg)
	if q := f.input.Value(); q != before {
		if s.Find(q) == 0 {
			s.RestoreView(f.origin)
		} else if p, ok, _ := s.FindNext(0, f.from); ok {
			s.Select(p)
		}
		m.syncEdit()
	}
	return m, cmd
}

// findNext goes to the next or previous match of the find.
func (m *Model) findNext(prev bool) {
	s := m.ed.s
	q := s.FindQuery()
	if q == "" {
		m.ed.status = "nothing to find; press / to find"
		return
	}
	d := 1
	if prev {
		d = -1
	}
	p, ok, wrapped := s.FindNext(d, s.Row().Path)
	if !ok {
		m.ed.status, m.ed.statusErr = fmt.Sprintf("no match for %q", q), true
		return
	}
	s.Select(p)
	if wrapped {
		m.ed.status = "search wrapped"
	}
}

// clearFind ends the find and its highlight (esc in browse mode).
func (m *Model) clearFind() { m.ed.s.Find("") }

// findStatus is "/query 3/12" while a find is active.
func (m Model) findStatus() string {
	s := m.ed.s
	q := s.FindQuery()
	if q == "" {
		return ""
	}
	n := s.FindCount()
	if n == 0 {
		return fmt.Sprintf("/%s no match", q)
	}
	i := "-"
	if k := s.FindIndex(); k > 0 {
		i = fmt.Sprint(k)
	}
	return fmt.Sprintf("/%s %s/%d", q, i, n)
}
