package tui

import (
	"strings"
	"testing"
)

// editAt opens deployment-get.yaml with the cursor on path.
func editAt(t *testing.T, w, h int, path string) *driver {
	t.Helper()
	d := editDriver(t, w, h, options{file: "deployment-get.yaml"})
	editGoTo(t, d, path)
	return d
}

// TestTypeKeyHidesTheTypesOfTheEditorRows is TEST-TV-012 for the editor: T
// removes the datatype text of the rows, keeps counts, restores the exact
// screen and is not an edit.
func TestTypeKeyHidesTheTypesOfTheEditorRows(t *testing.T) {
	for _, sz := range sizes {
		d := editAt(t, sz.w, sz.h, "spec.template.spec.containers")
		before := d.m.View().Content
		version, dirty := d.model().ed.s.Version(), d.model().ed.s.Dirty()
		if !strings.Contains(d.screen(), "string") {
			t.Fatalf("%s: no datatype before:\n%s", sz.name, d.screen())
		}
		d.press("T")
		got := d.screen()
		for _, typ := range []string{"string", "integer", "ContainerPort", "Container"} {
			if strings.Contains(got, "  "+typ) || strings.Contains(got, ": "+typ) {
				t.Errorf("%s: %q still shown:\n%s", sz.name, typ, got)
			}
		}
		if !d.model().view.hideTypes {
			t.Errorf("%s: setting not stored", sz.name)
		}
		if s := d.model().ed.s; s.Version() != version || s.Dirty() != dirty {
			t.Errorf("%s: T changed the document state", sz.name)
		}
		d.press("T")
		if after := d.m.View().Content; after != before {
			t.Errorf("%s: T twice did not restore the screen", sz.name)
		}
	}
}

func TestTypeKeyKeepsCountsAndNotesInTheEditor(t *testing.T) {
	d := editAt(t, 120, 40, "spec.template.spec.containers")
	s := d.model().ed.s
	var counted bool
	for _, r := range s.Rows() {
		if r.Count > 0 {
			counted = true
		}
	}
	if !counted {
		t.Fatal("no populated list in the rows")
	}
	d.press("T")
	if !strings.Contains(d.screen(), "containers*: (1)") {
		t.Errorf("count lost:\n%s", d.screen())
	}
	if strings.Contains(d.screen(), "containers*:  ") {
		t.Errorf("trailing text left:\n%s", d.screen())
	}
}

// TestTypeKeyIsPartOfTheEditorKeys checks the key, its help and the palette
// entry run the same code (RUL-TV-003).
func TestTypeKeyIsPartOfTheEditorKeys(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml"})
	d.press("T")
	if got := d.model().editKeys.Types.Help().Desc; got != "show types" {
		t.Errorf("help after T = %q", got)
	}
	d.press("T")
	if got := d.model().editKeys.Types.Help().Desc; got != "hide types" {
		t.Errorf("help after TT = %q", got)
	}
	d.press(":type labels<enter>")
	if !d.model().view.hideTypes {
		t.Error("the palette entry did not hide the types")
	}
	// in edit mode T is text
	d.press("T")
	d.press("<down><enter>")
	if !d.model().ed.editing {
		t.Skip("the first row is not editable")
	}
	hidden := d.model().view.hideTypes
	d.press("T")
	if d.model().view.hideTypes != hidden {
		t.Error("T toggled in edit mode")
	}
}

// TestDragCopiesTheDisplayedRowsWithoutTypes is TEST-TV-013: the copied text
// is the displayed text, in both screens.
func TestDragCopiesTheDisplayedRowsWithoutTypes(t *testing.T) {
	got := recordCopies(t)
	d := treeDriver(t, 100, 30, options{resource: "deploy"})
	d.press("T")
	x1, y1 := rowCell(d, 1, 0)
	x2, y2 := rowCell(d, 2, 40)
	d.drag(x1, y1, x2, y2)
	if len(*got) != 1 || (*got)[0].text != "apiVersion\nkind" {
		t.Fatalf("browse copied %+v", *got)
	}

	*got = nil
	e := editDriver(t, 100, 30, options{file: "deployment-get.yaml"})
	e.press("T")
	g := e.model().geometry()
	x1, y1 = g.treeRect.X+markerWidth, g.treeRect.Y+1
	e.drag(x1, y1, x1+60, y1)
	if len(*got) != 1 {
		t.Fatalf("editor copied %+v", *got)
	}
	for _, typ := range []string{"  string", "  ObjectMeta", "  DeploymentSpec"} {
		if strings.Contains((*got)[0].text, typ) {
			t.Errorf("copied text has the type %q: %q", typ, (*got)[0].text)
		}
	}
}
