package tui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ninlil/kubectl-curio/internal/catalog"
	"github.com/ninlil/kubectl-curio/internal/clip"
	"github.com/ninlil/kubectl-curio/internal/cluster"
	"github.com/ninlil/kubectl-curio/internal/edit"
	"github.com/ninlil/kubectl-curio/internal/schema"
)

// kindPicker is the resource picker of a new object: the same list and
// filter as the browse screen's, in a box (RUL-008).
type kindPicker struct {
	p     picker
	after int // the object the new one follows
}

// kindListH is the most list rows the box shows.
const kindListH = 12

// newObjDocMsg is the document of the kind picked for a new object.
type newObjDocMsg struct {
	entry catalog.Entry
	after int
	doc   *schema.Document
	err   error
}

func loadNewObjDocCmd(ctx context.Context, src cluster.Source, e catalog.Entry, after int) tea.Cmd {
	return func() tea.Msg {
		doc, err := LoadDocument(ctx, src, e.GroupVersion())
		return newObjDocMsg{entry: e, after: after, doc: doc, err: err}
	}
}

// startNewObject begins adding an object after object after: the resource
// list is read on first use, then the picker opens.
func (m *Model) startNewObject(after int) tea.Cmd {
	if why := m.switchBlocked(); why != "" {
		m.editProblem(why)
		return nil
	}
	if m.catalog == nil {
		if m.ed.discovering {
			return nil
		}
		m.ed.discovering, m.ed.newAfter = true, after
		m.editNotice("loading the resource list...")
		return discoverCmd(m.ctx, m.cfg.Source)
	}
	m.openKindPicker(after)
	return m.ed.kind.p.focus()
}

// onKindDiscovered takes the resource list that a new object waited for.
func (m Model) onKindDiscovered(msg discoveredMsg) (tea.Model, tea.Cmd) {
	m.ed.discovering = false
	if msg.err != nil {
		m.editProblem(cluster.Friendly(msg.err).Error())
		return m, nil
	}
	m.catalog = catalog.New(msg.discovery)
	m.failures = msg.failures
	m.openKindPicker(m.ed.newAfter)
	return m, m.ed.kind.p.focus()
}

func (m *Model) openKindPicker(after int) {
	m.clearSelection()
	m.ed.kind = kindPicker{p: newPicker(m.catalog.Preferred(), m.theme), after: after}
	m.ed.overlay = editOverlayKind
	m.layoutKind()
	m.ed.status, m.ed.statusErr = "", false
}

// kindRect is the screen rectangle of the picker box (CTR-02).
func (m Model) kindRect() clip.Rect {
	w := min(100, m.width-4)
	rows := min(max(len(m.ed.kind.p.matches), 1), kindListH)
	h := min(rows+4, m.height-2)
	return centeredBox(m.width, m.height, w, h)
}

func (m Model) kindListLines() int { return max(m.kindRect().H-4, 1) }

func (m *Model) layoutKind() {
	r := m.kindRect()
	p := &m.ed.kind.p
	p.rows = m.kindListLines()
	p.filter.SetWidth(max(r.W-2-lipgloss.Width(p.filter.Prompt)-1, 1))
	p.scroll()
}

// kindKey handles a key of the kind picker.
func (m Model) kindKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	p := &m.ed.kind.p
	h := m.kindListLines()
	switch msg.String() {
	case "esc":
		if p.filter.Value() != "" {
			p.filter.SetValue("")
			p.refilter()
			m.layoutKind()
			return m, nil
		}
		m.closeEditOverlay()
		return m, nil
	case "enter":
		e, ok := p.selected()
		if !ok {
			return m, nil
		}
		after := m.ed.kind.after
		m.closeEditOverlay()
		return m.addKind(e, after)
	case "up", "ctrl+p":
		p.move(-1)
		return m, nil
	case "down", "ctrl+n":
		p.move(1)
		return m, nil
	case "pgup":
		p.move(-max(h-1, 1))
		return m, nil
	case "pgdown":
		p.move(max(h-1, 1))
		return m, nil
	}
	var cmd tea.Cmd
	before := p.filter.Value()
	p.filter, cmd = p.filter.Update(msg)
	if p.filter.Value() != before {
		p.refilter()
	}
	m.layoutKind()
	return m, cmd
}

// addKind adds an object of kind e after object after, loading the
// document of its group-version first when needed.
func (m Model) addKind(e catalog.Entry, after int) (tea.Model, tea.Cmd) {
	if doc, ok := m.docs[e.GroupVersion()]; ok {
		m.addObject(e, doc, after)
		return m, nil
	}
	m.editNotice("loading the schema of " + e.QualifiedName() + "...")
	return m, loadNewObjDocCmd(m.ctx, m.cfg.Source, e, after)
}

func (m Model) onNewObjDoc(msg newObjDocMsg) (tea.Model, tea.Cmd) {
	if m.state != stateEdit {
		return m, nil
	}
	if msg.err != nil {
		m.editProblem(fmt.Sprintf("schema for %s could not be loaded: %s", msg.entry.GroupVersion(), cluster.Friendly(msg.err)))
		return m, nil
	}
	m.docs[msg.entry.GroupVersion()] = msg.doc
	m.bindLoaded()
	m.addObject(msg.entry, msg.doc, msg.after)
	return m, nil
}

// addObject inserts a skeleton of kind e after object after, opens it and
// puts the cursor on metadata.name; edit mode is not started.
func (m *Model) addObject(e catalog.Entry, doc *schema.Document, after int) {
	text, err := edit.SkeletonText(doc, e.GroupVersion(), e.Kind)
	if err != nil {
		m.editProblem(err.Error())
		return
	}
	o, err := m.ed.ws.Add(text, after)
	if err != nil {
		m.editProblem(err.Error())
		return
	}
	if err := m.bindObject(o, doc); err != nil {
		m.editProblem(err.Error())
		return
	}
	o.Session().Select(edit.Path{"metadata", "name"})
	m.showCurrent()
	m.editNotice("added " + e.Kind)
}

// kindClick highlights the resource under the pointer; a click outside the
// box closes it (Q17).
func (m *Model) kindClick(x, y int) {
	r := m.kindRect()
	if !r.Contains(x, y) {
		m.closeEditOverlay()
		return
	}
	p := &m.ed.kind.p
	if i := p.top + y - r.Y - 2; i >= p.top && i < len(p.matches) && i < p.top+p.rows {
		p.cursor = i
		p.scroll()
	}
}

// kindView draws the box: the filter and the matching resources.
func (m Model) kindView() string {
	r := m.kindRect()
	p := m.ed.kind.p
	innerW := r.W - 2
	lines := []string{p.filter.View()}
	for i := p.top; i < len(p.matches) && len(lines) <= p.rows; i++ {
		text := ansi.Truncate(pickerRow(p.matches[i], p.cols), innerW, m.glyphs.Ellipsis)
		if i == p.cursor {
			text = m.theme.Current.Render(text) + m.theme.Pad(innerW-lipgloss.Width(text))
		}
		lines = append(lines, text)
	}
	if len(p.matches) == 0 {
		lines = append(lines, m.theme.Dim.Render(" no match"))
	}
	hint := fmt.Sprintf("new object: %d of %d, enter picks, esc cancels", len(p.matches), len(p.all))
	body := fit(strings.Join(lines, "\n"), innerW, r.H-3)
	box := m.theme.Overlay.Width(r.W).Height(r.H).Render(body + "\n" + m.theme.Dim.Render(ansi.Truncate(hint, innerW, m.glyphs.Ellipsis)))
	return m.belowHeader(box, r)
}
