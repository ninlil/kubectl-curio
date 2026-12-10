package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ninlil/kubectl-curio/internal/clip"
	"github.com/ninlil/kubectl-curio/internal/edit"
	"github.com/ninlil/kubectl-curio/internal/term"
	"github.com/ninlil/kubectl-curio/internal/validate"
)

// problemsOverlay lists the problems of the object; enter jumps to the
// highlighted one.
type problemsOverlay struct {
	items    []edit.ProblemItem
	cur, top int
}

// problemsChrome is the height of the box around the list: border, title
// and the two lines of the highlighted message.
const problemsChrome = 5

func (m *Model) openProblems() {
	m.clearSelection()
	m.ed.problems = problemsOverlay{items: m.ed.s.ProblemList()}
	m.ed.overlay = editOverlayProblems
}

// problemsRect is the screen rectangle of the problems box (CTR-02).
func (m Model) problemsRect() clip.Rect {
	w := min(100, m.width-4)
	h := min(max(len(m.ed.problems.items), 1)+problemsChrome, m.height-2)
	return centeredBox(m.width, m.height, w, h)
}

// problemsListH is the number of list lines the box shows.
func (m Model) problemsListH() int { return max(m.problemsRect().H-problemsChrome, 1) }

func (p *problemsOverlay) move(d, h int) {
	if len(p.items) == 0 {
		return
	}
	p.cur = max(0, min(p.cur+d, len(p.items)-1))
	p.top = term.ScrollTop(p.top, p.cur, h, len(p.items))
}

// problemsKey moves the highlight, jumps with enter and closes with esc or !.
func (m Model) problemsKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	k := m.editKeys
	p := &m.ed.problems
	h := m.problemsListH()
	switch {
	case keyIs(msg, k.Back.Keys()...), keyIs(msg, k.Problems.Keys()...):
		m.closeEditOverlay()
	case keyIs(msg, "enter"):
		if len(p.items) > 0 {
			cur := p.cur
			m.closeEditOverlay()
			if err := m.ed.s.GoToProblem(cur); err != nil {
				m.ed.status, m.ed.statusErr = err.Error(), true
			}
			m.pullView()
			m.syncEdit()
		}
	case keyIs(msg, k.Down.Keys()...):
		p.move(1, h)
	case keyIs(msg, k.Up.Keys()...):
		p.move(-1, h)
	case keyIs(msg, k.PageDown.Keys()...):
		p.move(max(h-1, 1), h)
	case keyIs(msg, k.PageUp.Keys()...):
		p.move(-max(h-1, 1), h)
	case keyIs(msg, k.Top.Keys()...):
		p.move(-len(p.items), h)
	case keyIs(msg, k.Bottom.Keys()...):
		p.move(len(p.items), h)
	}
	return m, nil
}

// problemGlyph is the marker of a severity and its style.
func (m Model) problemGlyph(s validate.Severity) (string, lipgloss.Style) {
	switch s {
	case validate.SeverityError:
		return m.glyphs.Error, m.theme.Error
	case validate.SeverityWarning:
		return m.glyphs.Warning, m.theme.Warning
	}
	return "i", m.theme.Dim
}

// problemsView draws the box: a title, one line per problem, and the whole
// message of the highlighted problem on two lines.
func (m Model) problemsView() string {
	r := m.problemsRect()
	p := m.ed.problems
	innerW, h := r.W-2, m.problemsListH()
	top := term.ScrollTop(p.top, p.cur, h, len(p.items))

	lines := []string{m.theme.Title.Render(ansi.Truncate(fmt.Sprintf("problems (%d)", len(p.items)), innerW, m.glyphs.Ellipsis))}
	if len(p.items) == 0 {
		lines = append(lines, m.theme.Dim.Render("no problems"))
	}
	for i := top; i < len(p.items) && i < top+h; i++ {
		it := p.items[i]
		glyph, st := m.problemGlyph(it.Severity)
		text := ansi.Truncate(it.Path.Display()+"  "+it.Message, innerW-2, m.glyphs.Ellipsis)
		if i == p.cur {
			line := st.Inherit(m.theme.Line).Render(glyph) + m.theme.Current.Render(" "+text)
			lines = append(lines, line+m.theme.Pad(innerW-lipgloss.Width(line)))
			continue
		}
		lines = append(lines, st.Render(glyph)+" "+text)
	}
	body := fit(strings.Join(lines, "\n"), innerW, r.H-4)

	var msg []string
	if len(p.items) > 0 {
		it := p.items[p.cur]
		msg = strings.Split(ansi.Wrap(it.Severity.String()+": "+it.Message, innerW, ""), "\n")
		if len(msg) > 2 {
			msg = []string{msg[0], ansi.Truncate(msg[1]+" "+msg[2], innerW, m.glyphs.Ellipsis)}
		}
	}
	content := body + "\n" + fit(m.theme.Dim.Render(strings.Join(msg, "\n")), innerW, 2)
	box := m.theme.Overlay.Width(r.W).Height(r.H).Render(content)
	return m.belowHeader(box, r)
}

// problemsClick highlights the item under the pointer; a click outside the
// box closes it (CTR-03, Q17: enter jumps, a click never does).
func (m *Model) problemsClick(x, y int) {
	r := m.problemsRect()
	if !r.Contains(x, y) {
		m.closeEditOverlay()
		return
	}
	p := &m.ed.problems
	top := term.ScrollTop(p.top, p.cur, m.problemsListH(), len(p.items))
	if i := top + y - r.Y - 2; i >= top && i < len(p.items) && i < top+m.problemsListH() {
		p.cur, p.top = i, top
	}
}
