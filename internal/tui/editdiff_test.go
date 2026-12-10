package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// TEST-E5-010
func TestDiffShowsTheChangedLine(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml"})
	editGoTo(t, d, "spec.replicas")
	d.press("+D")
	if d.model().ed.overlay != editOverlayDiff {
		t.Fatalf("D does not open the diff:\n%s", d.screen())
	}
	s := d.screen()
	for _, want := range []string{"diff: +1 -1", "@@ -", "-  replicas: 1", "+  replicas: 2"} {
		if !strings.Contains(s, want) {
			t.Errorf("diff lacks %q:\n%s", want, s)
		}
	}
	d.press("D")
	if d.model().ed.overlay != editOverlayNone {
		t.Error("D does not close the diff")
	}
	d.press(":diff<enter>")
	if d.model().ed.overlay != editOverlayDiff {
		t.Error(":diff does not open the diff")
	}
	d.press("<esc>")
	d.press("D")
	d.press("q")
	if d.model().ed.overlay != editOverlayNone || d.quit {
		t.Error("q closes the diff and does not quit")
	}
}

func TestDiffWithoutChanges(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml"})
	d.press("D")
	if !strings.Contains(d.screen(), "no changes") {
		t.Errorf("an unchanged file:\n%s", d.screen())
	}
}

func TestDiffCoversEveryObjectAndIsASnapshot(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "multi.yaml"})
	editGoTo(t, d, "spec.replicas")
	d.press("+}")
	editGoTo(t, d, "metadata.name")
	d.press("<enter><c-u>renamed<enter>")
	d.press("D")
	s := d.screen()
	if !strings.Contains(s, "+  replicas: 3") || !strings.Contains(s, "+  name: renamed") {
		t.Errorf("the diff holds only one object:\n%s", s)
	}
	// the overlay shows what it was opened with
	before := d.model().ed.diff.title()
	d.press("<esc>")
	d.press("u")
	d.press("D")
	if after := d.model().ed.diff.title(); after == before {
		t.Errorf("a new D did not rebuild the diff: %q", after)
	}
}

func TestDiffHunkKeys(t *testing.T) {
	d := editDriver(t, 100, 14, options{file: "deployment-get.yaml"})
	editGoTo(t, d, "spec.replicas")
	d.press("+")
	editGoTo(t, d, "spec.template.spec.terminationGracePeriodSeconds")
	d.press("+")
	d.press("D")
	df := d.model().ed.diff
	if len(df.starts) != 2 {
		t.Fatalf("%d hunks, want 2:\n%s", len(df.starts), d.screen())
	}
	d.press("n")
	if got := d.model().ed.diff.cur; got != 1 {
		t.Errorf("n went to hunk %d", got)
	}
	if top := d.model().ed.diff.top; top == 0 {
		t.Error("n did not scroll to the second hunk")
	}
	d.press("n")
	if d.model().ed.diff.cur != 1 {
		t.Error("n moved past the last hunk")
	}
	d.press("N")
	if d.model().ed.diff.cur != 0 || d.model().ed.diff.top != 0 {
		t.Errorf("N: hunk %d top %d", d.model().ed.diff.cur, d.model().ed.diff.top)
	}
	d.press("G")
	if d.model().ed.diff.top == 0 {
		t.Error("G does not scroll to the end")
	}
	d.press("g")
	d.press("<pgdn>")
	if d.model().ed.diff.top == 0 {
		t.Error("pgdn does not scroll")
	}
}

func TestDiffAtEverySize(t *testing.T) {
	for _, sz := range sizes {
		for _, o := range []options{{}, {ascii: true}, {noColor: true}} {
			o.file = "deployment-get.yaml"
			d := editDriver(t, sz.w, sz.h, o)
			editGoTo(t, d, "spec.replicas")
			d.press("+D")
			m := d.model()
			if m.ed.overlay != editOverlayDiff {
				t.Fatalf("%s: no diff", sz.name)
			}
			g := m.geometry()
			lines := d.lines()
			if len(lines) > sz.h {
				t.Errorf("%s: %d lines on a %d line screen", sz.name, len(lines), sz.h)
			}
			for i, l := range lines {
				if w := len([]rune(l)); w > sz.w+2 {
					t.Errorf("%s line %d is %d wide: %q", sz.name, i, w, l)
				}
			}
			s := d.screen()
			if !strings.Contains(s, "diff: +1 -1") || !strings.Contains(s, "esc close") {
				t.Errorf("%s: no title or hint:\n%s", sz.name, s)
			}
			if g.overlayH >= 11 && (!strings.Contains(s, "+  replicas: 2") || !strings.Contains(s, "-  replicas: 1")) {
				t.Errorf("%s: the changed lines are not shown:\n%s", sz.name, s)
			}
			// a small screen shows the start of the hunk, which scrolls
			if g.overlayH < 11 {
				d.press("G")
				if s = d.screen(); !strings.Contains(s, "+  replicas: 2") {
					t.Errorf("%s: scrolling does not reach the added line:\n%s", sz.name, s)
				}
			}
		}
	}
}

func TestDiffGutterDropsAtNarrowWidths(t *testing.T) {
	wide := editDriver(t, 100, 30, options{file: "deployment-get.yaml"})
	editGoTo(t, wide, "spec.replicas")
	wide.press("+D")
	if !strings.Contains(wide.screen(), "214 +  replicas: 2") {
		t.Errorf("the line number is not shown:\n%s", wide.screen())
	}
	narrow := editDriver(t, 36, 14, options{file: "deployment-get.yaml"})
	editGoTo(t, narrow, "spec.replicas")
	narrow.press("+D")
	if strings.Contains(narrow.screen(), "214") {
		t.Errorf("the gutter stays at a narrow width:\n%s", narrow.screen())
	}
}

func TestDiffResizeWithTheOverlayOpen(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml"})
	editGoTo(t, d, "spec.replicas")
	d.press("+D")
	d.send(tea.WindowSizeMsg{Width: 60, Height: 10})
	m := d.model()
	if m.ed.overlay != editOverlayDiff || m.ed.diff.h != max(m.geometry().overlayH-4, 1) {
		t.Errorf("after a resize: overlay %v h %d, overlayH %d", m.ed.overlay, m.ed.diff.h, m.geometry().overlayH)
	}
	if !strings.Contains(d.screen(), "diff: +1 -1") {
		t.Errorf("the diff is gone after a resize:\n%s", d.screen())
	}
}

func TestDiffWheelAndClick(t *testing.T) {
	d := editDriver(t, 100, 14, options{file: "deployment-get.yaml"})
	editGoTo(t, d, "spec.replicas")
	d.press("+")
	editGoTo(t, d, "spec.template.spec.terminationGracePeriodSeconds")
	d.press("+")
	d.press("D")
	r := d.model().editOverlayRect()
	d.wheel(r.X+2, r.Y+2, wheelDown)
	if d.model().ed.diff.top == 0 {
		t.Error("the wheel does not scroll the diff")
	}
	top := d.model().ed.diff.top
	d.click(r.X+3, r.Y+3)
	if d.model().ed.overlay != editOverlayDiff || d.model().ed.diff.top != top {
		t.Error("a click inside the diff changed something")
	}
	d.click(0, 0)
	if d.model().ed.overlay != editOverlayNone {
		t.Error("a click outside does not close the diff")
	}
}

func TestDiffRefusesInEditMode(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml"})
	editGoTo(t, d, "spec.replicas")
	d.press("<enter>")
	if !d.model().ed.editing {
		t.Fatal("not in edit mode")
	}
	d.press("D")
	if d.model().ed.overlay != editOverlayNone || !strings.Contains(d.model().ed.input.Value(), "D") {
		t.Error("D is not text in edit mode")
	}
	m := d.model()
	m.openDiff()
	if m.ed.overlay != editOverlayNone || m.ed.status != "finish the edit first" {
		t.Errorf("the diff opened in edit mode: overlay %v status %q", m.ed.overlay, m.ed.status)
	}
}
