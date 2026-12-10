package tui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ninlil/kubectl-curio/internal/catalog"
	"github.com/ninlil/kubectl-curio/internal/clip"
	"github.com/ninlil/kubectl-curio/internal/term"
)

// picker is the resource list: a filter input and the matching resources.
type picker struct {
	all     []catalog.Entry
	matches []catalog.Entry
	filter  textinput.Model
	cursor  int
	top     int
	rows    int // visible list rows, set by the layout
	cols    pickerColumns
}

// pickerColumns are the widths of the name, short names and group/version
// columns, taken from all entries so the columns stay put while filtering.
type pickerColumns struct{ name, short, gv int }

func newPicker(entries []catalog.Entry, theme Theme) picker {
	f := textinput.New()
	f.Prompt = "/ "
	f.Placeholder = "type to filter"
	f.SetStyles(theme.Input)
	return picker{all: entries, matches: entries, filter: f, cols: measureColumns(entries)}
}

func measureColumns(entries []catalog.Entry) pickerColumns {
	var c pickerColumns
	for _, e := range entries {
		c.name = max(c.name, ansi.StringWidth(e.Name))
		c.short = max(c.short, ansi.StringWidth(strings.Join(e.ShortNames, ",")))
		c.gv = max(c.gv, ansi.StringWidth(e.GroupVersion()))
	}
	return c
}

func (p *picker) focus() tea.Cmd { return p.filter.Focus() }

func (p *picker) selected() (catalog.Entry, bool) {
	if len(p.matches) == 0 {
		return catalog.Entry{}, false
	}
	return p.matches[p.cursor], true
}

func (p *picker) move(d int) {
	p.cursor = max(0, min(p.cursor+d, len(p.matches)-1))
	p.scroll()
}

func (p *picker) scroll() {
	p.top = term.ScrollTop(p.top, p.cursor, p.rows, len(p.matches))
}

// refilter applies the filter text and puts the cursor on the best match.
func (p *picker) refilter() {
	p.matches = catalog.Filter(p.all, p.filter.Value())
	p.cursor, p.top = 0, 0
}

// pickerClick selects the entry under the pointer; enter opens it.
func (m *Model) pickerClick(x, y int) {
	r := m.pickerRect()
	p := &m.picker
	i := p.top + y - r.Y
	if !r.Contains(x, y) || i >= len(p.matches) || i == p.cursor {
		return
	}
	p.cursor = i
	p.scroll()
}

func (m Model) pickerKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	p := &m.picker
	switch {
	case key.Matches(msg, m.keys.Back):
		return m.quit()
	case msg.String() == "up", msg.String() == "ctrl+p":
		p.move(-1)
	case msg.String() == "down", msg.String() == "ctrl+n":
		p.move(1)
	case key.Matches(msg, m.keys.PageUp):
		p.move(-max(1, p.rows-1))
	case key.Matches(msg, m.keys.PageDown):
		p.move(max(1, p.rows-1))
	case key.Matches(msg, m.keys.Open):
		if e, ok := p.selected(); ok {
			return m.open(openRequest{entry: e})
		}
	default:
		before := p.filter.Value()
		var cmd tea.Cmd
		p.filter, cmd = p.filter.Update(msg)
		if p.filter.Value() != before {
			p.refilter()
			m.notice = ""
		}
		return m, cmd
	}
	return m, nil
}

// pickerForward gives non-key messages, such as cursor blinks, to the input.
func (m Model) pickerForward(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	m.picker.filter, cmd = m.picker.filter.Update(msg)
	return m, cmd
}

// showPickerHelp reports whether the layout has room for the help line.
func (m Model) showPickerHelp() bool { return m.height >= 13 }

// pickerRect is the screen rectangle of the list rows, below the header and
// the filter line.
func (m Model) pickerRect() clip.Rect {
	rows := m.height - 2
	if m.showPickerHelp() {
		rows--
	}
	return clip.Rect{X: 0, Y: 2, W: m.width, H: max(rows, 1)}
}

func (m *Model) relayoutPicker() {
	m.picker.rows = m.pickerRect().H
	m.picker.filter.SetWidth(max(m.width-4, 1))
	m.picker.scroll()
}

func (m Model) pickerView() string {
	p := m.picker
	header := m.header("Resources", fmt.Sprintf("%d of %d", len(p.matches), len(p.all)))

	lines := make([]string, 0, p.rows)
	for i := p.top; i < len(p.matches) && len(lines) < p.rows; i++ {
		text := ansi.Truncate(pickerRow(p.matches[i], p.cols), m.width, m.glyphs.Ellipsis)
		if i == p.cursor {
			text = m.theme.Current.Render(padLine(text, m.width))
		}
		lines = append(lines, text)
	}
	if len(p.matches) == 0 {
		lines = append(lines, m.theme.Dim.Render(" no match"))
	}

	parts := []string{header, ansi.Truncate(p.filter.View(), m.width, ""), fit(strings.Join(lines, "\n"), m.width, p.rows)}
	if m.showPickerHelp() {
		hint := "type to filter, " + m.keys.Down.Help().Key + " select, enter open, esc quit"
		parts = append(parts, m.theme.Dim.Render(ansi.Truncate(hint, m.width, m.glyphs.Ellipsis)))
	}
	return strings.Join(parts, "\n")
}

// pickerRow lists name, short names, group/version and scope of a resource.
func pickerRow(e catalog.Entry, c pickerColumns) string {
	scope := "cluster"
	if e.Namespaced {
		scope = "namespaced"
	}
	return fmt.Sprintf(" %-*s  %-*s  %-*s  %s", c.name, e.Name, c.short, strings.Join(e.ShortNames, ","), c.gv, e.GroupVersion(), scope)
}
