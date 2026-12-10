package tui

import (
	"errors"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/ninlil/kubectl-curio/internal/clip"
	"github.com/ninlil/kubectl-curio/internal/edit"
	"github.com/ninlil/kubectl-curio/internal/term"
)

// objectText is the rows of the edit screen, without the marker column.
type objectText struct{}

func (objectText) rect(m *Model) clip.Rect {
	r := m.geometry().treeRect
	r.X, r.W = r.X+markerWidth, max(r.W-markerWidth, 0)
	return r
}
func (objectText) lines(m *Model) int { return len(m.ed.s.Rows()) }
func (objectText) top(m *Model) int   { return m.ed.top }

// scroll moves the window over the rows and leaves the cursor where it is.
func (p objectText) scroll(m *Model, n int) bool {
	top := term.ScrollWindow(m.ed.top, n, p.rect(m).H, p.lines(m))
	moved := top != m.ed.top
	m.ed.top = top
	return moved
}

func (p objectText) text(m *Model, sel clip.Selection) string {
	return clip.TreeText(editLines(m.ed.s.Rows(), m.glyphs, p.rect(m).W, m.view.hideTypes), sel)
}

// editLines are the rows as plain text for TreeText, without the marker
// column and cut to width cells like the screen (CTR-01).
func editLines(rows []edit.Row, g term.Glyphs, width int, hideTypes bool) []clip.Line {
	out := make([]clip.Line, len(rows))
	for i, r := range rows {
		var shown, full strings.Builder
		// copies hold the text of the file, not the decoded view
		spans := slices.DeleteFunc(r.Spans(g, false), func(s edit.Span) bool { return s.Role == edit.RoleDecoded })
		if hideTypes {
			spans = edit.WithoutTypes(spans)
		}
		for _, s := range truncateSpans(spans, width, g.Ellipsis) {
			shown.WriteString(s.Text)
		}
		for _, s := range spans {
			full.WriteString(s.Text)
		}
		out[i] = clip.Line{Text: shown.String(), Full: full.String(), Glyph: 2 * r.Depth}
	}
	return out
}

// editPaneAt is the text pane under the cell x, y of the edit screen. Edit
// mode has none, so a drag never takes the input's text away.
func (m *Model) editPaneAt(x, y int) paneID {
	g := m.geometry()
	switch {
	case m.ed.editing, m.ed.find.open:
	case m.ed.overlay == editOverlayDetails:
		if g.overlayRect.Contains(x, y) {
			return paneOverlay
		}
	case m.ed.overlay != editOverlayNone:
	case objectText{}.rect(m).Contains(x, y):
		return paneObject
	case g.detailRect.Contains(x, y):
		return paneDetails
	}
	return paneNone
}

// schemaPath is the field path of a row path: element indexes dropped.
func schemaPath(p edit.Path) []string {
	out := make([]string, 0, len(p))
	for _, s := range p {
		if !strings.HasPrefix(s, "[") {
			out = append(out, s)
		}
	}
	return out
}

// openEditCopy opens the copy overlay for the selected row; the root row's
// path is the object's kind.
func (m *Model) openEditCopy() {
	r := m.ed.s.Row()
	path := schemaPath(r.Path)
	if len(path) == 0 {
		path = []string{m.ed.obj.Kind()}
	}
	m.clearSelection()
	m.ed.copy = copyMenu{sections: m.editSections(r, path)}
	if r.Set {
		if reg, err := m.ed.s.Copy(); err == nil {
			m.ed.copy.reg = &reg
		}
	}
	m.ed.overlay = editOverlayCopy
}

// editSections are the copy entries of a row: its value ("v", what yy
// copies) when it is set, then the field's descriptive sections (CTR-05).
func (m Model) editSections(r edit.Row, path []string) []clip.Section {
	out := clip.FieldSections(r.Field, path)
	if !r.Set {
		return out
	}
	text, err := m.ed.s.SubtreeYAML()
	if err != nil || text == "" {
		return out
	}
	label := "value"
	if r.Expandable || r.Kind == edit.RowArray || r.Kind == edit.RowMap {
		label = "subtree as YAML"
	}
	return append([]clip.Section{{Key: "v", Label: label, Text: text}}, out...)
}

// editCopyKey copies the section of a key and closes the overlay; esc
// closes it.
func (m Model) editCopyKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if key.Matches(msg, m.editKeys.Back) {
		m.closeEditOverlay()
		return m, nil
	}
	s, ok := m.ed.copy.section(msg.String())
	if !ok {
		return m, nil
	}
	if s.Key == "v" && m.ed.copy.reg != nil {
		m.register = *m.ed.copy.reg
	}
	m.closeEditOverlay()
	return m, m.copyText(s.Label, s.Text)
}

// paste puts the register at the selected row (p after, P before).
func (m *Model) paste(before bool) {
	s := m.ed.s
	err := s.Paste(m.register, before)
	switch {
	case errors.Is(err, edit.ErrNothingCopied):
		m.ed.status = err.Error()
	case err == nil:
		m.ed.status = "pasted " + m.register.Type + " at " + s.Row().Path.Display()
	}
}

func (m Model) editCopyView() string { return m.copyViewOf(m.ed.copy) }
