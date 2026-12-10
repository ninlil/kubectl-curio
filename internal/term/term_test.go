package term

import "testing"

func TestLayoutFor(t *testing.T) {
	tests := []struct {
		w, h int
		want Layout
	}{
		{59, 24, TooSmall},
		{80, 9, TooSmall},
		{60, 10, Minimal},
		{80, 12, Minimal},
		{80, 24, Compact},
		{99, 40, Compact},
		{100, 20, Full},
		{200, 50, Full},
	}
	for _, tt := range tests {
		if got := LayoutFor(tt.w, tt.h); got != tt.want {
			t.Errorf("LayoutFor(%d, %d) = %d, want %d", tt.w, tt.h, got, tt.want)
		}
	}
}

func TestScrollWindow(t *testing.T) {
	tests := []struct {
		name                  string
		top, delta, height, n int
		want                  int
	}{
		{"down", 0, 3, 5, 20, 3},
		{"up", 10, -3, 5, 20, 7},
		{"clamped at the end", 13, 3, 5, 20, 15},
		{"clamped at the start", 1, -3, 5, 20, 0},
		{"large delta down", 0, 1000, 5, 20, 15},
		{"large delta up", 15, -1000, 5, 20, 0},
		{"window as tall as the rows", 0, 3, 20, 20, 0},
		{"window taller than the rows", 0, 3, 30, 20, 0},
		{"no rows", 0, 3, 5, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ScrollWindow(tt.top, tt.delta, tt.height, tt.n); got != tt.want {
				t.Errorf("ScrollWindow(%d, %d, %d, %d) = %d, want %d", tt.top, tt.delta, tt.height, tt.n, got, tt.want)
			}
		})
	}
}
