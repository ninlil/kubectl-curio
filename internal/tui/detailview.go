package tui

import (
	"strings"

	"charm.land/bubbles/v2/viewport"
	"github.com/charmbracelet/x/ansi"

	"github.com/ninlil/kubectl-curio/internal/clip"
	"github.com/ninlil/kubectl-curio/internal/term"
	"github.com/ninlil/kubectl-curio/internal/tree"
)

// detailView is wrapped details text. The viewport only keeps the scroll
// offset; render draws the lines, so that a selection can be highlighted.
type detailView struct {
	vp    viewport.Model
	src   string
	lines []clip.WrappedLine
}

func newDetailView() detailView { return detailView{vp: viewport.New()} }

// set wraps src to w x h cells. The scroll offset is kept when the text is
// the same, and reset otherwise; nothing is done when nothing changed.
func (d *detailView) set(src string, w, h int) {
	if d.lines != nil && src == d.src && w == d.vp.Width() && h == d.vp.Height() {
		return
	}
	if src != d.src {
		d.vp.SetYOffset(0)
	}
	d.src = src
	d.lines = clip.Wrap(src, w)
	d.vp.SetWidth(w)
	d.vp.SetHeight(h)
	texts := make([]string, len(d.lines))
	for i, l := range d.lines {
		texts[i] = l.Text
	}
	d.vp.SetContentLines(texts)
}

// YOffset is the index of the first visible line.
func (d detailView) YOffset() int { return d.vp.YOffset() }

// scroll moves the view by n lines and reports whether it moved.
func (d *detailView) scroll(n int) bool {
	before := d.vp.YOffset()
	if n < 0 {
		d.vp.ScrollUp(-n)
	} else {
		d.vp.ScrollDown(n)
	}
	return d.vp.YOffset() != before
}

// render draws h lines, each w cells wide; highlight, when set, styles the
// selected cells of content line i, which has width text cells.
func (d detailView) render(w, h int, highlight func(line string, i, width int) string) []string {
	return d.renderMarked(w, h, nil, highlight)
}

// renderMarked is render with mark, when set, styling each line's text
// first (the find matches).
func (d detailView) renderMarked(w, h int, mark func(string) string, highlight func(line string, i, width int) string) []string {
	out := make([]string, 0, h)
	for i := d.vp.YOffset(); i < len(d.lines) && len(out) < h; i++ {
		text := d.lines[i].Text
		styled := text
		if mark != nil {
			styled = mark(text)
		}
		line := padLine(styled, w)
		if highlight != nil {
			line = highlight(line, i, ansi.StringWidth(text))
		}
		out = append(out, line)
	}
	for len(out) < h {
		out = append(out, strings.Repeat(" ", w))
	}
	return out
}

// treeLines are the displayed rows as plain text for TreeText, cut to width
// cells like the screen; with hideTypes the type text is left out, as on
// screen.
func treeLines(rows []tree.Row, g term.Glyphs, width int, hideTypes bool) []clip.Line {
	out := make([]clip.Line, len(rows))
	for i, r := range rows {
		spans := r.Spans(g)
		if hideTypes {
			spans = tree.WithoutTypes(spans)
		}
		var b, full strings.Builder
		for _, s := range tree.Truncate(spans, width, g.Ellipsis) {
			b.WriteString(s.Text)
		}
		for _, s := range spans {
			full.WriteString(s.Text)
		}
		out[i] = clip.Line{Text: b.String(), Full: full.String(), Glyph: 2 * r.Depth}
	}
	return out
}
