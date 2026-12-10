package tui

import (
	"strings"
	"testing"

	"github.com/ninlil/kubectl-curio/internal/clip"
)

func TestCopyOverlayListsTheSectionsOfTheRow(t *testing.T) {
	d := treeDriver(t, 80, 24, options{resource: "deploy.spec.replicas"})
	d.press("y")
	if d.model().tv.overlay != overlayCopy {
		t.Fatal("y should open the copy overlay")
	}
	screen := d.screen()
	for _, want := range []string{"y p  field path", "d  description", "s  summary", "a  everything", "esc close"} {
		if !strings.Contains(screen, want) {
			t.Errorf("overlay lacks %q:\n%s", want, screen)
		}
	}
	for _, absent := range []string{"defining type", "extensions"} {
		if strings.Contains(screen, absent) {
			t.Errorf("replicas has no %s, it must not be offered:\n%s", absent, screen)
		}
	}
}

func TestCopyOverlayKeysCopyTheirSection(t *testing.T) {
	f := func(path string) []clip.Section {
		d := treeDriver(t, 80, 24, options{resource: "deploy." + path})
		row := d.model().tv.t.Selected()
		return clip.FieldSections(row.Field, row.Path)
	}
	want := map[string]clip.Section{}
	for _, s := range f("spec.template.spec.containers") {
		want[s.Key] = s
	}
	for _, k := range []string{"p", "d", "s", "t", "x", "a", "y"} {
		got := recordCopies(t)
		d := treeDriver(t, 80, 24, options{resource: "deploy.spec.template.spec.containers"})
		d.press("y" + k)
		w := want[k]
		if k == "y" {
			w = want["p"]
		}
		if len(*got) != 1 || (*got)[0].text != w.Text {
			t.Errorf("%s: copied %+v, want %q", k, *got, w.Text)
			continue
		}
		if d.model().tv.overlay != overlayNone {
			t.Errorf("%s: copying should close the overlay", k)
		}
		if h := lines(d)[0]; !strings.Contains(h, "copied "+w.Label) {
			t.Errorf("%s: header = %q", k, h)
		}
	}
}

func TestYYCopiesTheFieldPath(t *testing.T) {
	for _, tt := range []struct{ resource, want string }{
		{"deploy.spec.template", "spec.template"},
		{"deploy", "deployments.apps"},
		{"helmcharts.helm.cattle.io", "helmcharts.helm.cattle.io"},
	} {
		got := recordCopies(t)
		d := treeDriver(t, 100, 30, options{resource: tt.resource})
		d.press("yy")
		if len(*got) != 1 || (*got)[0].text != tt.want {
			t.Errorf("%s: copied %+v, want %q", tt.resource, *got, tt.want)
		}
		if h := lines(d)[0]; !strings.Contains(h, "copied field path") {
			t.Errorf("%s: header = %q", tt.resource, h)
		}
	}
}

func TestCopyOverlayEscAndOtherKeysCopyNothing(t *testing.T) {
	got := recordCopies(t)
	d := treeDriver(t, 80, 24, options{resource: "deploy.spec.replicas"})
	d.press("ytxjq") // no such sections, and keys of the tree
	if d.model().tv.overlay != overlayCopy || len(*got) != 0 || d.cmd != nil {
		t.Errorf("other keys must do nothing: overlay = %v copied = %+v", d.model().tv.overlay, *got)
	}
	d.wantCursor("spec.replicas")
	d.press("<esc>")
	if d.model().tv.overlay != overlayNone || len(*got) != 0 {
		t.Error("esc closes without copying")
	}
	if d.quit || d.model().state != stateTree {
		t.Error("esc must only close the overlay")
	}
}

func TestCopyOverlayFitsEveryLayout(t *testing.T) {
	for _, s := range []struct{ w, h int }{{60, 10}, {60, 13}, {80, 24}, {100, 30}} {
		d := treeDriver(t, s.w, s.h, options{resource: "deploy.spec.template.spec.containers"})
		d.press("y")
		checkFits(t, d, s.w, s.h)
		r := d.model().copyBox()
		if got := d.at(r.X, r.Y) + d.at(r.X+r.W-1, r.Y+r.H-1); got != "╔╝" {
			t.Errorf("%dx%d: corners %q at %+v:\n%s", s.w, s.h, got, r, d.screen())
		}
		screen := d.screen()
		for _, want := range []string{"field path", "everything", "esc close"} {
			if !strings.Contains(screen, want) {
				t.Errorf("%dx%d: overlay lacks %q:\n%s", s.w, s.h, want, screen)
			}
		}
	}
}

func TestClickOutsideTheCopyOverlayClosesIt(t *testing.T) {
	got := recordCopies(t)
	d := treeDriver(t, 60, 10, options{resource: "deploy"})
	d.press("y")
	r := d.model().copyBox()
	d.click(r.X+1, r.Y+1)
	if d.model().tv.overlay != overlayCopy {
		t.Error("a click inside keeps the overlay")
	}
	d.click(r.X-1, r.Y)
	if d.model().tv.overlay != overlayNone || len(*got) != 0 {
		t.Error("a click outside closes the overlay without copying")
	}
}
