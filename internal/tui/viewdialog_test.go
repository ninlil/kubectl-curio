package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ninlil/kubectl-curio/internal/clip"
	"github.com/ninlil/kubectl-curio/internal/term"
)

// sizes are the terminal sizes of every layout step: 60x10 is Minimal,
// 60x13 and 80x24 are Compact, 100x20 and 120x40 are Full (the details
// pane exists only there).
var sizes = []struct {
	name string
	w, h int
}{
	{"minimal", 60, 10},
	{"compact-min", 60, 13},
	{"compact", 80, 24},
	{"full-min", 100, 20},
	{"wide", 120, 40},
}

// lines is the screen without styles, one entry per line.
func (d *driver) lines() []string { return strings.Split(d.screen(), "\n") }

// rectText is the text of the cells of r, one entry per row, padded with
// spaces where a line is shorter.
func rectText(lines []string, r clip.Rect) []string {
	out := make([]string, r.H)
	for i := range out {
		line := ""
		if y := r.Y + i; y >= 0 && y < len(lines) {
			line = lines[y]
		}
		cell := ansi.Cut(line, r.X, r.X+r.W)
		out[i] = cell + strings.Repeat(" ", max(r.W-ansi.StringWidth(cell), 0))
	}
	return out
}

func TestRectTextCutsAScreenRectangle(t *testing.T) {
	ls := []string{"abcdef", "ghi", "jklmno"}
	got := rectText(ls, clip.Rect{X: 2, Y: 0, W: 3, H: 3})
	want := []string{"cde", "i  ", "lmn"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("row %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestSizesCoverEveryLayoutStep(t *testing.T) {
	for _, sz := range sizes {
		d := treeDriver(t, sz.w, sz.h, options{resource: "deploy"})
		if n := len(d.lines()); n > sz.h {
			t.Errorf("%s: %d lines on a %d-row terminal", sz.name, n, sz.h)
		}
	}
}

// stubBox is a bordered box of five lines, wide enough to cut the panes.
func stubBox() string {
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Render("one\ntwo\nthree")
}

// checkComposite asserts the invariants of a box drawn over a screen: the
// same number of lines, every line outside the box rows identical, every
// box row as wide as the screen, the text left and right of the box kept
// and the box text inside its rectangle.
func checkComposite(t *testing.T, name, base, box string, r clip.Rect, composed string, width int) {
	t.Helper()
	bl, cl := strings.Split(base, "\n"), strings.Split(composed, "\n")
	if len(bl) != len(cl) {
		t.Fatalf("%s: %d lines became %d", name, len(bl), len(cl))
	}
	boxLines := strings.Split(box, "\n")
	for i, l := range cl {
		if i < r.Y || i >= r.Y+r.H {
			if l != bl[i] {
				t.Errorf("%s: line %d outside the box changed:\n base %q\n got  %q", name, i, bl[i], l)
			}
			continue
		}
		if w := ansi.StringWidth(l); w != width {
			t.Errorf("%s: box line %d is %d cells wide, want %d: %q", name, i, w, width, ansi.Strip(l))
		}
		plainBase, got := ansi.Strip(bl[i]), ansi.Strip(l)
		if left := ansi.Cut(plainBase, 0, r.X); !strings.HasPrefix(got, left) {
			t.Errorf("%s: line %d left of the box differs:\n base %q\n got  %q", name, i, plainBase, got)
		}
		if right := ansi.Cut(plainBase, r.X+r.W, width); !strings.HasSuffix(strings.TrimRight(got, " "), strings.TrimRight(right, " ")) {
			t.Errorf("%s: line %d right of the box differs:\n base %q\n got  %q", name, i, plainBase, got)
		}
		if inside, want := ansi.Cut(got, r.X, r.X+r.W), ansi.Strip(boxLines[i-r.Y]); inside != want {
			t.Errorf("%s: line %d inside the box = %q, want %q", name, i, inside, want)
		}
	}
}

// TestOverlayAtKeepsTheScreenAroundTheBox is the compositing proof of
// TEST-TV-001: a box over the base screen of both screens, at every layout
// step, with Unicode and ASCII glyphs, and over a row with double-width text.
func TestOverlayAtKeepsTheScreenAroundTheBox(t *testing.T) {
	wide := filepath.Join(t.TempDir(), "wide.yaml")
	text := "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: wide\ndata:\n  jp: 日本語日本語日本語日本語日本語日本語日本語日本語\n  mode: production\n"
	if err := os.WriteFile(wide, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	box := stubBox()
	bw, bh := lipgloss.Width(box), lipgloss.Height(box)
	for _, sz := range sizes {
		for _, ascii := range []bool{false, true} {
			r := centeredBox(sz.w, sz.h, bw, bh)
			name := fmt.Sprintf("%s ascii=%v", sz.name, ascii)

			tv := treeDriver(t, sz.w, sz.h, options{resource: "deploy", ascii: ascii})
			tv.press("<right>jj<right>")
			m := tv.model()
			base := m.treeBase()
			checkComposite(t, "tree "+name, base, box, r, m.overlayAt(base, box, r), sz.w)

			for _, file := range []string{"deployment-get.yaml", wide} {
				resource := ""
				if file == wide {
					resource = "data"
				}
				ed := editDriver(t, sz.w, sz.h, options{file: file, resource: resource, ascii: ascii})
				m := ed.model()
				base := m.editBase()
				checkComposite(t, "edit "+filepath.Base(file)+" "+name, base, box, r, m.overlayAt(base, box, r), sz.w)
			}
		}
	}
}

// TestViewDialogBoxMatchesItsRectangle covers TEST-TV-002 and TEST-TV-003
// for the box alone: content, size, and a position that is centered, inside
// the tree rows and in front of both panes in the Full layout.
func TestViewDialogBoxMatchesItsRectangle(t *testing.T) {
	for _, sz := range sizes {
		for _, ascii := range []bool{false, true} {
			d := editDriver(t, sz.w, sz.h, options{file: "deployment-get.yaml", ascii: ascii})
			m := d.model()
			g := m.geometry()
			r := m.viewRect()
			box := ansi.Strip(m.viewDialogBox())
			name := fmt.Sprintf("%s ascii=%v", sz.name, ascii)

			if lipgloss.Width(box) != r.W || lipgloss.Height(box) != r.H {
				t.Errorf("%s: box is %dx%d, rectangle %dx%d", name, lipgloss.Width(box), lipgloss.Height(box), r.W, r.H)
			}
			for _, want := range []string{"Hidden fields", "hidden", "enter/esc/v close"} {
				if !strings.Contains(box, want) {
					t.Errorf("%s: box lacks %q:\n%s", name, want, box)
				}
			}
			if want := centeredBox(sz.w, sz.h, r.W, r.H); r != want {
				t.Errorf("%s: rectangle %+v is not centered %+v", name, r, want)
			}
			if r.Y < g.treeRect.Y || r.Y+r.H > g.treeRect.Y+g.treeRect.H {
				t.Errorf("%s: rectangle %+v leaves the tree rows %+v", name, r, g.treeRect)
			}
			if visible := g.treeRect.H - r.H; visible < 2 {
				t.Errorf("%s: only %d tree rows stay visible", name, visible)
			}
			if hasTitle := strings.Contains(box, "View"); hasTitle != (g.treeH-(len(m.viewToggles())+4) >= 2) {
				t.Errorf("%s: title presence is wrong:\n%s", name, box)
			}
			if g.layout == term.Full && (!overlaps(r, g.treePane) || !overlaps(r, g.detailPane)) {
				t.Errorf("%s: rectangle %+v is not in front of both panes %+v %+v", name, r, g.treePane, g.detailPane)
			}
		}
	}
}

func overlaps(a, b clip.Rect) bool {
	return a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H
}

// dialogScreen describes a screen for the tests of the dialog that hold for
// both: how to open it, where its cursor is, which key is listed and what
// that key changes on the screen outside the box.
type dialogScreen struct {
	name   string
	open   func(t *testing.T, w, h int, ascii bool) *driver
	cursor func(d *driver) string
	base   func(m Model) string // the screen without the dialog
	key    string               // a listed toggle key
	label  string               // the label of that toggle in the box
	// on reports the effect of key being on, in text outside the box.
	on func(d *driver) bool
}

func dialogScreens() []dialogScreen {
	return []dialogScreen{{
		name: "browse",
		open: func(t *testing.T, w, h int, ascii bool) *driver {
			return treeDriver(t, w, h, options{resource: "deploy", ascii: ascii})
		},
		cursor: selectedPath,
		base:   func(m Model) string { return m.treeBase() },
		key:    "T",
		label:  "Type labels",
		on:     func(d *driver) bool { return !strings.Contains(d.screen(), "apiVersion  string") },
	}, {
		name: "editor",
		open: func(t *testing.T, w, h int, ascii bool) *driver {
			// status comes first in the file, so with . it is the row below
			// the root: outside the box at every size
			file := filepath.Join(t.TempDir(), "web.yaml")
			text := "status:\n  replicas: 1\napiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: web\n  labels:\n    app: web\n"
			if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
			return editDriver(t, w, h, options{file: file, ascii: ascii})
		},
		cursor: editPath,
		base:   func(m Model) string { return m.editBase() },
		key:    ".",
		label:  "Hidden fields",
		on: func(d *driver) bool {
			return strings.Contains(d.lines()[d.model().geometry().treeRect.Y+1], "status")
		},
	}}
}

// viewIsOpen reports that the dialog is on screen.
func viewIsOpen(d *driver) bool { return d.model().viewOpen() }

// TestDialogIsLayeredOverTheScreen is TEST-TV-001 with the real dialog: the
// screen below it is the normal screen, and at the Full layout the box lies
// over both panes.
func TestDialogIsLayeredOverTheScreen(t *testing.T) {
	for _, sc := range dialogScreens() {
		for _, sz := range sizes {
			for _, ascii := range []bool{false, true} {
				name := fmt.Sprintf("%s %s ascii=%v", sc.name, sz.name, ascii)
				d := sc.open(t, sz.w, sz.h, ascii)
				d.press("v")
				if !viewIsOpen(d) {
					t.Fatalf("%s: v did not open the dialog", name)
				}
				m := d.model()
				r := m.viewRect()
				checkComposite(t, name, sc.base(m), ansi.Strip(m.viewDialogBox()), r, d.m.View().Content, sz.w)
				for _, want := range []string{sc.label, "enter/esc/v close"} {
					if got := strings.Join(rectText(d.lines(), r), "\n"); !strings.Contains(got, want) {
						t.Errorf("%s: the box lacks %q:\n%s", name, want, got)
					}
				}
				if g := m.geometry(); g.layout == term.Full {
					if !overlaps(r, g.treePane) || !overlaps(r, g.detailPane) {
						t.Errorf("%s: box %+v is not over both panes", name, r)
					}
					// the details pane above the box still shows
					top := clip.Rect{X: g.detailRect.X, Y: g.detailRect.Y, W: g.detailRect.W, H: r.Y - g.detailRect.Y}
					if top.H > 0 && strings.TrimSpace(strings.Join(rectText(d.lines(), top), "")) == "" {
						t.Errorf("%s: the details above the box are empty", name)
					}
				}
			}
		}
	}
}

// TestToggleRedrawsTheScreenBehindTheDialog is TEST-TV-004 and TEST-TV-005:
// with the dialog open, a listed key changes the rows outside the box at
// once, the box shows the new state, and the same key again restores the
// exact earlier screen.
func TestToggleRedrawsTheScreenBehindTheDialog(t *testing.T) {
	for _, sc := range dialogScreens() {
		for _, sz := range sizes {
			name := sc.name + " " + sz.name
			d := sc.open(t, sz.w, sz.h, false)
			d.press("v")
			before := d.m.View().Content
			if sc.on(d) {
				t.Fatalf("%s: the effect is on before the toggle", name)
			}
			d.press(sc.key)
			if !viewIsOpen(d) {
				t.Errorf("%s: %s closed the dialog", name, sc.key)
			}
			if !sc.on(d) {
				t.Errorf("%s: %s changed nothing outside the box:\n%s", name, sc.key, d.screen())
			}
			if after := d.m.View().Content; after == before {
				t.Errorf("%s: the screen did not change", name)
			}
			d.press(sc.key)
			if got := d.m.View().Content; got != before {
				t.Errorf("%s: %s twice did not restore the screen", name, sc.key)
			}
		}
	}
}

// TestDialogKeys is TEST-TV-006: enter, esc and v close without reverting;
// other keys do nothing; opening and closing alone change nothing.
func TestDialogKeys(t *testing.T) {
	for _, sc := range dialogScreens() {
		for _, closeKey := range []string{"<enter>", "<esc>", "v"} {
			d := sc.open(t, 100, 30, false)
			d.press("jj")
			cursor, top := sc.cursor(d), d.model().tv.top
			plain := d.m.View().Content
			d.press("v")
			d.press(closeKey)
			if viewIsOpen(d) || d.m.View().Content != plain || sc.cursor(d) != cursor {
				t.Errorf("%s: v then %s changed the screen", sc.name, closeKey)
			}
			d.press("v" + sc.key + closeKey)
			if viewIsOpen(d) || !sc.on(d) {
				t.Errorf("%s: %s closed the dialog but reverted the toggle (open=%v, on=%v)", sc.name, closeKey, viewIsOpen(d), sc.on(d))
			}
			if d.model().tv.top != top && sc.name == "browse" {
				t.Errorf("%s: the scroll position changed", sc.name)
			}
		}

		d := sc.open(t, 100, 30, false)
		d.press("jj")
		cursor, screenBefore := sc.cursor(d), ""
		d.press("v")
		screenBefore = d.m.View().Content
		for _, k := range []string{"j", "k", "q", "y", "?", "/", "x", "a", "i", "o", "m", "<tab>", "<up>", "<down>", "<right>", "<left>", "<space>", "<pgdn>", "g", "G"} {
			d.press(k)
			if !viewIsOpen(d) || sc.cursor(d) != cursor || d.m.View().Content != screenBefore {
				t.Fatalf("%s: unlisted key %q changed something (open=%v cursor=%q)", sc.name, k, viewIsOpen(d), sc.cursor(d))
			}
		}
		d.press("<c-c>")
		d.run()
		if !d.quit {
			t.Errorf("%s: ctrl+c does not quit with the dialog open", sc.name)
		}
	}
}

// TestDialogFollowsResizes is the resize part of TEST-TV-003: the dialog
// stays open, is placed again and still composes over the new screen, also
// through a terminal that is too small.
func TestDialogFollowsResizes(t *testing.T) {
	for _, sc := range dialogScreens() {
		d := sc.open(t, 60, 10, false)
		d.press("v")
		for _, sz := range []struct{ w, h int }{{120, 40}, {100, 20}, {60, 13}, {50, 8}, {60, 10}, {80, 24}} {
			d.send(tea.WindowSizeMsg{Width: sz.w, Height: sz.h})
			m := d.model()
			if !m.viewOpen() {
				t.Fatalf("%s: the dialog closed at %dx%d", sc.name, sz.w, sz.h)
			}
			if sz.w < 60 || sz.h < 10 {
				if !strings.Contains(d.screen(), "terminal too small") {
					t.Errorf("%s: %dx%d: %q", sc.name, sz.w, sz.h, d.screen())
				}
				continue
			}
			checkComposite(t, fmt.Sprintf("%s %dx%d", sc.name, sz.w, sz.h), sc.base(m), ansi.Strip(m.viewDialogBox()), m.viewRect(), d.m.View().Content, sz.w)
		}
	}
}

// TestOtherOverlaysStillReplaceThePanels is TEST-TV-008: the dialog is the
// only box layered over the screen, help still replaces it.
func TestOtherOverlaysStillReplaceThePanels(t *testing.T) {
	d := treeDriver(t, 100, 30, options{resource: "deploy"})
	d.press("?")
	if strings.Contains(d.screen(), "apiVersion  string") {
		t.Errorf("tree rows show through the help:\n%s", d.screen())
	}
	e := editDriver(t, 100, 30, options{file: "deployment-get.yaml"})
	e.press("?")
	if strings.Contains(e.screen(), "kind: Deployment") {
		t.Errorf("editor rows show through the help:\n%s", e.screen())
	}
}

// TestEditorDialogIsOnlyForBrowseMode: v typed into an input, the find
// prompt or the palette is text; the palette entry opens the dialog.
func TestEditorDialogIsOnlyForBrowseMode(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml", resource: "metadata.name"})
	d.press("<enter>v")
	if m := d.model(); !m.ed.editing || m.viewOpen() || !strings.Contains(m.ed.input.Value(), "v") {
		t.Errorf("v in an input: editing=%v open=%v input=%q", m.ed.editing, m.viewOpen(), m.ed.input.Value())
	}
	d.press("<esc>")

	d.press("/v")
	if m := d.model(); !m.ed.find.open || m.viewOpen() {
		t.Errorf("v in the find prompt: open=%v", m.viewOpen())
	}
	d.press("<esc>")

	d.press(":view options<enter>")
	if !viewIsOpen(d) {
		t.Fatalf("the palette entry did not open the dialog:\n%s", d.screen())
	}
	d.press("v")
	if viewIsOpen(d) {
		t.Error("v did not close the dialog")
	}
}

// TestOpeningTheDialogClearsASelection: a highlight would point at stale
// cells behind the box.
func TestOpeningTheDialogClearsASelection(t *testing.T) {
	d := treeDriver(t, 100, 30, options{resource: "deploy"})
	got := recordCopies(t)
	d.drag(4, 2, 14, 3)
	if !d.model().hasSelection() {
		t.Fatalf("no selection after a drag (copied %v)", *got)
	}
	d.press("v")
	if d.model().hasSelection() {
		t.Error("the selection survived opening the dialog")
	}
}

// TestDialogMouse is TEST-TV-007: the dialog is modal for the mouse.
func TestDialogMouse(t *testing.T) {
	for _, sc := range dialogScreens() {
		for _, sz := range sizes {
			name := sc.name + " " + sz.name
			got := recordCopies(t)
			d := sc.open(t, sz.w, sz.h, false)
			d.press("v")
			m := d.model()
			r := m.viewRect()
			cursor := sc.cursor(d)
			outside := clip.Rect{X: 2, Y: 2, W: 1, H: 1} // a tree row cell outside the box
			if r.Contains(outside.X, outside.Y) {
				t.Fatalf("%s: the probe cell is inside the box %+v", name, r)
			}

			// the wheel and a drag over the panes do nothing
			d.wheel(outside.X, outside.Y, wheelDown)
			d.drag(outside.X, outside.Y, outside.X+10, outside.Y+2)
			if !viewIsOpen(d) || sc.cursor(d) != cursor || d.model().hasSelection() || len(*got) != 0 {
				t.Errorf("%s: wheel or drag acted on the panes (open=%v cursor=%q copies=%v)", name, viewIsOpen(d), sc.cursor(d), *got)
			}

			// a click on the hint line, inside the box, does nothing
			d.click(r.X+2, r.Y+r.H-2)
			if !viewIsOpen(d) || sc.on(d) {
				t.Errorf("%s: a click on the hint changed something", name)
			}

			// a click on the toggle line toggles and keeps the dialog open
			row := r.Y + r.H - 3
			d.click(r.X+2, row)
			if !viewIsOpen(d) || !sc.on(d) {
				t.Errorf("%s: a click on the toggle line did not toggle (open=%v on=%v)", name, viewIsOpen(d), sc.on(d))
			}

			// a click outside closes and does not select the row under it
			d.click(outside.X, outside.Y)
			if viewIsOpen(d) || sc.cursor(d) != cursor {
				t.Errorf("%s: a click outside (open=%v cursor=%q, want %q)", name, viewIsOpen(d), sc.cursor(d), cursor)
			}

			// after closing, a click selects again
			d.click(outside.X, outside.Y+2)
			if sc.cursor(d) == cursor {
				t.Errorf("%s: the click after closing did not select a row", name)
			}
		}
	}
}

// rows (not out of the details), and T again restores the exact screen.
func TestTypeKeyHidesTheTypesOfTheBrowseRows(t *testing.T) {
	for _, sz := range sizes {
		d := treeDriver(t, sz.w, sz.h, options{resource: "deploy"})
		before := d.m.View().Content
		if !strings.Contains(d.screen(), "apiVersion  string") {
			t.Fatalf("%s: no type before:\n%s", sz.name, d.screen())
		}
		d.press("T")
		got := d.screen()
		if strings.Contains(got, "apiVersion  string") || !strings.Contains(got, "apiVersion") {
			t.Errorf("%s: types not hidden:\n%s", sz.name, got)
		}
		if !d.model().view.hideTypes {
			t.Errorf("%s: setting not stored", sz.name)
		}
		d.press("T")
		if after := d.m.View().Content; after != before {
			t.Errorf("%s: T twice did not restore the screen", sz.name)
		}
	}
}
