package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ninlil/kubectl-curio/internal/clip"
	"github.com/ninlil/kubectl-curio/internal/schema"
	"github.com/ninlil/kubectl-curio/internal/term"
)

// tempCopy copies a file of testdata/edit into a temporary directory, so a
// test can save it.
func tempCopy(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(testdata, "edit", name)) //nolint:gosec // test fixture path
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o600); err != nil { //nolint:gosec // temporary test file
		t.Fatal(err)
	}
	return path
}

// editDriver opens a file of testdata/edit (or a path) in the editor and
// starts it.
func editDriver(t *testing.T, w, h int, o options) *driver {
	t.Helper()
	if o.file != "" && !strings.Contains(o.file, "/") {
		o.file = tempCopy(t, o.file)
	}
	if o.order == schema.OrderConventional {
		o.order = schema.OrderFile // the editor's default, as main sets it
	}
	d := newDriver(t, w, h, o)
	d.start()
	if m := d.model(); m.state != stateEdit {
		t.Fatalf("state = %v err = %v, want the editor", m.state, m.err)
	}
	return d
}

// editPath is the dotted path of the selected editor row.
func editPath(d *driver) string { return d.model().ed.s.Row().Path.String() }

func (d *driver) wantEditCursor(path string) {
	d.t.Helper()
	if got := editPath(d); got != path {
		d.t.Errorf("cursor on %q, want %q", got, path)
	}
}

// fileText is the content of the edited file on disk.
func fileText(t *testing.T, d *driver) string {
	t.Helper()
	data, err := os.ReadFile(d.model().ed.ws.Path())
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestEditorLoadsTheSchemaWithoutDiscovery(t *testing.T) {
	d := newDriver(t, 100, 30, options{file: tempCopy(t, "deployment-get.yaml"), order: schema.OrderFile})
	if d.model().state != stateLoading || !strings.Contains(d.screen(), "loading") {
		t.Fatalf("state = %v", d.model().state)
	}
	d.start()
	m := d.model()
	if m.state != stateEdit || m.catalog != nil {
		t.Fatalf("state = %v catalog = %v, want the editor without discovery", m.state, m.catalog)
	}
	if _, ok := m.docs["apps/v1"]; !ok {
		t.Error("the document should be cached for a reload")
	}
	if m.ed.s.Order() != schema.OrderFile {
		t.Errorf("order = %v", m.ed.s.Order())
	}
}

func TestEditorOpensAtTheFieldPath(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml", resource: "spec.template.spec.containers.image"})
	d.wantEditCursor("spec.template.spec.containers.[0].image")
}

func TestEditorErrorsEndTheProgram(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	tests := []struct {
		name string
		o    options
		want string
	}{
		{"unserved group", options{file: write("a.yaml", "apiVersion: nope.io/v1\nkind: Thing\n")}, `no recorded OpenAPI document for "nope.io/v1"`},
		{"unknown kind", options{file: write("b.yaml", "apiVersion: apps/v1\nkind: Gadget\n")}, "b.yaml: the schema of apps/v1 has no kind Gadget"},
		{"bad path", options{file: write("c.yaml", "apiVersion: apps/v1\nkind: Deployment\n"), resource: "spec.replica"}, `field "replica" not found in spec`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := newDriver(t, 80, 24, tt.o)
			d.start()
			if m := d.model(); m.state != stateFailed || m.Err() == nil || !strings.Contains(m.Err().Error(), tt.want) || !d.quit {
				t.Errorf("state = %v err = %v quit = %v, want %q", m.state, m.Err(), d.quit, tt.want)
			}
		})
	}
}

func TestEditorGeometryHasAStatusLine(t *testing.T) {
	for _, s := range []struct{ w, h, bodyH int }{{120, 40, 37}, {80, 24, 21}, {60, 12, 10}, {60, 10, 8}} {
		d := editDriver(t, s.w, s.h, options{file: "deployment-get.yaml"})
		g := d.model().geometry()
		if g.statusH != 1 || g.bodyH != s.bodyH {
			t.Errorf("%dx%d: statusH %d bodyH %d, want 1 and %d", s.w, s.h, g.statusH, g.bodyH, s.bodyH)
		}
		if !inside(g.treeRect, s.w, s.h) || g.treeRect.Y+g.treeRect.H > s.h-1 {
			t.Errorf("%dx%d: tree rect %+v leaves no status line", s.w, s.h, g.treeRect)
		}
		if g.layout == term.Full && (g.detailRect == clip.Rect{} || g.treePane.H != g.bodyH) {
			t.Errorf("%dx%d: panes %+v %+v", s.w, s.h, g.detailRect, g.treePane)
		}
	}
}

func TestSaveWritesTheFile(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "indent4.yaml"})
	editGoTo(t, d, "spec.replicas")
	d.press("+")
	if !strings.Contains(lines(d)[0], "[+]") {
		t.Errorf("header lacks [+]: %q", lines(d)[0])
	}
	d.press("<c-s>")
	d.run()
	if got := fileText(t, d); !strings.Contains(got, "    replicas: 3") {
		t.Errorf("file:\n%s", got)
	}
	screen := d.screen()
	if strings.Contains(lines(d)[0], "[+]") || !strings.Contains(screen, "saved ") {
		t.Errorf("after saving:\n%s", screen)
	}
}

func TestSaveAsksAboutDisplayedOrder(t *testing.T) {
	for _, order := range []schema.Order{schema.OrderConventional, schema.OrderAlpha} {
		for _, choice := range []string{"f", "d", "<esc>"} {
			t.Run(order.String()+"/"+choice, func(t *testing.T) {
				fixture := "list-get.yaml"
				if order == schema.OrderAlpha {
					fixture = "multi.yaml"
				}
				d := newDriver(t, 100, 30, options{file: tempCopy(t, fixture), order: order})
				d.start()
				before := fileText(t, d)
				d.press("<c-s>")
				d.run()
				if d.model().ed.overlay != editOverlayConfirm || !strings.Contains(d.model().ed.confirm.text, "displayed order") {
					t.Fatalf("save did not ask about ordering:\n%s", d.screen())
				}
				for _, size := range []struct{ w, h int }{{60, 10}, {80, 24}, {140, 40}} {
					d.send(sizeMsg(size.w, size.h))
					checkFits(t, d, size.w, size.h)
				}
				d.press(choice)
				d.run()
				got := fileText(t, d)
				if choice != "d" {
					if got != before || d.model().ed.ws.Dirty() {
						t.Fatal("keeping file order or cancelling changed the file")
					}
					return
				}
				if got == before || d.model().ed.ws.Dirty() {
					t.Fatal("display ordering was not saved")
				}
				want := "apiVersion: v1\nkind: ConfigMap\nmetadata:\n"
				if order == schema.OrderAlpha {
					want = "apiVersion: v1\ndata:\n"
				}
				if text := d.model().ed.ws.Objects()[2].Session().YAML(); !strings.HasPrefix(text, want) {
					t.Errorf("wrong %s ordering:\n%s", order, text)
				}
				d.press("<c-r>")
				d.run()
				if fileText(t, d) != got || string(d.model().ed.ws.Bytes()) != got {
					t.Fatal("saved ordering did not survive reload")
				}
			})
		}
	}
}

func TestSaveDisplayOrderUsesEachObjectsMode(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "list-get.yaml"})
	objs := d.model().ed.ws.Objects()
	objs[0].Session().SetOrder(schema.OrderConventional)
	objs[2].Session().SetOrder(schema.OrderAlpha)
	sibling := objs[1].Session().YAML()
	d.press("<c-s>")
	d.run()
	d.press("d")
	d.run()
	if objs[1].Session().YAML() != sibling {
		t.Fatal("file-mode object was reordered")
	}
	if !strings.HasPrefix(objs[2].Session().YAML(), "apiVersion: v1\ndata:\n") {
		t.Fatal("alpha object was not saved in alpha order")
	}
	if text := objs[0].Session().YAML(); strings.Index(text, "name: web") > strings.Index(text, "annotations:") {
		t.Fatal("conventional object was not saved in conventional order")
	}
}

func TestSaveOrderChoicePreservesSaveAsOverwriteAndQuit(t *testing.T) {
	d := newDriver(t, 100, 30, options{file: tempCopy(t, "list-get.yaml"), order: schema.OrderConventional})
	d.start()
	target := filepath.Join(t.TempDir(), "copy.yaml")
	if err := os.WriteFile(target, []byte("existing\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	d.press(":w " + target + "<enter>")
	d.run()
	d.press("o")
	d.run()
	d.press("d")
	d.run()
	if d.model().ed.ws.Path() != target || d.model().ed.ws.Dirty() {
		t.Fatalf("save-as overwrite did not finish:\n%s", d.screen())
	}
	editGoTo(t, d, "spec.replicas")
	d.press("+qy")
	d.run()
	if d.quit || d.model().ed.overlay != editOverlayConfirm {
		t.Fatal("save and quit did not ask about ordering")
	}
	d.press("f")
	d.run()
	if !d.quit || !strings.Contains(fileText(t, d), "replicas: 3") {
		t.Fatal("ordering choice lost save-and-quit")
	}
}

func TestSaveDisplayOrderKeepsObjectsWithoutSchemas(t *testing.T) {
	d := newDriver(t, 100, 30, options{file: tempCopy(t, "multi-unserved.yaml"), order: schema.OrderConventional})
	d.start()
	unavailable := d.model().ed.ws.Objects()[1].Text()
	d.press("<c-s>")
	d.run()
	if !strings.Contains(d.model().ed.confirm.text, "save anyway?") {
		t.Fatal("ordering prompt replaced error confirmation")
	}
	d.press("y")
	d.run()
	d.press("d")
	d.run()
	d.press("<c-r>")
	d.run()
	if d.model().ed.ws.Objects()[1].Text() != unavailable {
		t.Fatal("save reordered an object without a schema")
	}
}

func TestQuitAsksWhenThereAreUnsavedChanges(t *testing.T) {
	t.Run("clean quits at once and prints", func(t *testing.T) {
		d := editDriver(t, 100, 30, options{file: "indent4.yaml", print: true})
		d.press("q")
		d.run()
		if !d.quit || d.model().Result() != fileText(t, d) {
			t.Errorf("quit %v result %q", d.quit, d.model().Result())
		}
	})
	t.Run("esc stays", func(t *testing.T) {
		d := editDriver(t, 100, 30, options{file: "indent4.yaml"})
		editGoTo(t, d, "spec.replicas")
		d.press("+q")
		if m := d.model(); m.ed.overlay != editOverlayConfirm || !strings.Contains(d.screen(), "has unsaved changes") {
			t.Fatalf("no question:\n%s", d.screen())
		}
		d.press("<esc>")
		d.run()
		if d.quit || d.model().ed.overlay != editOverlayNone {
			t.Error("esc should stay")
		}
	})
	t.Run("n quits without saving", func(t *testing.T) {
		d := editDriver(t, 100, 30, options{file: "indent4.yaml", print: true})
		editGoTo(t, d, "spec.replicas")
		d.press("+qn")
		d.run()
		if !d.quit || strings.Contains(fileText(t, d), "replicas: 3") {
			t.Error("n should quit without saving")
		}
		if !strings.Contains(d.model().Result(), "replicas: 3") {
			t.Errorf("--print prints the edited YAML after q: %q", d.model().Result())
		}
	})
	t.Run("ctrl+x is q", func(t *testing.T) {
		d := editDriver(t, 100, 30, options{file: "indent4.yaml", print: true})
		d.press("Y<c-x>")
		if d.model().ed.overlay != editOverlayNone || d.quit {
			t.Fatal("ctrl+x closes an overlay like q")
		}
		editGoTo(t, d, "spec.replicas")
		d.press("+<c-x>")
		if d.model().ed.overlay != editOverlayConfirm {
			t.Fatal("ctrl+x asks when there are unsaved changes")
		}
		d.press("n")
		d.run()
		if !d.quit || !strings.Contains(d.model().Result(), "replicas: 3") {
			t.Errorf("quit %v result %q", d.quit, d.model().Result())
		}
	})
	t.Run("y saves and quits", func(t *testing.T) {
		d := editDriver(t, 100, 30, options{file: "indent4.yaml"})
		editGoTo(t, d, "spec.replicas")
		d.press("+qy")
		d.run()
		if !d.quit || !strings.Contains(fileText(t, d), "replicas: 3") {
			t.Error("y should save and quit")
		}
	})
	t.Run("ctrl+c aborts without asking or printing", func(t *testing.T) {
		d := editDriver(t, 100, 30, options{file: "indent4.yaml", print: true})
		editGoTo(t, d, "spec.replicas")
		d.press("+<enter><c-c>")
		d.run()
		if !d.quit || d.model().Result() != "" || strings.Contains(fileText(t, d), "replicas: 3") {
			t.Errorf("ctrl+c: quit %v result %q", d.quit, d.model().Result())
		}
	})
}

func TestSaveWithErrorsAsksOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "w.yaml")
	if err := os.WriteFile(path, []byte("apiVersion: example.com/v1\nkind: Widget\nmetadata:\n  name: w\nspec:\n  retriesMissing: x\n  count: 20\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	d := editDriver(t, 100, 30, options{file: path})
	if !strings.Contains(lines(d)[0], d.model().glyphs.Error+"1") {
		t.Errorf("header lacks the error count: %q", lines(d)[0])
	}
	editGoTo(t, d, "metadata.name")
	d.press("<enter>x<enter><c-s>")
	d.run()
	if !strings.Contains(d.screen(), "1 error; save anyway?") {
		t.Fatalf("no question:\n%s", d.screen())
	}
	d.press("<esc>")
	d.run()
	if strings.Contains(fileText(t, d), "name: wx") {
		t.Fatal("esc must not save")
	}
	d.press("<c-s>")
	d.run()
	d.press("y")
	d.run()
	if !strings.Contains(fileText(t, d), "name: wx") {
		t.Error("y should save anyway")
	}
}

func TestChangedOnDisk(t *testing.T) {
	setup := func(t *testing.T) *driver {
		d := editDriver(t, 100, 30, options{file: "indent4.yaml"})
		editGoTo(t, d, "spec.replicas")
		d.press("+")
		if err := os.WriteFile(d.model().ed.ws.Path(), []byte("apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: other\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		d.press("<c-s>")
		d.run()
		if !strings.Contains(d.screen(), "changed on disk") {
			t.Fatalf("no question:\n%s", d.screen())
		}
		return d
	}
	t.Run("overwrite", func(t *testing.T) {
		d := setup(t)
		d.press("o")
		d.run()
		if !strings.Contains(fileText(t, d), "replicas: 3") {
			t.Error("o should overwrite")
		}
	})
	t.Run("reload", func(t *testing.T) {
		d := setup(t)
		d.press("r")
		d.run()
		if m := d.model(); m.ed.obj.Name() != "other" || m.ed.ws.Dirty() || !strings.Contains(d.screen(), "reloaded") {
			t.Errorf("r should reload: name %q", m.ed.obj.Name())
		}
	})
	t.Run("cancel", func(t *testing.T) {
		d := setup(t)
		d.press("<esc>")
		d.run()
		if !d.model().ed.ws.Dirty() || strings.Contains(fileText(t, d), "replicas") {
			t.Error("esc keeps the changes and the file")
		}
	})
}

func TestReloadAsksWhenDirty(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "indent4.yaml"})
	d.press("<c-r>")
	d.run()
	if d.model().ed.overlay != editOverlayNone || !strings.Contains(d.screen(), "reloaded") {
		t.Errorf("a clean reload needs no question:\n%s", d.screen())
	}
	editGoTo(t, d, "spec.replicas")
	d.press("+<c-r>")
	if d.model().ed.overlay != editOverlayConfirm {
		t.Fatal("no question")
	}
	d.press("y")
	d.run()
	if d.model().ed.ws.Dirty() || !strings.Contains(yamlOf(d), "replicas: 2") {
		t.Error("y should drop the changes")
	}
	d.wantEditCursor("spec.replicas")
}

func TestSavingJSONIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cm.json")
	if err := os.WriteFile(path, []byte(`{"apiVersion": "v1", "kind": "ConfigMap", "metadata": {"name": "x"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	d := editDriver(t, 100, 30, options{file: path})
	editGoTo(t, d, "metadata.name")
	d.press("<enter>y<enter><c-s>")
	d.run()
	if !strings.Contains(d.screen(), "error: saving JSON files is not supported yet; use --print") {
		t.Errorf("screen:\n%s", d.screen())
	}
}

// tempCopyFrom copies any file into a temporary directory.
func tempCopyFrom(t *testing.T, src string) string {
	t.Helper()
	data, err := os.ReadFile(src) //nolint:gosec // test fixture path
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), filepath.Base(src))
	if err := os.WriteFile(path, data, 0o600); err != nil { //nolint:gosec // temporary test file
		t.Fatal(err)
	}
	return path
}

// TEST-012: -f new.yaml deploy loads a skeleton through discovery.
func TestEditorStartsANewObject(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new.yaml")
	d := newDriver(t, 100, 30, options{newFile: path, resource: "deploy", order: schema.OrderFile})
	d.start()
	m := d.model()
	if m.state != stateEdit || !m.ed.ws.New() {
		t.Fatalf("state = %v err = %v", m.state, m.err)
	}
	d.wantEditCursor("metadata.name")
	if head := strings.SplitN(d.screen(), "\n", 2)[0]; !strings.Contains(head, "[new]") || strings.Contains(head, "[+]") {
		t.Errorf("header %q", head)
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("nothing is written before a save")
	}

	d = newDriver(t, 100, 30, options{newFile: path, resource: "deploy.spec.replicas"})
	d.start()
	d.wantEditCursor("spec.replicas")

	d = newDriver(t, 100, 30, options{newFile: path, resource: "nosuchthing"})
	d.start()
	if m := d.model(); m.state != stateFailed || m.err == nil || !strings.Contains(m.err.Error(), "nosuchthing") {
		t.Errorf("unknown resource: state %v err %v", m.state, m.err)
	}
}

func TestNewFileIsCreatedBySave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new.yaml")
	d := newDriver(t, 100, 30, options{newFile: path, resource: "cm", order: schema.OrderFile})
	d.start()
	d.press("<c-r>")
	d.run()
	if m := d.model(); m.ed.status != "reload: "+path+" does not exist yet" || !m.ed.ws.New() {
		t.Errorf("reload of a new file: %q", m.ed.status)
	}
	d.press("<enter>web<enter><c-s>")
	d.run()
	if got := fileText(t, d); got != "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: web\n" {
		t.Errorf("saved:\n%s", got)
	}
	if m := d.model(); m.ed.ws.New() || m.ed.ws.Dirty() {
		t.Error("the file exists after the save")
	}
	if st, _ := os.Stat(path); st.Mode().Perm() != 0o644 {
		t.Errorf("mode %v", st.Mode().Perm())
	}
}

func TestReloadOfANewFileThatExistsNow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new.yaml")
	d := newDriver(t, 100, 30, options{newFile: path, resource: "cm", order: schema.OrderFile})
	d.start()
	if err := os.WriteFile(path, []byte("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: theirs\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	d.press("<c-r>")
	d.run()
	if m := d.model(); m.ed.ws.New() || m.ed.obj.Name() != "theirs" || m.ed.statusErr {
		t.Errorf("reloaded: new %v name %q status %q", m.ed.ws.New(), m.ed.obj.Name(), m.ed.status)
	}
}

// TEST-024: with --relax a file with only curated problems saves without
// the errors question, and the help says that the rules are relaxed.
func TestRelaxSavesWithoutAsking(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cm.yaml")
	if err := os.WriteFile(path, []byte("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: Bad_Name\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	d := editDriver(t, 100, 30, options{file: path, relax: true, resource: "metadata.name"})
	if c := d.model().ed.s.Counts(); c.Errors != 0 || c.Relaxed != 1 {
		t.Fatalf("counts %+v", c)
	}
	d.press("?")
	if !strings.Contains(d.screen(), "Status: rules relaxed (--relax)") {
		t.Errorf("help:\n%s", d.screen())
	}
	d.press("<esc>")
	d.wantEditCursor("metadata.name")
	d.press("<enter><end>x<enter>")
	if m := d.model(); m.ed.editing || !strings.HasPrefix(m.ed.s.Notice(), "warning: ") {
		t.Errorf("a relaxed name commits with a notice: editing %v notice %q", m.ed.editing, m.ed.s.Notice())
	}
	d.press("<c-s>")
	d.run()
	if m := d.model(); m.ed.overlay != editOverlayNone || !strings.Contains(fileText(t, d), "name: Bad_Namex") {
		t.Errorf("overlay %v status %q", m.ed.overlay, m.ed.status)
	}

	d = editDriver(t, 100, 30, options{file: path})
	d.press("?")
	if strings.Contains(d.screen(), "Status:") {
		t.Error("no Status line without --relax")
	}
	if c := d.model().ed.s.Counts(); c.Errors != 1 {
		t.Errorf("without --relax: %+v", c)
	}
}
