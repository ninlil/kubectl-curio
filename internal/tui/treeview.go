package tui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/ninlil/kubectl-curio/internal/schema"
	"github.com/ninlil/kubectl-curio/internal/term"
	"github.com/ninlil/kubectl-curio/internal/tree"
)

// treeScreen is the schema tree of one resource.
type treeScreen struct {
	t   *tree.Tree
	req openRequest
	top int // first visible row

	wheelSeq int // the latest wheel event over the tree; see wheelTickMsg

	overlay overlay
	copy    copyMenu
	detail  detailView
	find    treeFind
	newObj  newObjectPrompt
}

// showTree opens the tree of a resource, at the requested field path.
func (m Model) showTree(req openRequest, doc *schema.Document, root schema.Field) (tea.Model, tea.Cmd) {
	t := tree.New(doc, root, m.order)
	if len(req.path) > 0 {
		if err := t.OpenAt(req.path); err != nil {
			return m.openFailed(req, err)
		}
	}
	m.tv = treeScreen{t: t, req: req, detail: newDetailView()}
	m.clearSelection()
	m.state = stateTree
	m.notice = treeNotice(req, root)
	m.relayoutTree()
	return m, nil
}

// treeNotice tells about other groups serving the same name and about CRDs
// without schema.
func treeNotice(req openRequest, root schema.Field) string {
	var notes []string
	if root.NoSchema {
		notes = append(notes, "no schema beyond apiVersion, kind and metadata")
	}
	if n := len(req.alternatives); n > 0 {
		names := make([]string, 0, min(n, 3))
		for _, a := range req.alternatives[:min(n, 3)] {
			names = append(names, a.QualifiedName())
		}
		notes = append(notes, "also: "+strings.Join(names, ", "))
	}
	return strings.Join(notes, "; ")
}

func (m Model) treeKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.tv.find.open {
		return m.treeFindKey(msg)
	}
	switch m.tv.overlay {
	case overlayNone:
	case overlayCopy:
		return m.copyKey(msg)
	case overlayView:
		return m.viewKey(msg)
	case overlayNewObject:
		return m.newObjectKey(msg)
	default:
		return m.overlayKey(msg), nil
	}
	t := m.tv.t
	switch {
	case key.Matches(msg, m.keys.Quit):
		return m.quit()
	case key.Matches(msg, m.keys.Back) && t.FindQuery() != "":
		t.Find("")
	case key.Matches(msg, m.keys.Back):
		m.state = statePicker
		m.notice = ""
		return m, m.picker.focus()
	case key.Matches(msg, m.keys.Help):
		m.tv.overlay = overlayHelp
	case key.Matches(msg, m.keys.NewObject):
		return m, m.openNewObject()
	case key.Matches(msg, m.keys.Find):
		m.openTreeFind()
	case key.Matches(msg, m.keys.FindNext):
		m.treeFindNext(false)
	case key.Matches(msg, m.keys.FindPrev):
		m.treeFindNext(true)
	case key.Matches(msg, m.keys.Details):
		m.openDetails()
	case key.Matches(msg, m.keys.Copy):
		m.openCopy()
	case key.Matches(msg, m.keys.ScrollDown):
		m.tv.detail.scroll(1)
	case key.Matches(msg, m.keys.ScrollUp):
		m.tv.detail.scroll(-1)
	case key.Matches(msg, m.keys.Order):
		m.order = schema.OrderConventional
		if t.Order() == schema.OrderConventional {
			m.order = schema.OrderAlpha
		}
		t.SetOrder(m.order)
		m.keys.setOrder(m.order)
	case key.Matches(msg, m.keys.Types):
		m.toggleTypes()
	case key.Matches(msg, m.keys.View):
		m.openView()
	case key.Matches(msg, m.keys.Mouse):
		m.mouse = !m.mouse
		m.keys.setMouse(m.mouse)
		m.flash = "mouse capture " + onOff(m.mouse)
	case key.Matches(msg, m.keys.Up):
		t.Move(-1)
	case key.Matches(msg, m.keys.Down):
		t.Move(1)
	case key.Matches(msg, m.keys.PageUp):
		t.Move(-max(1, m.geometry().treeH-1))
	case key.Matches(msg, m.keys.PageDown):
		t.Move(max(1, m.geometry().treeH-1))
	case key.Matches(msg, m.keys.Top):
		t.MoveTo(0)
	case key.Matches(msg, m.keys.Bottom):
		t.MoveTo(len(t.Rows()) - 1)
	case key.Matches(msg, m.keys.Expand):
		if !t.Expand() && t.Selected().Expanded {
			t.Move(1) // into the children of an open node
		}
	case key.Matches(msg, m.keys.Collapse):
		t.Collapse()
	case key.Matches(msg, m.keys.Toggle):
		t.Toggle()
	case key.Matches(msg, m.keys.ExpandAll):
		m.notice = ""
		if t.ExpandAll() {
			m.notice = fmt.Sprintf("expanded the first %d nodes only", tree.MaxExpandAll)
		}
	case key.Matches(msg, m.keys.Parent):
		t.Parent()
	}
	m.syncTree()
	return m, nil
}

// syncTree keeps the cursor row inside the visible window and the details in
// step with the selection.
func (m *Model) syncTree() {
	m.keys.setBack(m.tv.t.FindQuery() != "")
	m.syncTop()
	m.syncDetail(false)
}

// syncTop keeps the cursor row inside the visible window.
func (m *Model) syncTop() {
	g := m.geometry()
	m.tv.top = term.ScrollTop(m.tv.top, m.tv.t.Cursor(), g.treeH, len(m.tv.t.Rows()))
}

func (m *Model) relayoutTree() {
	if m.tv.t == nil {
		return
	}
	m.syncTree()
	m.syncDetail(true)
	if m.tv.overlay == overlayNewObject {
		m.layoutNewObject()
	}
}

func (m Model) treeView() string {
	if o := m.tv.overlay; o != overlayNone && o != overlayView && o != overlayNewObject {
		e := m.tv.req.entry
		return m.header(e.Kind, e.GroupVersion()) + "\n" + m.overlayView(m.geometry())
	}
	screen := m.treeBase()
	switch m.tv.overlay {
	case overlayView:
		screen = m.overlayAt(screen, m.viewDialogBox(), m.viewRect())
	case overlayNewObject:
		screen = m.overlayAt(screen, m.newObjectView(), m.newObjectRect())
	}
	return screen
}

// treeBase draws the screen without an overlay. A box that layers over the
// screen (overlayAt) is drawn on top of a fresh treeBase.
func (m Model) treeBase() string {
	g := m.geometry()
	e := m.tv.req.entry
	header := m.header(e.Kind, e.GroupVersion())

	rows := fit(m.renderRows(g.treeW, g.treeH), g.treeW, g.treeH)
	switch g.layout {
	case term.Full:
		left := m.theme.FocusedPane.Width(g.paneW).Height(g.bodyH).Render(rows)
		right := m.theme.Pane.Width(m.width - g.paneW).Height(g.bodyH).Render(strings.Join(m.tv.detail.renderMarked(g.detailW, g.detailH, m.detailMark(), m.selectionFor(paneDetails)), "\n"))
		footer := m.truncate(m.help.ShortHelpView(m.keys.ShortHelp()))
		return strings.Join([]string{header, lipgloss.JoinHorizontal(lipgloss.Top, left, right), footer}, "\n")
	case term.Compact:
		return strings.Join([]string{
			header, rows,
			m.markFind(m.truncate(m.description()), m.theme.Dim.Render),
			m.theme.Dim.Render(m.truncate("? help")),
		}, "\n")
	}
	return header + "\n" + rows
}

// renderRows draws the visible rows styled by role; the current row has the
// current-row variants and its background over the full width.
func (m Model) renderRows(width, height int) string {
	rows := m.tv.t.Rows()
	highlight := m.selectionFor(paneTree)
	lines := make([]string, 0, height)
	for i := m.tv.top; i < len(rows) && len(lines) < height; i++ {
		current := i == m.tv.t.Cursor()
		var b strings.Builder
		used := 0
		spans := rows[i].Spans(m.glyphs)
		if m.view.hideTypes {
			spans = tree.WithoutTypes(spans)
		}
		spans = tree.MarkMatches(spans, m.tv.t.FindQuery())
		for _, s := range tree.Truncate(spans, width, m.glyphs.Ellipsis) {
			st := m.theme.Row(s.Role, current)
			if s.Match {
				st = m.theme.Match
			}
			b.WriteString(st.Render(s.Text))
			used += lipgloss.Width(s.Text)
		}
		if current {
			b.WriteString(m.theme.Pad(width - used))
		}
		line := b.String()
		if highlight != nil {
			line = highlight(line, i, used)
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}
