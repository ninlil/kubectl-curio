package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// manyConfigMaps writes a file of n ConfigMaps that each have a field a clean removes.
func manyConfigMaps(t *testing.T, n int) string {
	t.Helper()
	docs := make([]string, n)
	for i := range docs {
		docs[i] = fmt.Sprintf("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: cm%d\n  uid: %d\ndata:\n  k: v\n", i, i)
	}
	path := filepath.Join(t.TempDir(), "many.yaml")
	if err := os.WriteFile(path, []byte(strings.Join(docs, "---\n")), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// TEST-E5-018: the clean confirmation at every size, with one and many objects.
func TestCleanConfirmationAtEverySize(t *testing.T) {
	for _, n := range []int{2, 50} {
		path := manyConfigMaps(t, n)
		for _, sz := range sizes {
			for _, o := range []options{{}, {ascii: true}, {noColor: true}} {
				o.file = path
				d := editDriver(t, sz.w, sz.h, o)
				d.run()
				d.press(":cleanall<enter>")
				if d.model().ed.overlay != editOverlayConfirm {
					t.Fatalf("%d objects %s: no confirmation:\n%s", n, sz.name, d.screen())
				}
				box := d.model().confirmBox()
				if box.X < 0 || box.Y < 1 || box.X+box.W > sz.w || box.Y+box.H > sz.h {
					t.Errorf("%d objects %s: the box %+v leaves the screen", n, sz.name, box)
				}
				s := d.screen()
				want := fmt.Sprintf("Clean %d objects (%d fields)?", n, n)
				if sz.w >= 100 && !strings.Contains(s, want) {
					t.Errorf("%d objects %s: the confirmation lacks %q:\n%s", n, sz.name, want, s)
				}
				if !strings.Contains(s, "y clean") || !strings.Contains(s, "esc cancel") {
					t.Errorf("%d objects %s: the answers are cut:\n%s", n, sz.name, s)
				}
			}
		}
	}
}

func TestDecodedRowsAtEverySize(t *testing.T) {
	for _, sz := range sizes {
		for _, o := range []options{{}, {ascii: true}, {noColor: true}} {
			d := secretDriver(t, sz.w, sz.h, o)
			d.press(":decode<enter>")
			if !d.model().ed.s.Decode() {
				t.Fatalf("%s: the decoded view is off", sz.name)
			}
			for i, l := range d.lines() {
				if w := len([]rune(l)); w > sz.w+2 {
					t.Errorf("%s: line %d is %d wide: %q", sz.name, i, w, l)
				}
			}
			arrow := "→"
			if o.ascii {
				arrow = "->"
			}
			if sz.w >= 100 && sz.h >= 30 && !strings.Contains(d.screen(), arrow+` "hello"`) {
				t.Errorf("%s ascii=%v: no decoded text:\n%s", sz.name, o.ascii, d.screen())
			}
		}
	}
}

func TestHelpListsTheE5Keys(t *testing.T) {
	d := editDriver(t, 120, 60, options{file: "deployment-get.yaml"})
	d.press("?")
	s := d.screen()
	d.press("<pgdn><pgdn><pgdn>") // the help scrolls
	s += d.screen()
	for _, want := range []string{"diff against the file", "revert the field"} {
		if !strings.Contains(s, want) {
			t.Errorf("the editor help lacks %q:\n%s", want, s)
		}
	}
}
