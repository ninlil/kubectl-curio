package tui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/ninlil/kubectl-curio/internal/clip"
	"github.com/ninlil/kubectl-curio/internal/term"
)

// geometry is the layout of the tree screen: a pure function of the terminal
// size, used to size the components, to draw them (REQ-012) and to find what
// is under the mouse pointer.
//
//	Full     header, tree and details panes side by side, help line
//	Compact  header, tree, one-line description, "? help" hint
//	Minimal  header and tree; details and help are overlays
type geometry struct {
	layout           term.Layout
	bodyH            int // rows between the header and the footer
	statusH          int // status line of the editor, above the help line
	paneW            int // outer width of the tree pane (full layout)
	treeW, treeH     int
	detailW, detailH int // inner size of the details pane (full layout)
	overlayW         int // outer size of overlays
	overlayH         int

	// Screen rectangles, all zero when the terminal is too small.
	treeRect    clip.Rect // text of the tree rows
	detailRect  clip.Rect // text of the details pane (full layout)
	treePane    clip.Rect // outer tree pane, border included (full layout)
	detailPane  clip.Rect // outer details pane, border included (full layout)
	descRect    clip.Rect // description line (compact layout)
	overlayBox  clip.Rect // outer box of the help and details overlays
	overlayRect clip.Rect // text of the details overlay: inside the border, above the hint
}

func (m Model) geometry() geometry {
	g := geometry{layout: term.LayoutFor(m.width, m.height)}
	g.overlayW = min(m.width-2, 80)
	g.overlayH = min(m.height-1, 24)
	if m.state == stateEdit {
		g.statusH = 1
	}
	switch g.layout {
	case term.Full:
		g.bodyH = m.height - 2 - g.statusH
		g.paneW = m.width * 55 / 100
		g.treeW, g.treeH = g.paneW-2, g.bodyH-2
		g.detailW, g.detailH = m.width-g.paneW-2, g.bodyH-2
	case term.Compact:
		// in the editor the status line takes the place of the "? help" hint
		g.bodyH = m.height - 3
		g.treeW, g.treeH = m.width, g.bodyH
	default:
		g.bodyH = m.height - 1 - g.statusH
		g.treeW, g.treeH = m.width, g.bodyH
	}
	g.treeH = max(g.treeH, 1)

	switch g.layout {
	case term.TooSmall:
		return g
	case term.Full:
		g.treeRect = clip.Rect{X: 1, Y: 2, W: g.treeW, H: g.treeH}
		g.detailRect = clip.Rect{X: g.paneW + 1, Y: 2, W: g.detailW, H: g.detailH}
		g.treePane = clip.Rect{X: 0, Y: 1, W: g.paneW, H: g.bodyH}
		g.detailPane = clip.Rect{X: g.paneW, Y: 1, W: m.width - g.paneW, H: g.bodyH}
	case term.Compact:
		g.treeRect = clip.Rect{X: 0, Y: 1, W: m.width, H: g.treeH}
		g.descRect = clip.Rect{X: 0, Y: 1 + g.treeH, W: m.width, H: 1}
	default:
		g.treeRect = clip.Rect{X: 0, Y: 1, W: m.width, H: g.treeH}
	}
	g.overlayBox = centeredBox(m.width, m.height, g.overlayW, g.overlayH)
	b := g.overlayBox
	g.overlayRect = clip.Rect{X: b.X + 1, Y: b.Y + 1, W: g.overlayW - 2, H: g.overlayH - 3}
	return g
}

// centeredBox is a w x h box centred in the area below the header, rounded
// like lipgloss.Place.
func centeredBox(width, height, w, h int) clip.Rect {
	return clip.Rect{X: (width - w) / 2, Y: 1 + (height-1-h)/2, W: w, H: h}
}

// overlayAt draws box over a rendered screen with its top-left corner at r,
// keeping the screen around it. The screen is rendered again for every
// frame, so what is behind the box is never stale. The box is clamped to
// the screen below the header.
func (m Model) overlayAt(screen, box string, r clip.Rect) string {
	r.X = max(min(r.X, m.width-1), 0)
	r.Y = max(min(r.Y, m.height-1), 1)
	return splice(screen, box, r.X, r.Y, m.width)
}

// placeAt draws box with its top-left corner at r.X, r.Y on a blank area of
// width x height cells.
func placeAt(box string, r clip.Rect, width, height int) string {
	blank := strings.Repeat(" ", width)
	lines := make([]string, height)
	for i := range lines {
		lines[i] = blank
	}
	for i, b := range strings.Split(box, "\n") {
		y := r.Y + i
		if y < 0 || y >= height {
			continue
		}
		line := strings.Repeat(" ", r.X) + b
		if n := width - ansi.StringWidth(line); n > 0 {
			line += strings.Repeat(" ", n)
		}
		lines[y] = ansi.Truncate(line, width, "")
	}
	return strings.Join(lines, "\n")
}
