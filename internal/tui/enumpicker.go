package tui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ninlil/kubectl-curio/internal/term"
)

// pickAction is what a key did to an open enum picker.
type pickAction int

const (
	pickOpen      pickAction = iota // still picking
	pickChosen                      // a value was chosen
	pickCancelled                   // closed without a choice
)

// enumPicker selects one of a field's enum values in a box next to the row.
// Typing filters at once, since the box has no other use for letters. huh's
// Select was evaluated for this and rejected (ADR 0001).
type enumPicker struct {
	title    string
	choices  []string
	shown    []string
	filter   string
	cursor   int
	top      int
	w, h     int // inner size of the box
	theme    Theme
	selector string
}

func newEnumPicker(title string, choices []string, current string, w, h int, th Theme, selector string) *enumPicker {
	p := &enumPicker{title: title, choices: choices, shown: choices, w: w, h: h, theme: th, selector: selector}
	p.cursor = max(slices.Index(choices, current), 0)
	p.scroll()
	return p
}

func (p *enumPicker) rows() int { return max(p.h-1, 1) }

func (p *enumPicker) scroll() {
	p.top = term.ScrollTop(p.top, p.cursor, p.rows(), len(p.shown))
}

// move moves the highlight by n entries.
func (p *enumPicker) move(n int) {
	p.cursor = max(0, min(p.cursor+n, len(p.shown)-1))
	p.scroll()
}

func (p *enumPicker) refilter() {
	keep := ""
	if p.cursor < len(p.shown) {
		keep = p.shown[p.cursor]
	}
	p.shown = nil
	q := strings.ToLower(p.filter)
	for _, c := range p.choices {
		if strings.Contains(strings.ToLower(c), q) {
			p.shown = append(p.shown, c)
		}
	}
	p.cursor = max(slices.Index(p.shown, keep), 0)
}

// key handles a key press; with pickChosen, the string is the chosen value.
func (p *enumPicker) key(msg tea.KeyPressMsg) (pickAction, string) {
	last := max(len(p.shown)-1, 0)
	switch msg.String() {
	case "up", "ctrl+p":
		p.cursor = max(p.cursor-1, 0)
	case "down", "ctrl+n":
		p.cursor = min(p.cursor+1, last)
	case "home":
		p.cursor = 0
	case "end":
		p.cursor = last
	case "pgup":
		p.cursor = max(p.cursor-p.rows(), 0)
	case "pgdown":
		p.cursor = min(p.cursor+p.rows(), last)
	case "enter":
		if p.cursor < len(p.shown) {
			return pickChosen, p.shown[p.cursor]
		}
	case "esc":
		if p.filter == "" {
			return pickCancelled, ""
		}
		p.filter = ""
		p.refilter()
	case "backspace":
		if r := []rune(p.filter); len(r) > 0 {
			p.filter = string(r[:len(r)-1])
			p.refilter()
		}
	default:
		if msg.Text != "" && msg.Mod&^tea.ModShift == 0 {
			p.filter += msg.Text
			p.refilter()
		}
	}
	p.scroll()
	return pickOpen, ""
}

func (p *enumPicker) resize(w, h int) {
	p.w, p.h = w, h
	p.scroll()
}

// view renders exactly w x h cells.
func (p *enumPicker) view() string {
	fit := func(s string, st lipgloss.Style) string {
		s = ansi.Truncate(s, p.w, "")
		return st.Render(s + strings.Repeat(" ", p.w-lipgloss.Width(s)))
	}
	head := fit(p.title, p.theme.Title)
	if p.filter != "" {
		head = fit("/"+p.filter, p.theme.Option)
	}
	lines := []string{head}
	pad := strings.Repeat(" ", lipgloss.Width(p.selector))
	for i := p.top; i < len(p.shown) && len(lines) < p.h; i++ {
		if i == p.cursor {
			lines = append(lines, fit(p.selector+p.shown[i], p.theme.OptionCurrent))
		} else {
			lines = append(lines, fit(pad+p.shown[i], p.theme.Option))
		}
	}
	if len(p.shown) == 0 && len(lines) < p.h {
		lines = append(lines, fit(pad+"(no match)", p.theme.Dim))
	}
	for len(lines) < p.h {
		lines = append(lines, strings.Repeat(" ", p.w))
	}
	return strings.Join(lines, "\n")
}

func (p *enumPicker) help(ascii bool) string {
	if ascii {
		return "type to filter, up/down move, enter choose, esc clear/cancel"
	}
	return "type to filter • ↑/↓ move • enter choose • esc clear/cancel"
}

// openPicker opens the enum picker of the selected row.
func (m *Model) openPicker() {
	r := m.ed.s.Row()
	w, h := m.pickerSize()
	m.clearSelection()
	m.ed.pick = newEnumPicker(r.Name, r.Field.Enum, r.Value, w, h, m.theme, m.glyphs.Collapsed+" ")
	m.ed.overlay = editOverlayPicker
}

// enumPickerKey handles keys of the open picker; enter stores the choice.
func (m Model) enumPickerKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch act, v := m.ed.pick.key(msg); act {
	case pickChosen:
		m.closeEditOverlay()
		_ = m.ed.s.Choose(v) // an error shows on the status line
	case pickCancelled:
		m.closeEditOverlay()
	}
	m.syncEdit()
	return m, nil
}

// pickerSize is the inner size of the picker: as wide as the longest choice
// with the selector, as tall as the choices and a title line, limited to the
// larger free space above or below the selected row so it stays visible.
func (m Model) pickerSize() (w, h int) {
	r := m.ed.s.Row()
	g := m.geometry()
	w = lipgloss.Width(r.Name)
	for _, c := range r.Field.Enum {
		w = max(w, lipgloss.Width(m.glyphs.Collapsed+" "+c))
	}
	w = max(min(w+1, g.treeW-2), 1)
	row := m.ed.s.Cursor() - m.ed.top
	free := max(row, g.treeH-row-1)
	h = max(min(1+len(r.Field.Enum), free-2), 2)
	return w, h
}

// pickerBox is the screen rectangle of the picker's box: next to the row's
// value, below it when it fits, else above it.
func (m Model) pickerBox() (x, y, w, h int) {
	g := m.geometry()
	box := m.theme.Overlay.Render(m.ed.pick.view())
	w, h = lipgloss.Width(box), lipgloss.Height(box)
	row := g.treeRect.Y + m.ed.s.Cursor() - m.ed.top
	y = row + 1
	if y+h > g.treeRect.Y+g.treeRect.H {
		y = max(row-h, g.treeRect.Y)
	}
	x = g.treeRect.X + markerWidth + lipgloss.Width(m.ed.s.Row().Prefix(m.glyphs))
	x = max(min(x, g.treeRect.X+g.treeRect.W-w), 0)
	return x, y, w, h
}

// pickerOverlay draws the picker over the screen, keeping the styles of the
// text on both sides of the box.
func (m Model) pickerOverlay(screen string, _ geometry) string {
	box := m.theme.Overlay.Render(m.ed.pick.view())
	x, y, _, _ := m.pickerBox()
	return splice(screen, box, x, y, m.width)
}

// splice draws box over base with its top-left corner at x, y, keeping the
// styles of the base text on both sides. placeAt draws on a blank area, so
// it cannot draw over the rows. A box edge that cuts a double-width rune
// leaves a blank cell in its place, so the row keeps its width.
func splice(base, box string, x, y, width int) string {
	lines := strings.Split(base, "\n")
	for i, b := range strings.Split(box, "\n") {
		row := y + i
		if row < 0 || row >= len(lines) {
			continue
		}
		l := lines[row]
		if w := lipgloss.Width(l); w < width {
			l += strings.Repeat(" ", width-w)
		}
		bw := lipgloss.Width(b)
		left := ansi.Truncate(l, x, "")
		right := ansi.TruncateLeft(l, x+bw, "")
		leftPad := strings.Repeat(" ", max(x-lipgloss.Width(left), 0))
		rightPad := strings.Repeat(" ", max(lipgloss.Width(l)-x-bw-lipgloss.Width(right), 0))
		lines[row] = left + leftPad + ansi.ResetStyle + b + rightPad + right
	}
	return strings.Join(lines, "\n")
}
