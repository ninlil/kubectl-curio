package tui

import (
	"strings"
	"testing"
)

// hiddenCount is the number of hidden fields of the object on the screen.
func hiddenCount(d *driver) int { return d.model().ed.s.HiddenCount() }

// TEST-E5-011
func TestCleanRemovesTheHiddenRowsAndUndoRestores(t *testing.T) {
	d := editDriver(t, 100, 30, options{stdin: "deployment-get.yaml"})
	before := hiddenCount(d)
	if before == 0 || !strings.Contains(d.screen(), "hidden") {
		t.Fatalf("the object has no hidden fields: %d", before)
	}
	d.press(":clean<enter>")
	if got := hiddenCount(d); got != 0 {
		t.Errorf("%d hidden fields left after :clean", got)
	}
	if !strings.Contains(d.screen(), "cleaned: removed") || strings.Contains(d.screen(), "hidden") && strings.Contains(lines(d)[0], "hidden") {
		t.Errorf("the notice or the hidden counter:\n%s", d.screen())
	}
	if !d.model().ed.ws.Dirty() {
		t.Error("the clean left the file unchanged")
	}
	d.press("u")
	if got := hiddenCount(d); got != before {
		t.Errorf("u restored %d hidden fields, want %d", got, before)
	}
	d.press(":clean<enter>:clean<enter>")
	d.wantStatus("nothing to clean")
}

func TestCleanAllAsksAndCleansEveryObject(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "list-get.yaml"})
	d.run()
	d.press(":cleanall<enter>")
	s := d.screen()
	if d.model().ed.overlay != editOverlayConfirm || !strings.Contains(s, "Clean 3 objects (") || !strings.Contains(s, "y clean") {
		t.Fatalf("no confirmation:\n%s", s)
	}
	d.press("<esc>")
	if d.model().ed.ws.Dirty() {
		t.Error("esc cleaned")
	}
	d.press(":cleanall<enter>y")
	if d.model().ed.overlay != editOverlayNone || !strings.Contains(d.screen(), "cleaned 3 objects, removed ") {
		t.Errorf("after y:\n%s", d.screen())
	}
	for _, o := range objectsOf(d) {
		if n := o.Session().HiddenCount(); n != 0 {
			t.Errorf("%s still has %d hidden fields", o.Identity(), n)
		}
	}
	d.press(":cleanall<enter>")
	d.wantStatus("nothing to clean")
	// undo walks back over the objects one step each
	for range 3 {
		d.press("u")
	}
	for _, o := range objectsOf(d) {
		if o.Session().HiddenCount() == 0 {
			t.Errorf("%s is still clean after undo", o.Identity())
		}
	}
}

func TestCleanAllWithOneObjectDoesNotAsk(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml"})
	d.press(":cleanall<enter>")
	if d.model().ed.overlay == editOverlayConfirm || hiddenCount(d) != 0 {
		t.Errorf("a single object is cleaned at once:\n%s", d.screen())
	}
}

func TestRevertPutsTheRowBack(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml"})
	editGoTo(t, d, "spec.replicas")
	d.press("+")
	if !strings.Contains(markerCells(d, rowLine(t, d, "spec.replicas")), d.model().glyphs.Modified) {
		t.Fatalf("the changed row has no marker:\n%s", d.screen())
	}
	d.press("r")
	if strings.Contains(markerCells(d, rowLine(t, d, "spec.replicas")), d.model().glyphs.Modified) || d.model().ed.ws.Dirty() {
		t.Errorf("r did not revert:\n%s", d.screen())
	}
	d.press("r")
	d.wantStatus("nothing to revert")
	d.press("u")
	if !d.model().ed.ws.Dirty() {
		t.Error("u does not undo the revert")
	}
	d.press(":revert<enter>")
	if d.model().ed.ws.Dirty() {
		t.Error(":revert did not revert")
	}
}

func TestCleanAndRevertKeysAreTextInEditMode(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml"})
	editGoTo(t, d, "metadata.name")
	d.press("<enter>")
	d.press("<c-u>rD")
	if got := d.model().ed.input.Value(); got != "rD" {
		t.Errorf("r and D are text in edit mode: %q", got)
	}
	d.press("<esc>")
	if d.model().ed.overlay != editOverlayNone || d.model().ed.ws.Dirty() {
		t.Error("keys in edit mode changed the file")
	}
}

func TestPaletteListsDiffCleanAndRevert(t *testing.T) {
	d := editDriver(t, 120, 40, options{file: "deployment-get.yaml"})
	for filter, want := range map[string][]string{
		"diff":    {"diff", ":diff", "D"},
		"revert":  {"revert field", ":revert", "r"},
		"clean":   {"clean for apply", ":clean", "clean all objects", ":cleanall"},
		"decoded": {"decoded values", ":decode"},
	} {
		d.press(":" + filter)
		s := d.screen()
		for _, w := range want {
			if !strings.Contains(s, w) {
				t.Errorf("the palette filtered by %q lacks %q:\n%s", filter, w, s)
			}
		}
		d.press("<esc>")
		if d.model().ed.overlay != editOverlayNone {
			d.press("<esc>")
		}
	}
	var descs []string
	for _, col := range d.model().editKeys.fullHelp() {
		for _, b := range col {
			descs = append(descs, b.Help().Key+" "+b.Help().Desc)
		}
	}
	all := strings.Join(descs, "\n")
	for _, want := range []string{"r revert the field", "D diff against the file"} {
		if !strings.Contains(all, want) {
			t.Errorf("the help lacks %q", want)
		}
	}
}

func TestCleanConfirmAtTheSmallestSize(t *testing.T) {
	d := editDriver(t, 60, 10, options{file: "list-get.yaml"})
	d.run()
	d.press(":cleanall<enter>")
	if d.model().ed.overlay != editOverlayConfirm {
		t.Fatalf("no confirmation at 60x10:\n%s", d.screen())
	}
	box := d.model().confirmBox()
	if box.X < 0 || box.Y < 0 || box.X+box.W > 60 || box.Y+box.H > 10 {
		t.Errorf("the confirmation leaves the screen: %+v", box)
	}
	if !strings.Contains(d.screen(), "y clean") || !strings.Contains(d.screen(), "esc cancel") {
		t.Errorf("the answers are cut:\n%s", d.screen())
	}
}
