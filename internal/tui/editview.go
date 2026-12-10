package tui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ninlil/kubectl-curio/internal/edit"
	"github.com/ninlil/kubectl-curio/internal/schema"
	"github.com/ninlil/kubectl-curio/internal/term"
	"github.com/ninlil/kubectl-curio/internal/validate"
)

// editView draws the edit screen in the layout step of the terminal size.
//
//	Full     header, object and details panes, status line, help line
//	Compact  header, rows, one-line description, status line ("? help")
//	Minimal  header, rows, status line
func (m Model) editView() string {
	g := m.geometry()
	switch m.ed.overlay {
	case editOverlayNone, editOverlayPicker, editOverlayView:
	default:
		return m.editHeader() + "\n" + m.editOverlayView(g)
	}
	screen := m.editBase()
	switch m.ed.overlay {
	case editOverlayPicker:
		screen = m.pickerOverlay(screen, g)
	case editOverlayView:
		screen = m.overlayAt(screen, m.viewDialogBox(), m.viewRect())
	}
	return screen
}

// editBase draws the screen without an overlay. A box that layers over the
// screen (overlayAt) is drawn on top of a fresh editBase.
func (m Model) editBase() string {
	g := m.geometry()
	header := m.editHeader()
	rows := fit(m.renderEditRows(g.treeW, g.treeH), g.treeW, g.treeH)
	status := m.statusLine(g.layout != term.Full)
	switch g.layout {
	case term.Full:
		left := m.theme.FocusedPane.Width(g.paneW).Height(g.bodyH).Render(rows)
		right := m.theme.Pane.Width(m.width - g.paneW).Height(g.bodyH).
			Render(strings.Join(m.ed.detail.render(g.detailW, g.detailH, m.selectionFor(paneDetails)), "\n"))
		return strings.Join([]string{header, lipgloss.JoinHorizontal(lipgloss.Top, left, right), status, m.editHelpLine()}, "\n")
	case term.Compact:
		desc := m.theme.Dim.Render(m.truncate(m.editDescription()))
		return strings.Join([]string{header, rows, desc, status}, "\n")
	}
	return strings.Join([]string{header, rows, status}, "\n")
}

// editHeader is the first line: the file, whether it changed and the
// problem counters, which are never cut; then the object, hidden fields,
// a flash message and the context, which are cut first. A path too long
// for the counters loses its start.
func (m Model) editHeader() string {
	o, s := m.ed.obj, m.ed.s
	t := m.theme
	title := t.Title.Render("curio") + "  "
	var keep string
	switch {
	case m.ed.ws.New():
		keep += " " + t.Modified.Render("[new]")
	case m.ed.ws.Dirty():
		keep += " " + t.Modified.Render("[+]")
	}
	if c := m.problemCounters(); c != "" {
		keep += "  " + c
	}
	path := m.ed.ws.SourceName()
	if room := m.width - lipgloss.Width(title) - lipgloss.Width(keep); lipgloss.Width(path) > room {
		path = ansi.TruncateLeft(path, lipgloss.Width(path)-room+lipgloss.Width(m.glyphs.Ellipsis), m.glyphs.Ellipsis)
		if room <= lipgloss.Width(m.glyphs.Ellipsis) {
			path = ""
		}
	}
	head := title + path + keep

	id := o.Identity()
	if n := m.ed.ws.Len(); n > 1 {
		id = fmt.Sprintf("%d/%d %s", m.ed.ws.Index()+1, n, id)
	}
	tail := t.Dim.Render("  " + id + " (" + o.APIVersion() + ")")
	switch n := s.HiddenCount(); {
	case s.ShowHidden():
		tail += t.Dim.Render("  showing hidden")
	case n > 0:
		tail += t.Dim.Render(fmt.Sprintf("  %d hidden", n))
	}
	switch {
	case m.flashErr:
		tail = "  " + t.Error.Render("error: "+m.flash) + tail
	case m.flash != "":
		tail = "  " + t.Notice.Render(m.flash) + tail
	}
	if ctx := m.cfg.Source.Context(); ctx != "" {
		tail += t.Dim.Render("  @" + ctx)
	}
	room := m.width - lipgloss.Width(head)
	if room <= 0 {
		return head
	}
	return head + ansi.Truncate(tail, room, m.glyphs.Ellipsis)
}

// problemCounters is "✗2 !1": the errors and warnings of the object, parts
// that are zero left out.
func (m Model) problemCounters() string {
	c := m.ed.s.Counts()
	var parts []string
	if c.Errors > 0 {
		parts = append(parts, m.theme.Error.Render(fmt.Sprintf("%s%d", m.glyphs.Error, c.Errors)))
	}
	if c.Warnings > 0 {
		parts = append(parts, m.theme.Warning.Render(fmt.Sprintf("%s%d", m.glyphs.Warning, c.Warnings)))
	}
	return strings.Join(parts, " ")
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// statusMessage is the error, else the notice, of the last action.
func (m Model) statusMessage() (text string, isErr bool) {
	s := m.ed.s
	switch {
	case m.ed.editing && m.ed.inputErr != "":
		return m.ed.inputErr, true
	case !m.ed.editing && s.Err() != "":
		return s.Err(), true
	case m.ed.status != "":
		return m.ed.status, m.ed.statusErr
	case s.Notice() != "":
		return s.Notice(), false
	}
	return "", false
}

// rowProblem is the first error or warning of the selected row.
func (m Model) rowProblem() (validate.Problem, bool) {
	for _, p := range m.ed.s.RowProblems() {
		if p.Severity != validate.SeverityInfo {
			return p, true
		}
	}
	return validate.Problem{}, false
}

// statusLine shows the error or notice of the last action, else the first
// problem of the selected row; the compact and minimal layouts show the
// help hint when there is nothing. Words say what a message is.
func (m Model) statusLine(hint bool) string {
	if m.ed.find.open {
		return m.ed.find.input.View()
	}
	text, isErr := m.statusMessage()
	switch {
	case isErr:
		return m.theme.Error.Render(m.truncate("error: " + text))
	case strings.HasPrefix(text, "warning: "):
		return m.theme.Warning.Render(m.truncate(text))
	case text != "":
		return m.theme.Notice.Render(m.truncate(text))
	}
	if f := m.findStatus(); f != "" {
		return m.theme.Prompt.Render(m.truncate(f))
	}
	if p, ok := m.rowProblem(); ok {
		if p.Severity == validate.SeverityError {
			return m.theme.Error.Render(m.truncate("error: " + p.Message))
		}
		return m.theme.Warning.Render(m.truncate("warning: " + p.Message))
	}
	if hint {
		return m.theme.Dim.Render(m.truncate("? help"))
	}
	return ""
}

// editHelpLine is the help line of the full layout, by mode.
func (m Model) editHelpLine() string {
	switch {
	case m.ed.overlay == editOverlayPicker:
		return m.theme.Dim.Render(m.truncate(m.ed.pick.help(m.cfg.ASCII)))
	case m.ed.editing:
		return m.truncate(m.help.ShortHelpView(m.editKeys.editHelp()))
	}
	return m.truncate(m.help.ShortHelpView(m.editKeys.browseHelp()))
}

// editDescription is the one-line description of the selected row, for the
// compact layout.
func (m Model) editDescription() string {
	f := m.ed.s.Row().Field
	if d := strings.Join(strings.Fields(f.Description), " "); d != "" {
		return f.Name + ": " + d
	}
	return f.Name + ": " + f.Type
}

// renderEditRows draws the visible rows: the marker column, then the row
// styled by role. Rows that cannot be edited are muted; in edit mode the
// input takes the value's place on the current row. A row with its own
// error or warning is tinted across the full width.
func (m Model) renderEditRows(width, height int) string {
	s := m.ed.s
	rows := s.Rows()
	highlight := m.selectionFor(paneObject)
	lines := make([]string, 0, height)
	keyAt, keyDepth, keyAdd := m.keyStepRow()
	rename := s.Stage() == edit.StageKey && s.Renaming()
	total := len(rows)
	if keyAdd {
		total++
	}
	for line := m.ed.top; line < total && len(lines) < height; line++ {
		i := line
		switch {
		case keyAdd && line == keyAt:
			lines = append(lines, m.marker(edit.Row{}, true)+m.keyStepLine(keyDepth, width-markerWidth))
			continue
		case keyAdd && line > keyAt:
			i-- // the placeholder takes a line
		}
		r := rows[i]
		current := i == s.Cursor() && !keyAdd
		live := current && m.ed.editing
		spans := r.Spans(m.glyphs, live)
		if m.view.hideTypes && !live {
			spans = edit.WithoutTypes(spans)
		}
		if live && rename {
			spans = spans[:1]
		}
		spans = edit.MarkMatches(spans, s.FindQuery())
		var b strings.Builder
		used := 0
		for _, sp := range truncateSpans(spans, width-markerWidth, m.glyphs.Ellipsis) {
			st := m.theme.EditRowFor(r.OwnMark, sp.Role, current)
			if r.Hidden || r.Access == schema.AccessFixed {
				st = m.theme.MutedFor(r.OwnMark, r.Hidden, current)
			}
			if sp.Match {
				st = m.theme.Match
			}
			b.WriteString(st.Render(sp.Text))
			used += lipgloss.Width(sp.Text)
		}
		if live {
			in := m.ed.input.View()
			b.WriteString(in)
			used += lipgloss.Width(in)
		}
		if current || m.theme.Tinted(r.OwnMark) {
			b.WriteString(m.theme.RowPad(r.OwnMark, current, width-markerWidth-used))
		}
		text := ansi.Truncate(b.String(), width-markerWidth, "")
		if highlight != nil {
			text = highlight(text, i, min(used, width-markerWidth))
		}
		lines = append(lines, m.marker(r, current)+text)
	}
	return strings.Join(lines, "\n")
}

// marker is the marker column of a row: the problem glyph (error or
// warning), then modified or read-only, then a space. The glyphs carry the
// meaning without colors.
func (m Model) marker(r edit.Row, current bool) string {
	render := func(glyph string, st lipgloss.Style) string {
		if glyph == "" {
			return m.theme.RowLine(r.OwnMark, current).Render(" ")
		}
		return m.theme.RowGlyph(r.OwnMark, st, current).Render(glyph)
	}
	var b strings.Builder
	switch r.Mark {
	case edit.MarkError:
		b.WriteString(render(m.glyphs.Error, m.theme.Error))
	case edit.MarkWarning:
		b.WriteString(render(m.glyphs.Warning, m.theme.Warning))
	default:
		b.WriteString(render("", lipgloss.Style{}))
	}
	switch {
	case r.Modified:
		b.WriteString(render(m.glyphs.Modified, m.theme.Modified))
	case r.Hidden || r.Access == schema.AccessFixed:
		b.WriteString(render(m.glyphs.ReadOnly, m.theme.Muted(r.Hidden, false)))
	default:
		b.WriteString(render("", lipgloss.Style{}))
	}
	b.WriteString(render("", lipgloss.Style{}))
	return b.String()
}

// truncateSpans cuts spans to width cells, ending with the ellipsis when
// something was cut.
func truncateSpans(spans []edit.Span, width int, ellipsis string) []edit.Span {
	total := 0
	for _, s := range spans {
		total += lipgloss.Width(s.Text)
	}
	if total <= width {
		return spans
	}
	out := make([]edit.Span, 0, len(spans))
	left := width
	for _, s := range spans {
		w := lipgloss.Width(s.Text)
		if w < left {
			out = append(out, s)
			left -= w
			continue
		}
		out = append(out, edit.Span{Text: ansi.Truncate(s.Text, left, ellipsis), Role: s.Role, Match: s.Match})
		break
	}
	return out
}
