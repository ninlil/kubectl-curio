package tui

import (
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/ninlil/kubectl-curio/internal/clip"
	"github.com/ninlil/kubectl-curio/internal/edit"
	"github.com/ninlil/kubectl-curio/internal/term"
)

// editOverlayRect is the screen rectangle of the open overlay's box.
func (m Model) editOverlayRect() clip.Rect {
	switch m.ed.overlay {
	case editOverlayCopy:
		return m.copyBoxOf(m.ed.copy)
	case editOverlayConfirm:
		return m.confirmBox()
	case editOverlayPicker:
		x, y, w, h := m.pickerBox()
		return clip.Rect{X: x, Y: y, W: w, H: h}
	case editOverlayProblems:
		return m.problemsRect()
	case editOverlayCommand:
		return m.cmdRect()
	case editOverlayObjects:
		return m.objectsRect()
	case editOverlayKind:
		return m.kindRect()
	case editOverlayView:
		return m.viewRect()
	}
	return m.geometry().overlayBox
}

// editClick handles a click on the edit screen: ignored in edit mode; in
// the picker and the problems list it highlights an entry; outside the
// help, details, YAML, copy and problems overlays it closes them; on the
// rows it selects one and toggles it on its expander. The command line
// works like the problems list. Clicks are ignored at the key step, the
// find prompt and in edit mode.
func (m *Model) editClick(x, y int) {
	g := m.geometry()
	switch {
	case m.ed.editing, m.ed.find.open, m.ed.overlay == editOverlayConfirm:
	case m.ed.overlay == editOverlayProblems:
		m.problemsClick(x, y)
	case m.ed.overlay == editOverlayCommand:
		m.cmdClick(x, y)
	case m.ed.overlay == editOverlayObjects:
		m.objectsClick(x, y)
	case m.ed.overlay == editOverlayKind:
		m.kindClick(x, y)
	case m.ed.overlay == editOverlayView:
		m.viewClick(x, y)
	case m.ed.overlay == editOverlayPicker:
		r := m.editOverlayRect()
		p := m.ed.pick
		if i := p.top + y - r.Y - 2; r.Contains(x, y) && i >= p.top && i < len(p.shown) {
			p.cursor = i
		}
	case m.ed.overlay != editOverlayNone:
		if !m.editOverlayRect().Contains(x, y) {
			m.closeEditOverlay()
		}
	case g.descRect.Contains(x, y):
		m.openEditDetails()
	default:
		m.rowClick(x, y)
	}
}

func (m *Model) rowClick(x, y int) {
	r := m.geometry().treeRect
	s := m.ed.s
	i := m.ed.top + y - r.Y
	if !r.Contains(x, y) || i >= len(s.Rows()) {
		return
	}
	row := s.Rows()[i]
	switch {
	case x-r.X == markerWidth+2*row.Depth && row.Expandable:
		s.MoveTo(i)
		s.Toggle()
	case i == s.Cursor():
		return
	default:
		s.MoveTo(i)
	}
	m.syncEdit()
}

// editWheel handles n wheel steps at x, y of the edit screen.
func (m Model) editWheel(x, y, n int) (tea.Model, tea.Cmd) {
	g := m.geometry()
	switch m.ed.overlay {
	case editOverlayPicker:
		m.ed.pick.move(sign(n))
		return m, nil
	case editOverlayYAML:
		m.ed.yaml.scroll(n)
		return m, nil
	case editOverlayDiff:
		m.ed.diff.scroll(n)
		return m, nil
	case editOverlayDetails:
		m.ed.detail.scroll(n)
		return m, nil
	case editOverlayHelp:
		m.scrollHelp(n)
		return m, nil
	case editOverlayProblems:
		m.ed.problems.move(sign(n), m.problemsListH())
		return m, nil
	case editOverlayCommand:
		m.ed.cmd.move(sign(n), m.cmdListLines())
		return m, nil
	case editOverlayObjects:
		m.ed.objects.move(sign(n), m.objectsListH())
		return m, nil
	case editOverlayKind:
		m.ed.kind.p.move(sign(n))
		return m, nil
	case editOverlayNone:
	default:
		return m, nil
	}
	switch {
	case m.ed.find.open, m.ed.s.Stage() == edit.StageKey:
		return m, nil
	case m.ed.editing:
		m.wheelStep(-sign(n))
		return m, nil
	}
	zone := g.treeRect
	if g.layout == term.Full {
		zone = g.treePane
	}
	switch {
	case zone.Contains(x, y):
		m.ed.s.Move(n)
		m.syncEditTop()
		m.ed.wheelSeq++
		return m, wheelTick(m.ed.wheelSeq)
	case g.detailPane.Contains(x, y):
		m.ed.detail.scroll(n)
	}
	return m, nil
}

// wheelStep steps the number in the input by d without committing it;
// other value types ignore the wheel.
func (m *Model) wheelStep(d int) {
	f := m.ed.s.Row().Field
	switch edit.KindOf(f) {
	case edit.ScalarInteger, edit.ScalarNumber, edit.ScalarIntOrString:
	default:
		return
	}
	next, notice, err := edit.StepValue(f, m.ed.input.Value(), d)
	if errors.Is(err, edit.ErrNotSteppable) || err != nil {
		return
	}
	m.ed.input.SetValue(next)
	m.ed.input.CursorEnd()
	m.ed.status, m.ed.statusErr = notice, false
	if m.ed.failed {
		m.ed.inputErr = m.checkInput()
	}
}

func sign(n int) int {
	switch {
	case n > 0:
		return 1
	case n < 0:
		return -1
	}
	return 0
}
