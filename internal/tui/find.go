package tui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/ninlil/kubectl-curio/internal/edit"
	"github.com/ninlil/kubectl-curio/internal/tree"
)

// treeFind is the find prompt of the schema tree, shown in the header.
type treeFind struct {
	open   bool
	input  textinput.Model // keeps the query as typed after the prompt closes
	origin tree.View       // cursor and expansion before the prompt
	prev   string          // the find before the prompt, back on esc
}

// openTreeFind opens the find prompt; the cursor follows the first match
// while typing.
func (m *Model) openTreeFind() {
	in := textinput.New()
	in.Prompt = "/"
	st := m.theme.EditInputFor(edit.MarkNone, edit.RoleString)
	st.Focused.Prompt, st.Blurred.Prompt = m.theme.Prompt, m.theme.Prompt
	in.SetStyles(st)
	in.Focus()
	prev := ""
	if m.tv.t.FindQuery() != "" {
		prev = m.tv.find.input.Value()
	}
	m.tv.find = treeFind{open: true, input: in, origin: m.tv.t.SaveView(), prev: prev}
	m.tv.t.Find("")
}

// treeFindKey handles a key at the find prompt: enter accepts, esc cancels
// and goes back to where the prompt was opened, every other key is text.
func (m Model) treeFindKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	t := m.tv.t
	f := &m.tv.find
	switch msg.String() {
	case "enter":
		f.open = false
		if q := f.input.Value(); q != "" && t.Find(q) == 0 {
			t.RestoreView(f.origin)
			m.flash, m.flashErr = fmt.Sprintf("no match for %q", q), true
		}
		m.syncTree()
		return m, nil
	case "esc":
		f.open = false
		f.input.SetValue(f.prev)
		t.Find(f.prev)
		t.RestoreView(f.origin)
		m.syncTree()
		return m, nil
	}
	var cmd tea.Cmd
	before := f.input.Value()
	f.input, cmd = f.input.Update(msg)
	if q := f.input.Value(); q != before {
		t.RestoreView(f.origin) // rows opened for an earlier match close again
		if t.Find(q) > 0 {
			t.FindNext(0)
		}
		m.syncTree()
	}
	return m, cmd
}

// treeFindNext goes to the next or previous match of the find.
func (m *Model) treeFindNext(prev bool) {
	t := m.tv.t
	if t.FindQuery() == "" {
		m.flash = "nothing to find; press / to find"
		return
	}
	d := 1
	if prev {
		d = -1
	}
	ok, wrapped := t.FindNext(d)
	switch {
	case !ok:
		m.flash, m.flashErr = fmt.Sprintf("no match for %q", m.tv.find.input.Value()), true
	case wrapped:
		m.flash = "search wrapped"
	}
}

// treeFindHeader is the find part of the header: the prompt while typing,
// then "/query 3/12" while a find is active.
func (m Model) treeFindHeader() string {
	f := m.tv.find
	t := m.tv.t
	if !f.open && t.FindQuery() == "" {
		return ""
	}
	var count string
	switch n := t.FindCount(); {
	case t.FindQuery() == "":
	case n == 0:
		count = " no match"
	default:
		i := "-"
		if k := t.FindIndex(); k > 0 {
			i = fmt.Sprint(k)
		}
		count = fmt.Sprintf(" %s/%d", i, n)
		if t.FindTruncated() {
			count += fmt.Sprintf(" (first %d nodes)", tree.MaxExpandAll)
		}
	}
	if f.open {
		return f.input.View() + m.theme.Dim.Render(count)
	}
	return m.theme.Prompt.Render("/" + f.input.Value() + count)
}

// detailMark marks the find matches in the details text, nil without a find.
func (m Model) detailMark() func(string) string {
	if m.tv.t.FindQuery() == "" {
		return nil
	}
	return func(s string) string { return m.markFind(s, nil) }
}

// markFind styles the parts of text that match the find; plain styles the
// rest, nil keeps it as it is.
func (m Model) markFind(text string, plain func(...string) string) string {
	q := m.tv.t.FindQuery()
	if q == "" {
		if plain == nil {
			return text
		}
		return plain(text)
	}
	var b strings.Builder
	for _, p := range tree.SplitMatches(text, q) {
		switch {
		case p.Match:
			b.WriteString(m.theme.Match.Render(p.Text))
		case plain != nil:
			b.WriteString(plain(p.Text))
		default:
			b.WriteString(p.Text)
		}
	}
	return b.String()
}
