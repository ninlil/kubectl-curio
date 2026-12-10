package tui

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"

	"github.com/ninlil/kubectl-curio/internal/catalog"
)

func pickerDriver(t *testing.T, w, h int, o options) *driver {
	t.Helper()
	d := newDriver(t, w, h, o)
	d.start()
	if d.model().state != statePicker {
		t.Fatalf("state = %v, want the picker", d.model().state)
	}
	return d
}

// checkFits asserts the screen has exactly h lines, none wider than w.
func checkFits(t *testing.T, d *driver, w, h int) {
	t.Helper()
	lines := strings.Split(d.screen(), "\n")
	if len(lines) != h {
		t.Errorf("%dx%d: %d lines, want %d\n%s", w, h, len(lines), h, strings.Join(lines, "\n"))
	}
	for i, l := range lines {
		if cells := ansi.StringWidth(l); cells > w {
			t.Errorf("%dx%d: line %d is %d cells wide: %q", w, h, i, cells, l)
		}
	}
}

func TestPickerShowsTheResources(t *testing.T) {
	d := pickerDriver(t, 100, 30, options{})
	screen := d.screen()
	for _, want := range []string{"Resources", "@fixture", "1 API group unavailable", "accesscontrolpolicies", "hub.traefik.io/v1alpha1", "namespaced", "cluster"} {
		if !strings.Contains(screen, want) {
			t.Errorf("screen lacks %q:\n%s", want, screen)
		}
	}
	if got := d.model().picker.cursor; got != 0 {
		t.Errorf("cursor = %d", got)
	}
}

func TestPickerAlignsColumnsToTheWidestEntry(t *testing.T) {
	entries := []catalog.Entry{
		{Name: "pods", Version: "v1", ShortNames: []string{"po"}, Namespaced: true},
		{Group: "admissionregistration.k8s.io", Version: "v1", Name: "mutatingwebhookconfigurations"},
		{Group: "apiextensions.k8s.io", Version: "v1", Name: "customresourcedefinitions", ShortNames: []string{"crd", "crds", "xrd"}},
	}
	cols := measureColumns(entries)
	var starts []int
	for i, e := range entries {
		row := pickerRow(e, cols)
		got := []int{strings.Index(row, e.GroupVersion()), strings.LastIndex(row, " ") + 1}
		if i == 0 {
			starts = got
			continue
		}
		if got[0] != starts[0] || got[1] != starts[1] {
			t.Errorf("row %d columns start at %v, want %v:\n%q", i, got, starts, row)
		}
	}
}

func TestPickerFiltersWhileTyping(t *testing.T) {
	d := pickerDriver(t, 100, 30, options{})
	total := len(d.model().picker.matches)

	d.press("dep")
	p := d.model().picker
	if len(p.matches) == 0 || len(p.matches) >= total || p.matches[0].QualifiedName() != "deployments.apps" {
		t.Fatalf("matches = %v", p.matches)
	}
	if p.filter.Value() != "dep" || p.cursor != 0 {
		t.Errorf("filter = %q cursor = %d", p.filter.Value(), p.cursor)
	}
	if !strings.Contains(d.screen(), "/ dep") {
		t.Errorf("the filter is not shown:\n%s", d.screen())
	}

	d.press("<bs><bs><bs>")
	if got := len(d.model().picker.matches); got != total {
		t.Errorf("matches after clearing = %d, want %d", got, total)
	}

	d.press("zzz")
	if got := d.screen(); !strings.Contains(got, "no match") {
		t.Errorf("screen = %s", got)
	}
	d.press("<enter>") // nothing to open
	if d.cmd != nil || d.model().state != statePicker {
		t.Error("enter on an empty list must do nothing")
	}
}

func TestPickerSelectionMovesAndIsClamped(t *testing.T) {
	d := pickerDriver(t, 100, 30, options{})
	d.press("<down><down><down>")
	if got := d.model().picker.cursor; got != 3 {
		t.Fatalf("cursor = %d", got)
	}
	d.press("<up><up><up><up><up>")
	if got := d.model().picker.cursor; got != 0 {
		t.Fatalf("cursor = %d", got)
	}
	d.press("<pgdn>")
	if got := d.model().picker.cursor; got <= 1 {
		t.Errorf("page down moved to %d", got)
	}
}

func TestPickerEnterOpensTheTree(t *testing.T) {
	d := pickerDriver(t, 100, 30, options{})
	d.press("deploy<enter>")
	if !d.model().opening {
		t.Fatal("a document should be loading")
	}
	d.run()
	m := d.model()
	if m.state != stateTree || m.tv.req.entry.QualifiedName() != "deployments.apps" || m.tv.req.fromArgs {
		t.Fatalf("state = %v entry = %+v", m.state, m.tv.req.entry)
	}
}

func TestPickerFailedOpenStaysOnThePicker(t *testing.T) {
	d := pickerDriver(t, 100, 30, options{})
	d.press("jobs<enter>") // batch/v1 has no recorded document
	d.run()
	m := d.model()
	if m.state != statePicker || m.err != nil || d.quit {
		t.Fatalf("state = %v err = %v", m.state, m.err)
	}
	if !strings.Contains(d.screen(), "no recorded OpenAPI document") {
		t.Errorf("the reason is not shown:\n%s", d.screen())
	}
	if m.picker.filter.Value() != "jobs" {
		t.Errorf("filter = %q", m.picker.filter.Value())
	}
	d.press("<bs>") // editing the filter clears the message
	if d.model().notice != "" {
		t.Error("the notice should go away")
	}
}

func TestPickerEscapeQuits(t *testing.T) {
	d := pickerDriver(t, 100, 30, options{})
	d.press("<esc>")
	d.run()
	if !d.quit || d.model().ctx.Err() == nil {
		t.Error("esc should quit and cancel")
	}
}

func TestPickerAtAllSizes(t *testing.T) {
	for _, s := range []struct{ w, h int }{{60, 10}, {80, 24}, {100, 30}, {200, 50}} {
		d := pickerDriver(t, s.w, s.h, options{})
		checkFits(t, d, s.w, s.h)

		// Walk to the end: the selected row must stay on screen.
		for range 400 {
			d.press("<down>")
		}
		m := d.model()
		last := m.picker.matches[len(m.picker.matches)-1]
		if m.picker.cursor != len(m.picker.matches)-1 || !strings.Contains(d.screen(), last.Name) {
			t.Errorf("%dx%d: the last row %q is not visible:\n%s", s.w, s.h, last.Name, d.screen())
		}
		checkFits(t, d, s.w, s.h)
	}
}

func TestPickerResizeKeepsTheSelectionVisible(t *testing.T) {
	d := pickerDriver(t, 100, 30, options{})
	d.press("<pgdn><pgdn><pgdn>")
	sel := d.model().picker.matches[d.model().picker.cursor].Name
	for _, s := range []struct{ w, h int }{{60, 10}, {59, 10}, {60, 10}, {100, 30}} {
		d.send(sizeMsg(s.w, s.h))
		if s.w >= 60 && !strings.Contains(d.screen(), sel) {
			t.Errorf("%dx%d: %q not visible", s.w, s.h, sel)
		}
		if s.w < 60 && !strings.Contains(d.screen(), "too small") {
			t.Errorf("%dx%d: expected the too-small message", s.w, s.h)
		}
	}
}

func TestPickerInAsciiMode(t *testing.T) {
	d := pickerDriver(t, 60, 10, options{ascii: true})
	d.press("<down>")
	screen := d.screen()
	if !utf8.ValidString(screen) {
		t.Fatal("invalid UTF-8")
	}
	for i, r := range screen {
		if r >= 0x80 {
			t.Fatalf("non-ASCII character %q at %d in ASCII mode:\n%s", r, i, screen)
		}
	}
	if !strings.Contains(screen, "...") { // the 60-column row is truncated
		t.Errorf("expected the ASCII ellipsis:\n%s", screen)
	}
}

func TestPickerClickSelectsAnEntry(t *testing.T) {
	d := pickerDriver(t, 80, 24, options{})
	r := d.model().pickerRect()
	d.click(10, r.Y+4)
	if got := d.model().picker.cursor; got != 4 {
		t.Errorf("cursor = %d, want 4", got)
	}
	d.click(10, r.Y+4) // the selected entry: nothing more, enter opens it
	if m := d.model(); m.picker.cursor != 4 || m.state != statePicker || m.opening {
		t.Error("a click on the selected entry must not open it")
	}
	d.click(10, 1) // the filter line
	d.click(10, 0) // the header
	if got := d.model().picker.cursor; got != 4 {
		t.Errorf("cursor = %d after clicks outside the list", got)
	}

	d.press("rol")
	n := len(d.model().picker.matches)
	if n < 2 || n > r.H-2 {
		t.Fatalf("%d matches", n)
	}
	d.click(10, r.Y+n) // past the last match
	if got := d.model().picker.cursor; got != 0 {
		t.Errorf("cursor = %d after a click past the last match", got)
	}
	d.click(10, r.Y+n-1)
	if got := d.model().picker.cursor; got != n-1 {
		t.Errorf("cursor = %d, want the last match %d", got, n-1)
	}
	d.press("<enter>")
	if !d.model().opening {
		t.Fatal("enter should open the clicked entry")
	}
	d.click(10, r.Y)
	if got := d.model().picker.cursor; got != n-1 {
		t.Error("clicks are ignored while opening")
	}
}

func TestPickerClickOnAScrolledList(t *testing.T) {
	d := pickerDriver(t, 60, 10, options{})
	d.press("<pgdn><pgdn>")
	p := d.model().picker
	if p.top == 0 {
		t.Fatal("the list should be scrolled")
	}
	d.click(5, d.model().pickerRect().Y)
	if got := d.model().picker.cursor; got != p.top {
		t.Errorf("cursor = %d, want the first visible entry %d", got, p.top)
	}
}
