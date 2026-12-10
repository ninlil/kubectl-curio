package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const unsetPlaceholder = "(unset"

// missingSelectorFile writes a Deployment without spec.selector (a required field) and
// returns its path.
func missingSelectorFile(t *testing.T) string {
	t.Helper()
	text := "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: web\nspec:\n  replicas: 1\n  template:\n    spec:\n      containers:\n        - name: web\n          image: nginx\n"
	file := filepath.Join(t.TempDir(), "web.yaml")
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

// TestUnsetKeyHidesTheUnsetRows is TEST-TV-024 and the redraw proof of
// TEST-TV-025 for the key: z removes the rows the file has no key for at
// every size, and z again restores the exact screen.
func TestUnsetKeyHidesTheUnsetRows(t *testing.T) {
	for _, sz := range sizes {
		d := editDriver(t, sz.w, sz.h, options{file: missingSelectorFile(t)})
		before := d.m.View().Content
		if !strings.Contains(d.screen(), unsetPlaceholder) {
			t.Fatalf("%s: the fixture shows no unset field:\n%s", sz.name, d.screen())
		}
		version := d.model().ed.s.Version()
		d.press("z")
		if got := d.screen(); strings.Contains(got, unsetPlaceholder) {
			t.Errorf("%s: unset rows still shown:\n%s", sz.name, got)
		}
		if !d.model().view.hideUnset || !d.model().ed.s.HideUnset() {
			t.Errorf("%s: setting not stored", sz.name)
		}
		if got := d.model().editKeys.Unset.Help().Desc; got != "show unset" {
			t.Errorf("%s: help = %q", sz.name, got)
		}
		if s := d.model().ed.s; s.Version() != version || s.Dirty() {
			t.Errorf("%s: z changed the document", sz.name)
		}
		d.press("z")
		if after := d.m.View().Content; after != before {
			t.Errorf("%s: z twice did not restore the screen", sz.name)
		}
	}
}

// TestUnsetRowOfTheDialog is TEST-TV-025: the z row shows the state and the
// rows behind the dialog change at once.
func TestUnsetRowOfTheDialog(t *testing.T) {
	for _, sz := range sizes {
		d := editDriver(t, sz.w, sz.h, options{file: missingSelectorFile(t)})
		d.press("v")
		before := d.m.View().Content
		if box := strings.Join(rectText(d.lines(), d.model().viewRect()), "\n"); !strings.Contains(box, "Unset fields") || !strings.Contains(box, "shown") {
			t.Fatalf("%s: no unset row:\n%s", sz.name, box)
		}
		unset := strings.Count(d.screen(), unsetPlaceholder)
		d.press("z")
		if !viewIsOpen(d) {
			t.Errorf("%s: z closed the dialog", sz.name)
		}
		if got := strings.Count(d.screen(), unsetPlaceholder); got >= unset {
			t.Errorf("%s: unset rows %d -> %d behind the dialog", sz.name, unset, got)
		}
		if box := strings.Join(rectText(d.lines(), d.model().viewRect()), "\n"); !strings.Contains(box, "hidden") {
			t.Errorf("%s: the state is not hidden:\n%s", sz.name, box)
		}
		d.press("z")
		if got := d.m.View().Content; got != before {
			t.Errorf("%s: z twice did not restore the screen", sz.name)
		}
	}
}

func TestUnsetKeyOnlyActsInEditorBrowseMode(t *testing.T) {
	tree := treeDriver(t, 100, 30, options{resource: "deploy"})
	before := tree.m.View().Content
	tree.press("z.")
	if tree.m.View().Content != before {
		t.Error("z or . changed the browse screen")
	}

	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml"})
	editGoTo(t, d, "spec.paused")
	d.press("t")
	if got := yamlOf(d); !strings.Contains(got, "paused: true") {
		t.Errorf("t no longer sets true:\n%s", got)
	}
	d.press("<enter>")
	if !d.model().ed.editing {
		t.Skip("the row is not a text value")
	}
}

func TestUnsetKeyIsTextInInputs(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml"})
	editGoTo(t, d, "metadata.name")
	d.press("<enter>z")
	if d.model().view.hideUnset {
		t.Error("z toggled in edit mode")
	}
	d.press("<esc>/z")
	if d.model().view.hideUnset {
		t.Error("z toggled in the find prompt")
	}
	d.press("<esc>:z")
	if d.model().view.hideUnset {
		t.Error("z toggled in the command line")
	}
}

func TestUnsetPaletteEntryRunsTheKeyCode(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml"})
	d.press(":unset fields<enter>")
	if !d.model().view.hideUnset || strings.Contains(d.screen(), unsetPlaceholder) {
		t.Error("the palette entry did not hide the unset fields")
	}
	d.press(":view options<enter>")
	if !viewIsOpen(d) {
		t.Error("the palette entry did not open the dialog")
	}
}

// TestViewSettingsFollowTheUserAcrossObjects is TEST-TV-022 for the editor.
func TestViewSettingsFollowTheUserAcrossObjects(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "multi.yaml"})
	d.press("z")
	for _, move := range []string{"}", "}", "{", "{", ":n<enter>", ":p<enter>"} {
		d.press(move)
		if !d.model().ed.s.HideUnset() {
			t.Errorf("%s: %s shows unset fields", move, currentIdentity(d))
		}
	}
	d.press(":o<enter>")
	d.press("<down><enter>")
	if !d.model().ed.s.HideUnset() {
		t.Error("an object opened from the objects list shows unset fields")
	}
	d.press(":dupobj<enter>")
	if !d.model().ed.s.HideUnset() {
		t.Error("a duplicated object shows unset fields")
	}
	d.press("u")
	d.press("<c-r>")
	if d.model().ed.s.HideUnset() != true || !d.model().view.hideUnset {
		t.Error("reload dropped the setting")
	}
}

func TestViewSettingsSurviveTheResourcePicker(t *testing.T) {
	d := treeDriver(t, 100, 30, options{resource: "deploy"})
	d.press("T")
	d.press("<esc>")
	if d.model().state != statePicker {
		t.Fatalf("esc did not return to the picker (state %v)", d.model().state)
	}
	d.press("statefulsets<enter>")
	d.run()
	if m := d.model(); m.state != stateTree || !m.view.hideTypes {
		t.Errorf("state %v, hideTypes %v", m.state, m.view.hideTypes)
	}
}

// TestProblemJumpTurnsTheFilterOffEverywhere is the last part of
// TEST-TV-022: the dialog follows the session after a jump.
func TestProblemJumpTurnsTheFilterOffEverywhere(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: missingSelectorFile(t)})
	d.press("z")
	d.press("<f8>")
	if d.model().view.hideUnset || d.model().ed.s.HideUnset() {
		t.Fatalf("F8 left the filter on:\n%s", d.screen())
	}
	if got := editPath(d); got != "spec.selector" {
		t.Errorf("selected %q", got)
	}
	if !strings.Contains(d.screen(), "showing unset fields to navigate to problem") {
		t.Errorf("no notice:\n%s", d.screen())
	}
	d.press("v")
	if box := strings.Join(rectText(d.lines(), d.model().viewRect()), "\n"); !strings.Contains(box, "shown") {
		t.Errorf("the dialog does not say shown:\n%s", box)
	}

	// the problems list does the same
	d = editDriver(t, 100, 30, options{file: missingSelectorFile(t)})
	d.press("z!<enter>")
	if d.model().view.hideUnset || editPath(d) != "spec.selector" {
		t.Errorf("the problems list did not reveal: %q filter=%v", editPath(d), d.model().view.hideUnset)
	}
}

// TestUnsetFilterOnStdinAndNewFiles is TEST-TV-023.
func TestUnsetFilterOnStdinAndNewFiles(t *testing.T) {
	d := editDriver(t, 100, 30, options{stdin: "deployment-get.yaml"})
	d.press("z")
	if strings.Contains(d.screen(), unsetPlaceholder) {
		t.Error("unset rows shown for the piped object")
	}

	file := filepath.Join(t.TempDir(), "new.yaml")
	d = editDriver(t, 100, 30, options{newFile: file, resource: "deploy"})
	errs := d.model().ed.s.Counts().Errors
	d.press("z")
	if strings.Contains(d.screen(), unsetPlaceholder) {
		t.Errorf("unset rows shown for the skeleton:\n%s", d.screen())
	}
	if got := d.model().ed.s.Counts().Errors; got != errs {
		t.Errorf("errors %d -> %d: the counts depend on the setting", errs, got)
	}
}

// TestUnsetToggleKeepsScrollAndDetailsValid is TEST-TV-026.
func TestUnsetToggleKeepsScrollAndDetailsValid(t *testing.T) {
	for _, sz := range sizes {
		d := editDriver(t, sz.w, sz.h, options{file: "deployment-get.yaml"})
		d.press("G")
		d.press("<end>")
		before := d.model().ed.s.Row().Path.String()
		d.press("z")
		m := d.model()
		rows, cur := len(m.ed.s.Rows()), m.ed.s.Cursor()
		if cur < m.ed.top || cur >= m.ed.top+m.geometry().treeH || m.ed.top < 0 || m.ed.top > max(rows-1, 0) {
			t.Errorf("%s: cursor %d outside top %d + %d (rows %d)", sz.name, cur, m.ed.top, m.geometry().treeH, rows)
		}
		if m.geometry().detailW > 0 && !strings.Contains(m.ed.detail.src, m.ed.s.Row().Name) {
			t.Errorf("%s: the details show %q, not %s (was %s)", sz.name, m.ed.detail.src, m.ed.s.Row().Name, before)
		}
		d.send(sizeMsg(60, 10))
		d.send(sizeMsg(sz.w, sz.h))
		checkFits(t, d, sz.w, sz.h)
	}
}

// TestHelpListsTheViewKeys is TEST-TV-027: both help overlays list the view
// keys and explain them; the editor's help reaches them by scrolling at 60x10.
func TestHelpListsTheViewKeys(t *testing.T) {
	for _, sz := range sizes {
		if sz.h < 24 {
			continue
		}
		d := treeDriver(t, sz.w, sz.h, options{resource: "deploy"})
		d.press("?")
		got := d.screen()
		for _, want := range []string{"hide types", "view options", "View: T hides the type text"} {
			if !strings.Contains(got, want) {
				t.Errorf("browse help at %s lacks %q:\n%s", sz.name, want, got)
			}
		}
	}
	for _, sz := range sizes {
		d := editDriver(t, sz.w, sz.h, options{file: "deployment-get.yaml"})
		d.press("?")
		seen := d.screen()
		for range 80 {
			d.press("<down>")
			seen += d.screen()
		}
		for _, want := range []string{"hide types", "hide unset", "view options", "View settings (T, z, .)"} {
			if !strings.Contains(strings.Join(strings.Fields(seen), " "), want) {
				t.Errorf("editor help at %s never shows %q", sz.name, want)
			}
		}
		checkFits(t, d, sz.w, sz.h)
	}
}

// TestViewSettingsInOneEditorSession is TEST-TV-028: a retained find, a
// toggle, n, a problem jump to a hidden required field, an object switch and
// a save; the saved file has the edit and no trace of a view setting.
func TestViewSettingsInOneEditorSession(t *testing.T) {
	text := "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: web\nspec:\n  replicas: 1\n  template:\n    spec:\n      containers:\n        - name: web\n          image: nginx\n" +
		"---\napiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: cfg\ndata:\n  image: x\n"
	file := filepath.Join(t.TempDir(), "two.yaml")
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	d := editDriver(t, 100, 30, options{file: file})
	d.press("/image<enter>")
	all := d.model().ed.s.FindCount()
	d.press("z")
	if got := d.model().ed.s.FindCount(); got == 0 || got >= all {
		t.Errorf("matches %d shown, %d with unset hidden", all, got)
	}
	d.press("n")
	if r := d.model().ed.s.Row(); !r.Set {
		t.Errorf("n selected the unset row %s", r.Path)
	}
	d.press("<esc>")
	d.press("<f8>")
	if editPath(d) != "spec.selector" || d.model().ed.s.HideUnset() {
		t.Fatalf("F8 went to %q (filter %v)", editPath(d), d.model().ed.s.HideUnset())
	}
	editGoTo(t, d, "spec.replicas")
	d.press("+")
	if !d.model().ed.s.Dirty() {
		t.Fatalf("+ changed nothing on %q:\n%s", editPath(d), d.screen())
	}
	d.press("}")
	if currentIdentity(d) != "ConfigMap cfg" {
		t.Fatalf("on %q", currentIdentity(d))
	}
	d.press("T")
	d.press("<c-s>")
	d.run()
	d.press("y") // the file has an error (spec.selector): save anyway
	d.run()
	want := strings.Replace(text, "replicas: 1", "replicas: 2", 1)
	if got := fileText(t, d); got != want {
		t.Errorf("saved file:\n%s\nwant:\n%s", got, want)
	}
}
