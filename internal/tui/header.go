package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// header is the first line of every screen: what is shown, where it comes
// from and what needs attention (unavailable API groups, a failed open).
func (m Model) header(title, detail string) string {
	s := m.theme.Title.Render(title)
	if m.state == stateTree {
		if f := m.treeFindHeader(); f != "" {
			s += "  " + f
		}
	}
	if detail != "" {
		s += m.theme.Dim.Render("  " + detail)
	}
	switch {
	case m.flashErr:
		s += "  " + m.theme.Error.Render("error: "+m.flash)
	case m.flash != "":
		s += "  " + m.theme.Notice.Render(m.flash)
	}
	if ctx := m.cfg.Source.Context(); ctx != "" {
		s += m.theme.Dim.Render("  @" + ctx)
	}
	if n := m.failureNotice(); n != "" {
		s += "  " + m.theme.Notice.Render(n)
	}
	if m.notice != "" {
		s += "  " + m.theme.Notice.Render(m.notice)
	}
	return ansi.Truncate(s, m.width, m.glyphs.Ellipsis)
}

// padLine pads a styled line with spaces to width, so that a current-row
// style covers the whole line.
func padLine(s string, width int) string {
	if n := width - ansi.StringWidth(s); n > 0 {
		return s + strings.Repeat(" ", n)
	}
	return s
}

// fit renders s in exactly w by h cells.
func fit(s string, w, h int) string {
	return lipgloss.NewStyle().Width(w).Height(h).MaxWidth(w).MaxHeight(h).Render(s)
}
