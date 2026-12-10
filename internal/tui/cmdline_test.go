package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ninlil/kubectl-curio/internal/schema"
)

func TestPaletteOpensAndFilters(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml"})
	for _, k := range []string{":", "<c-p>"} {
		d.press(k)
		if d.model().ed.overlay != editOverlayCommand {
			t.Fatalf("%s opens the palette", k)
		}
		d.press("<esc>")
		if d.model().ed.overlay != editOverlayNone {
			t.Errorf("esc with an empty line closes")
		}
	}
	d.press(":dup")
	c := d.model().ed.cmd
	if len(c.shown) == 0 || c.actions[c.shown[0]].name != "duplicate element" {
		t.Errorf("best match first: %v", c.shown)
	}
	d.press("<esc>")
	if m := d.model(); m.ed.overlay != editOverlayCommand || m.ed.cmd.input.Value() != "" {
		t.Error("esc clears the line first")
	}
	d.press("<down><c-n><c-p>")
	if d.model().ed.cmd.cur != 1 {
		t.Errorf("ctrl+p and ctrl+n move: %d", d.model().ed.cmd.cur)
	}
	d.press("<esc>")
}

// TEST-018: every key of the edit key map is listed by some action.
func TestPaletteListsEveryKey(t *testing.T) {
	k := newEditKeyMap(false)
	listed := map[string]bool{}
	for _, a := range editActions(k) {
		for _, key := range a.keys {
			listed[key] = true
		}
	}
	editOnly := map[string]bool{"enter commit": true, "esc revert": true, "tab next": true, "^s save": true}
	for _, group := range k.fullHelp() {
		for _, b := range group {
			h := b.Help()
			if !listed[h.Key] && !editOnly[h.Key+" "+h.Desc] {
				t.Errorf("key %q (%s) is in no palette action", h.Key, h.Desc)
			}
		}
	}
	named := map[editAct]bool{}
	for _, a := range editActions(k) {
		named[a.id] = true
	}
	for _, ak := range actKeys {
		if !named[ak.act] {
			t.Errorf("keyed action %d has no palette entry", ak.act)
		}
	}
	for a := actSaveAs; a <= actObjDown; a++ {
		if !named[a] {
			t.Errorf("action %d has no palette entry", a)
		}
	}
}

func TestPaletteRunsActions(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml", resource: "spec.replicas"})
	d.press(":step up<enter>")
	if !strings.Contains(yamlOf(d), "replicas: 2") || d.model().ed.overlay != editOverlayNone {
		t.Errorf("step up from the palette:\n%s", yamlOf(d))
	}
	d.press(":rename key<enter>")
	if !strings.Contains(d.screen(), "error: rename key is not available here") {
		t.Errorf("disabled action:\n%s", d.screen())
	}
	d.press(":next<enter>")
	if !strings.Contains(d.screen(), "the file has one object") {
		t.Errorf("object word in a one-object file:\n%s", d.screen())
	}
	d.press(":zzzz<enter>")
	if !strings.Contains(d.screen(), `error: unknown command "zzzz"; type to filter the list`) {
		t.Errorf("unknown word:\n%s", d.screen())
	}
	d.press(":q now<enter>")
	if !strings.Contains(d.screen(), "error: :q takes no argument") {
		t.Errorf("argument:\n%s", d.screen())
	}

	// insert default through the palette
	editGoTo(t, d, "spec.template.spec.dnsPolicy")
	if r := d.model().ed.s.Row(); r.Set {
		d.press("x")
		editGoTo(t, d, "spec.template.spec.dnsPolicy")
	}
	d.press(":default<enter>")
	if !strings.Contains(yamlOf(d), "dnsPolicy: ClusterFirst") {
		t.Errorf("insert default:\n%s", yamlOf(d))
	}
}

func TestPaletteSelectionWinsOverAnObjectJump(t *testing.T) {
	for _, file := range []string{"multi.yaml", "list-get.yaml"} {
		t.Run(file, func(t *testing.T) {
			d := editDriver(t, 100, 30, options{file: file})
			d.press(":o<enter>")
			d.run()
			d.press("<down><enter>:del")
			if currentIdentity(d) != "Service web" {
				t.Fatal("the Service was not selected")
			}
			for d.model().ed.cmd.actions[d.model().ed.cmd.shown[d.model().ed.cmd.cur]].name != "delete object" {
				before := d.model().ed.cmd.cur
				d.press("<down>")
				if d.model().ed.cmd.cur == before {
					t.Fatal("delete object is missing from the palette")
				}
			}
			d.press("<enter>")
			if d.model().ed.overlay != editOverlayConfirm || currentIdentity(d) != "Service web" {
				t.Fatalf("selection ran an object jump instead of delete:\n%s", d.screen())
			}
			d.wantStatus("Delete Service web?")
			d.press("<esc>")
			if d.model().ed.ws.Len() != 3 || currentIdentity(d) != "Service web" {
				t.Fatal("cancelling delete changed the objects or selection")
			}
			d.press(":delobj<enter>")
			d.wantStatus("Delete Service web?")
			d.press("y")
			d.wantObjects("Deployment web", "ConfigMap web-config")
		})
	}
}

func TestTypingAgainClearsExplicitPaletteSelection(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "multi.yaml"})
	d.press(":del<down><c-u>svc<enter>")
	if currentIdentity(d) != "Service web" || d.model().ed.overlay != editOverlayNone {
		t.Fatalf("new text did not restore object jumping:\n%s", d.screen())
	}
}

func TestPaletteClickWinsOverAnObjectJump(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "multi.yaml"})
	d.press(":svc<enter>:del")
	c := d.model().ed.cmd
	for row, i := range c.shown {
		if c.actions[i].name != "delete object" {
			continue
		}
		r := d.model().cmdRect()
		d.click(r.X+3, r.Y+2+row)
		d.press("<enter>")
		if d.model().ed.overlay != editOverlayConfirm || currentIdentity(d) != "Service web" {
			t.Fatalf("clicked action did not ask to delete the Service:\n%s", d.screen())
		}
		return
	}
	t.Fatal("delete object is missing from the palette")
}

func TestDirectCommands(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml", resource: "spec.replicas"})
	d.press(":q<enter>")
	d.run()
	if !d.quit {
		t.Fatal(":q on a clean file quits")
	}

	d = editDriver(t, 100, 30, options{file: "deployment-get.yaml", resource: "spec.replicas", print: true})
	d.press("+:q<enter>")
	if d.quit || d.model().ed.overlay != editOverlayConfirm {
		t.Fatal(":q asks when there are changes")
	}
	d.press("<esc>:w<enter>")
	d.run()
	if !strings.Contains(fileText(t, d), "replicas: 2") {
		t.Errorf(":w saves:\n%s", fileText(t, d))
	}
	d.press("+:q!<enter>")
	d.run()
	if !d.quit || d.model().Result() != "" || strings.Contains(fileText(t, d), "replicas: 3") {
		t.Errorf(":q! quits without saving or --print output: %q", d.model().Result())
	}

	d = editDriver(t, 100, 30, options{file: "deployment-get.yaml", resource: "spec.replicas"})
	d.press("+:wq<enter>")
	d.run()
	if !d.quit || !strings.Contains(fileText(t, d), "replicas: 2") {
		t.Errorf(":wq saves and quits: quit %v", d.quit)
	}
	d = editDriver(t, 100, 30, options{file: "deployment-get.yaml", resource: "spec.replicas"})
	d.press("+:x<enter>")
	d.run()
	if !d.quit {
		t.Error(":x saves and quits")
	}

	// :reload, clean and dirty
	d = editDriver(t, 100, 30, options{file: "deployment-get.yaml", resource: "spec.replicas"})
	d.press(":reload<enter>")
	d.run()
	if !strings.Contains(d.screen(), "reloaded") {
		t.Errorf("clean reload:\n%s", d.screen())
	}
	d.press("+:e!<enter>")
	if d.model().ed.overlay != editOverlayConfirm {
		t.Error("a dirty reload asks")
	}
}

func TestSaveAs(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml", resource: "spec.replicas"})
	dir := filepath.Dir(d.model().ed.ws.Path())
	target := filepath.Join(dir, "copy.yaml")
	d.press("+:w " + target + "<enter>")
	d.run()
	if got, err := os.ReadFile(target); err != nil || !strings.Contains(string(got), "replicas: 2") { //nolint:gosec // temp file
		t.Fatalf("save as: %v", err)
	}
	if m := d.model(); m.ed.ws.Path() != target || m.ed.ws.Dirty() || !strings.Contains(d.screen(), "saved "+target) {
		t.Errorf("the file is now %s", m.ed.ws.Path())
	}

	// an existing target asks first
	other := filepath.Join(dir, "deployment-get.yaml")
	d.press("+:w " + other + "<enter>")
	d.run()
	if m := d.model(); m.ed.overlay != editOverlayConfirm || !strings.Contains(d.screen(), "exists.") {
		t.Fatalf("overwrite question:\n%s", d.screen())
	}
	d.press("<esc>")
	if d.model().ed.ws.Path() != target {
		t.Error("cancel keeps the file")
	}
	d.press("<c-s>")
	d.run()
	if got, _ := os.ReadFile(target); !strings.Contains(string(got), "replicas: 3") { //nolint:gosec // temp file
		t.Error("ctrl+s after a cancelled save as writes the current file")
	}
	d.press(":w " + other + "<enter>")
	d.run()
	d.press("o")
	d.run()
	if d.model().ed.ws.Path() != other {
		t.Errorf("overwrite: %s", d.model().ed.ws.Path())
	}

	// save as from the list asks for the name
	d.press(":save as<enter>")
	if m := d.model(); m.ed.overlay != editOverlayCommand || !m.ed.cmd.saveAs || !strings.Contains(d.screen(), "save as: ") {
		t.Fatalf("save as prompt:\n%s", d.screen())
	}
	third := filepath.Join(dir, "third.yaml")
	d.press(third + "<enter>")
	d.run()
	if _, err := os.Stat(third); err != nil {
		t.Error(err)
	}
}

func TestReloadNewFileFromThePalette(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new.yaml")
	d := newDriver(t, 100, 30, options{newFile: path, resource: "cm", order: schema.OrderFile})
	d.start()
	d.press(":reload<enter>")
	d.run()
	if !strings.Contains(d.screen(), "does not exist yet") {
		t.Errorf("screen:\n%s", d.screen())
	}
	if err := os.WriteFile(path, []byte("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	d.press(":reload<enter>")
	d.run()
	if d.model().ed.ws.New() {
		t.Error("loaded")
	}
}
