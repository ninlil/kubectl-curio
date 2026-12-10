package clip

import "testing"

func sel(al, ac, el, ec int) Selection {
	return Selection{Anchor: Pos{al, ac}, End: Pos{el, ec}, Active: true}
}

func TestRectClamp(t *testing.T) {
	r := Rect{X: 1, Y: 2, W: 10, H: 5} // x 1..10, y 2..6
	tests := []struct {
		name        string
		x, y        int
		cx, cy, dir int
		contains    bool
	}{
		{"inside", 5, 4, 5, 4, 0, true},
		{"left", 0, 4, 1, 4, 0, false},
		{"right", 11, 4, 10, 4, 0, false},
		{"above", 5, 1, 5, 2, -1, false},
		{"far above", 5, 0, 5, 2, -1, false},
		{"below", 5, 7, 5, 6, 1, false},
		{"top left border corner", 0, 1, 1, 2, -1, false},
		{"bottom right border corner", 11, 7, 10, 6, 1, false},
		{"last cell", 10, 6, 10, 6, 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cx, cy, dir := r.Clamp(tt.x, tt.y)
			if cx != tt.cx || cy != tt.cy || dir != tt.dir {
				t.Errorf("Clamp(%d,%d) = %d,%d,%d, want %d,%d,%d", tt.x, tt.y, cx, cy, dir, tt.cx, tt.cy, tt.dir)
			}
			if got := r.Contains(tt.x, tt.y); got != tt.contains {
				t.Errorf("Contains(%d,%d) = %v", tt.x, tt.y, got)
			}
		})
	}
}

func TestSelectionCols(t *testing.T) {
	tests := []struct {
		name    string
		s       Selection
		line, w int
		a, b    int
		ok      bool
	}{
		{"inactive", Selection{}, 0, 10, 0, 0, false},
		{"one line", sel(2, 3, 2, 5), 2, 10, 3, 6, true},
		{"one line backwards", sel(2, 5, 2, 3), 2, 10, 3, 6, true},
		{"first of several", sel(2, 3, 4, 1), 2, 10, 3, 10, true},
		{"middle", sel(2, 3, 4, 1), 3, 10, 0, 10, true},
		{"last", sel(4, 1, 2, 3), 4, 10, 0, 2, true},
		{"end past the text", sel(1, 2, 1, 50), 1, 10, 2, 10, true},
		{"start past the text", sel(1, 12, 2, 0), 1, 10, 12, 10, false},
		{"outside", sel(2, 3, 4, 1), 5, 10, 0, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, b, ok := tt.s.Cols(tt.line, tt.w)
			if ok != tt.ok || ok && (a != tt.a || b != tt.b) {
				t.Errorf("Cols = %d,%d,%v, want %d,%d,%v", a, b, ok, tt.a, tt.b, tt.ok)
			}
		})
	}
}
