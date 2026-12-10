package tui

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ninlil/kubectl-curio/internal/edit"
	"github.com/ninlil/kubectl-curio/internal/term"
)

// diffContext is the number of unchanged lines around each change.
const diffContext = 3

// diffGutterMinWidth is the narrowest overlay that still shows line numbers.
const diffGutterMinWidth = 40

// diffView is the read-only diff of the file as loaded or last saved
// against what a save would write. It is a snapshot made when it opens.
type diffView struct {
	lines          []edit.DiffLine
	starts         []int // the hunk header lines
	added, removed int
	numW           int // digits of the largest line number
	top            int
	cur            int // the hunk n and N moved to last
	h              int // visible lines
}

// openDiff opens the diff overlay (RUL-004 of the E5 plan).
func (m *Model) openDiff() {
	if m.ed.editing {
		m.ed.status, m.ed.statusErr = "finish the edit first", true
		return
	}
	lines := m.ed.ws.Diff(diffContext)
	d := diffView{lines: lines, starts: edit.HunkStarts(lines)}
	d.added, d.removed = edit.DiffStat(lines)
	for _, l := range lines {
		d.numW = max(d.numW, len(strconv.Itoa(max(l.Old, l.New))))
	}
	m.clearSelection()
	m.ed.diff = d
	m.ed.diff.resize(m.geometry())
	m.ed.overlay = editOverlayDiff
}

func (d *diffView) resize(g geometry) {
	d.h = max(g.overlayH-4, 1) // border, title and hint
	d.scroll(0)
}

func (d *diffView) scroll(n int) { d.top = term.ScrollWindow(d.top, n, d.h, len(d.lines)) }

// hunk shows the next (dir 1) or previous (dir -1) hunk at the top, as far
// as the window can go.
func (d *diffView) hunk(dir int) {
	if len(d.starts) == 0 {
		return
	}
	d.cur = max(0, min(d.cur+dir, len(d.starts)-1))
	d.top = 0
	d.scroll(d.starts[d.cur])
}

// title says how much the diff holds.
func (d diffView) title() string {
	if len(d.lines) == 0 {
		return "no changes"
	}
	return "diff: +" + strconv.Itoa(d.added) + " -" + strconv.Itoa(d.removed)
}

// diffKey scrolls the diff; esc, q or D closes it.
func (m Model) diffKey(msg tea.KeyPressMsg) Model {
	k := m.editKeys
	d := &m.ed.diff
	switch {
	case keyIs(msg, k.Back.Keys()...), keyIs(msg, k.Quit.Keys()...), keyIs(msg, k.Diff.Keys()...):
		m.closeEditOverlay()
	case keyIs(msg, k.Down.Keys()...):
		d.scroll(1)
	case keyIs(msg, k.Up.Keys()...):
		d.scroll(-1)
	case keyIs(msg, k.PageDown.Keys()...), keyIs(msg, "space"):
		d.scroll(d.h - 1)
	case keyIs(msg, k.PageUp.Keys()...):
		d.scroll(1 - d.h)
	case keyIs(msg, k.Top.Keys()...):
		d.top = 0
	case keyIs(msg, k.Bottom.Keys()...):
		d.scroll(len(d.lines))
	case keyIs(msg, k.FindNext.Keys()...):
		d.hunk(1)
	case keyIs(msg, k.FindPrev.Keys()...):
		d.hunk(-1)
	}
	return m
}

// diffView draws the diff in the overlay box.
func (m Model) diffView(g geometry) string {
	innerW, innerH := g.overlayW-2, g.overlayH-2
	d := m.ed.diff
	gutter := 0
	if innerW >= diffGutterMinWidth && d.numW > 0 {
		gutter = d.numW + 1
	}
	ls := make([]string, 0, innerH)
	ls = append(ls, m.theme.Title.Render(ansi.Truncate(d.title(), innerW, m.glyphs.Ellipsis)))
	for i := d.top; i < len(d.lines) && len(ls) < innerH-1; i++ {
		ls = append(ls, m.diffLine(d.lines[i], gutter, innerW))
	}
	if len(d.lines) == 0 {
		ls = append(ls, m.theme.Dim.Render("the file as loaded or last saved is what a save writes"))
	}
	hint := "esc close, " + m.editKeys.Down.Help().Key + " scroll"
	if len(d.starts) > 1 {
		hint += ", n/N hunk"
	}
	content := fit(strings.Join(ls, "\n"), innerW, innerH-1) + "\n" + m.theme.Dim.Render(ansi.Truncate(hint, innerW, ""))
	box := m.theme.Overlay.Width(g.overlayW).Height(g.overlayH).Render(content)
	return m.belowHeader(box, g.overlayBox)
}

// diffLine draws one line: the line number, then the + - or space and the text.
func (m Model) diffLine(l edit.DiffLine, gutter, width int) string {
	num := ""
	if gutter > 0 && l.Kind != '@' {
		n := l.New
		if l.Kind == '-' {
			n = l.Old
		}
		num = padLeft(strconv.Itoa(n), gutter-1) + " "
	} else if gutter > 0 {
		num = strings.Repeat(" ", gutter)
	}
	text := string(l.Kind) + l.Text
	if l.Kind == '@' {
		text = l.Text
	}
	text = ansi.Truncate(text, max(width-gutter, 1), m.glyphs.Ellipsis)
	switch l.Kind {
	case '+':
		text = m.theme.DiffAdd.Render(text)
	case '-':
		text = m.theme.DiffDel.Render(text)
	case '@':
		text = m.theme.Prompt.Render(text)
	default:
		text = m.theme.Dim.Render(text)
	}
	return m.theme.Dim.Render(num) + text
}

// padLeft pads s with spaces on the left to width w.
func padLeft(s string, w int) string {
	if n := w - ansi.StringWidth(s); n > 0 {
		return strings.Repeat(" ", n) + s
	}
	return s
}
