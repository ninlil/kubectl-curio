// Package clip is the UI-free core of mouse selection and clipboard copy:
// screen rectangles, selections over content lines, the text a selection or
// a copy section stands for, and where copied text goes.
package clip

// Rect is a screen rectangle: zero-based origin, W x H cells.
type Rect struct{ X, Y, W, H int }

// Contains reports whether the cell x, y lies inside r.
func (r Rect) Contains(x, y int) bool {
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

// Clamp moves x, y into r. dir is -1 when y is above r, +1 when it is below
// and 0 otherwise; a pointer left or right of r only has its x clamped.
func (r Rect) Clamp(x, y int) (cx, cy, dir int) {
	cx = max(r.X, min(x, r.X+r.W-1))
	switch {
	case y < r.Y:
		return cx, r.Y, -1
	case y >= r.Y+r.H:
		return cx, r.Y + r.H - 1, 1
	}
	return cx, y, 0
}

// Pos is a content position: the index of a pane's content line (tree row
// or wrapped details line) and a cell column in it.
type Pos struct{ Line, Col int }

func (p Pos) before(q Pos) bool {
	return p.Line < q.Line || p.Line == q.Line && p.Col < q.Col
}

// Selection runs from the anchor cell to the end cell, both included, in
// reading order. It lives in content coordinates, so it stays on the same
// text while the pane scrolls.
type Selection struct {
	Anchor, End Pos
	Active      bool
}

// Ordered returns the selection ends in reading order.
func (s Selection) Ordered() (start, end Pos) {
	if s.End.before(s.Anchor) {
		return s.End, s.Anchor
	}
	return s.Anchor, s.End
}

// Cols is the selected cell range [a, b) of a content line that is
// lineWidth cells wide.
func (s Selection) Cols(line, lineWidth int) (a, b int, ok bool) {
	if !s.Active {
		return 0, 0, false
	}
	start, end := s.Ordered()
	if line < start.Line || line > end.Line {
		return 0, 0, false
	}
	a, b = 0, lineWidth
	if line == start.Line {
		a = start.Col
	}
	if line == end.Line {
		b = min(end.Col+1, lineWidth)
	}
	return a, b, a < b
}
