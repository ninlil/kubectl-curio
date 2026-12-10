package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ninlil/kubectl-curio/internal/cluster"
	"github.com/ninlil/kubectl-curio/internal/crd"
)

// TEST-E5-015
func TestNewObjectFromTheBrowseScreen(t *testing.T) {
	d := treeDriver(t, 100, 30, options{resource: "deploy"})
	path := filepath.Join(t.TempDir(), "new.yaml")
	d.press("<c-n>")
	s := d.screen()
	if d.model().tv.overlay != overlayNewObject || !strings.Contains(s, "new object: Deployment") || !strings.Contains(s, "file: ") || !strings.Contains(s, "enter creates") {
		t.Fatalf("no prompt:\n%s", s)
	}
	d.press(path + "<enter>")
	m := d.model()
	if m.state != stateEdit || !m.ed.ws.New() || m.ed.obj.Kind() != "Deployment" {
		t.Fatalf("state %v err %v", m.state, m.err)
	}
	d.wantEditCursor("metadata.name")
	if _, err := os.Stat(path); err == nil {
		t.Error("nothing is written before a save")
	}

	d.press("<c-s>")
	d.run()
	d.press("y") // save anyway: the skeleton has errors
	d.run()
	want, err := os.ReadFile(filepath.Join(testdata, "edit", "skeleton-deployment.golden.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if got := fileText(t, d); got != string(want) {
		t.Errorf("saved:\n%s\nwant:\n%s", got, want)
	}
	d.press("q")
	d.run()
	if !d.quit {
		t.Errorf("q does not quit the editor after a new object:\n%s", d.screen())
	}
}

func TestNewObjectPromptRefusesBadPaths(t *testing.T) {
	dir := t.TempDir()
	exists := filepath.Join(dir, "there.yaml")
	if err := os.WriteFile(exists, []byte("x: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	tests := []struct{ name, input, want string }{
		{"empty", "", "enter a file name"},
		{"exists", exists, exists + " exists; open it with -f"},
		{"no directory", filepath.Join(dir, "no", "new.yaml"), "directory " + filepath.Join(dir, "no") + " does not exist"},
		{"a directory", dir, dir + " is a directory"},
		{"json", filepath.Join(dir, "new.json"), "JSON"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := treeDriver(t, 100, 30, options{resource: "deploy"})
			d.press("<c-n>" + tt.input + "<enter>")
			m := d.model()
			if m.state != stateTree || m.tv.overlay != overlayNewObject {
				t.Fatalf("the prompt closed: state %v overlay %v", m.state, m.tv.overlay)
			}
			if got := m.tv.newObj.err; !strings.Contains(got, tt.want) {
				t.Errorf("the error is %q, want %q", got, tt.want)
			}
			if !strings.Contains(d.screen(), "error: ") {
				t.Errorf("the screen shows no error:\n%s", d.screen())
			}
			if data, _ := os.ReadFile(exists); string(data) != "x: 1\n" { //nolint:gosec // temporary file
				t.Error("an existing file was touched")
			}
		})
	}
}

func TestNewObjectPromptKeysAreTextAndEscCloses(t *testing.T) {
	d := treeDriver(t, 100, 30, options{resource: "deploy"})
	d.press("<c-n>qj?")
	if d.quit || d.model().tv.newObj.input.Value() != "qj?" {
		t.Errorf("keys are not text: quit=%v value=%q", d.quit, d.model().tv.newObj.input.Value())
	}
	d.press("<esc>")
	if d.model().tv.overlay != overlayNone || d.model().state != stateTree {
		t.Error("esc does not return to the tree")
	}
	d.press("<c-n><c-c>")
	d.run()
	if !d.quit {
		t.Error("ctrl+c quits at once, also at the prompt")
	}
}

func TestNewObjectPromptIsModalForTheMouse(t *testing.T) {
	d := treeDriver(t, 100, 30, options{resource: "deploy"})
	d.press("<c-n>")
	r := d.model().newObjectRect()
	d.click(r.X+2, r.Y+2)
	d.click(0, 5)
	d.wheel(5, 5, wheelDown)
	if d.model().tv.overlay != overlayNewObject {
		t.Error("a click or the wheel closed the prompt")
	}
}

func TestNewObjectPromptAtEverySize(t *testing.T) {
	for _, sz := range sizes {
		for _, ascii := range []bool{false, true} {
			d := treeDriver(t, sz.w, sz.h, options{resource: "deploy", ascii: ascii})
			d.press("<c-n>")
			r := d.model().newObjectRect()
			if r.X < 0 || r.Y < 1 || r.X+r.W > sz.w || r.Y+r.H > sz.h {
				t.Errorf("%s: the box %+v leaves the screen", sz.name, r)
			}
			s := d.screen()
			for _, want := range []string{"new object: Deployment", "file: ", "esc cancels"} {
				if !strings.Contains(s, want) {
					t.Errorf("%s ascii=%v: the prompt lacks %q:\n%s", sz.name, ascii, want, s)
				}
			}
			d.press("<enter>")
			if !strings.Contains(d.screen(), "enter a file name") {
				t.Errorf("%s: no error line:\n%s", sz.name, d.screen())
			}
		}
	}
}

func TestNewObjectOfAKindFromASchemaFile(t *testing.T) {
	crds := parseCRDFile(t, "gadget-and-instance.yaml")
	src := crd.NewSource(cluster.NewFixture(testdata), crds)
	d := treeDriver(t, 100, 30, options{resource: "gadget", source: src, schemas: src})
	path := filepath.Join(t.TempDir(), "gadget.yaml")
	d.press("<c-n>" + path + "<enter>")
	d.run()
	m := d.model()
	if m.state != stateEdit || m.ed.obj.Kind() != "Gadget" || m.ed.obj.APIVersion() != "acme.example/v1" {
		t.Fatalf("state %v err %v", m.state, m.err)
	}
	d.wantEditCursor("metadata.name")
}

func parseCRDFile(t *testing.T, name string) []crd.CRD {
	t.Helper()
	crds, err := crd.Parse(strings.NewReader(readCRDText(t, name)))
	if err != nil {
		t.Fatal(err)
	}
	return crds
}

func TestNewObjectIsListedInTheBrowseHelp(t *testing.T) {
	d := treeDriver(t, 100, 40, options{resource: "deploy"})
	d.press("?")
	if !strings.Contains(d.screen(), "new object") {
		t.Errorf("the help does not list ctrl+n:\n%s", d.screen())
	}
}
