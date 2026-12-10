package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ninlil/kubectl-curio/internal/edit"
)

func objectsOf(d *driver) []*edit.Object { return d.model().ed.ws.Objects() }

func TestNormalizeAllObjects(t *testing.T) {
	multi := filepath.Join(t.TempDir(), "multi.yaml")
	if err := os.WriteFile(multi, []byte(`data:
  mode: production
metadata:
  namespace: shop
  name: first
kind: ConfigMap
apiVersion: v1
---
metadata:
  namespace: shop
  name: second
kind: ConfigMap
apiVersion: v1
data:
  mode: development
`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{multi, "list-get.yaml"} {
		t.Run(filepath.Base(file), func(t *testing.T) {
			d := editDriver(t, 100, 30, options{file: file})
			editGoTo(t, d, "metadata.name")
			cursor, current := editPath(d), d.model().ed.obj
			before := string(d.model().ed.ws.Bytes())
			d.press("<c-s-o>")
			if d.model().ed.overlay != editOverlayConfirm {
				t.Fatalf("normalizing all objects did not ask:\n%s", d.screen())
			}
			d.wantStatus("Normalize all")
			if string(d.model().ed.ws.Bytes()) != before {
				t.Fatal("objects changed before confirmation")
			}
			for _, size := range []struct{ w, h int }{{60, 10}, {80, 24}, {140, 40}} {
				d.send(sizeMsg(size.w, size.h))
				checkFits(t, d, size.w, size.h)
			}
			d.press("<esc>")
			if d.model().ed.overlay != editOverlayNone || d.model().ed.ws.Dirty() {
				t.Fatal("cancel changed the file")
			}
			d.press("<c-s-o>y")
			if d.model().ed.obj != current || editPath(d) != cursor {
				t.Fatal("normalizing all objects changed the selection")
			}
			for _, o := range objectsOf(d) {
				if !strings.HasPrefix(o.Session().YAML(), "apiVersion: "+o.APIVersion()+"\nkind: "+o.Kind()+"\nmetadata:\n") {
					t.Errorf("%s was not normalized:\n%s", o.Identity(), o.Text())
				}
			}
			normalized := string(d.model().ed.ws.Bytes())
			if normalized == before {
				t.Fatal("normalization did not change the file")
			}
			for range objectsOf(d) {
				d.press("u")
			}
			if string(d.model().ed.ws.Bytes()) != before || d.model().ed.ws.Dirty() {
				t.Fatal("per-object undo did not restore the original file")
			}
			for range objectsOf(d) {
				d.press("U")
			}
			if string(d.model().ed.ws.Bytes()) != normalized {
				t.Fatal("redo did not restore normalized ordering")
			}
			d.press("<c-s>")
			d.run()
			d.wantStatus("saved ")
			d.press("<c-r>")
			d.run()
			if string(d.model().ed.ws.Bytes()) != normalized {
				t.Fatal("normalized ordering was not saved")
			}
		})
	}
}

func TestNormalizeAllSkipsObjectsWithoutASchema(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "multi-unserved.yaml"})
	unavailable := objectsOf(d)[1].Text()
	d.press(":normalize all objects<enter>")
	if d.model().ed.overlay != editOverlayConfirm {
		t.Fatalf("palette action did not ask:\n%s", d.screen())
	}
	d.wantStatus("2 editable objects")
	if !strings.Contains(d.model().ed.confirm.text, "1 object without a usable schema will be skipped") {
		t.Fatalf("confirmation did not disclose skipped objects: %s", d.model().ed.confirm.text)
	}
	d.press("y")
	d.wantStatus("normalized 2 objects")
	if objectsOf(d)[1].Text() != unavailable {
		t.Fatal("an object without a schema changed")
	}
}

func TestNormalizeAllWithOneObjectDoesNotAsk(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml"})
	d.press("<c-s-o>")
	if d.model().ed.overlay != editOverlayNone || !d.model().ed.ws.Dirty() {
		t.Fatalf("one object should normalize directly:\n%s", d.screen())
	}
}

func TestNormalizeAllKeepsTheConfirmedScopeWhileSchemasLoad(t *testing.T) {
	d := newDriver(t, 100, 30, options{file: tempCopy(t, "list-get.yaml")})
	doc, err := LoadDocument(context.Background(), d.source, "apps/v1")
	if err != nil {
		t.Fatal(err)
	}
	d.send(editDocMsg{apiVersion: "apps/v1", doc: doc})
	pending := d.cmd
	before := objectsOf(d)[2].Text()
	d.press("<c-s-o>")
	d.wantStatus("1 editable object")
	if len(d.model().ed.pendingNormalize) != 1 {
		t.Fatal("unbound objects were included in the confirmation")
	}
	d.cmd = pending
	d.run()
	if !objectsOf(d)[2].Bound() {
		t.Fatal("background schema did not load")
	}
	d.press("y")
	d.wantStatus("normalized 1 object")
	if objectsOf(d)[2].Text() != before {
		t.Fatal("newly bound object was normalized without confirmation")
	}
}

// TEST-E4-008
func TestEditorBindsTheOtherObjectsInTheBackground(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "multi.yaml"})
	for i, o := range objectsOf(d) {
		if o.State() != edit.StateBound {
			t.Errorf("object %d (%s) is %v, want bound", i, o.Identity(), o.State())
		}
	}
	m := d.model()
	for _, av := range []string{"apps/v1", "v1"} {
		if _, ok := m.docs[av]; !ok {
			t.Errorf("the document of %s is cached", av)
		}
	}
	if m.ed.ws.Index() != 0 || m.ed.obj != objectsOf(d)[0] {
		t.Errorf("the first object is open: index %d", m.ed.ws.Index())
	}
}

func TestEditorMarksObjectsWithoutASchemaOnce(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "multi-unserved.yaml"})
	objs := objectsOf(d)
	if objs[0].State() != edit.StateBound || objs[2].State() != edit.StateBound {
		t.Errorf("states %v %v", objs[0].State(), objs[2].State())
	}
	if objs[1].State() != edit.StateInvalid || !strings.Contains(objs[1].Reason(), "schema for example.org/v9 could not be loaded") {
		t.Errorf("Gadget: state %v reason %q", objs[1].State(), objs[1].Reason())
	}
	if strings.Count(d.screen(), "example.org/v9 could not be loaded") != 1 {
		t.Errorf("the status line says it once:\n%s", d.screen())
	}
	if err := d.model().ed.ws.SetCurrent(1); err == nil {
		t.Error("an object without a schema cannot be opened")
	}
}

func TestEditorKeepsWorkingWhileSchemasLoad(t *testing.T) {
	d := newDriver(t, 100, 30, options{file: tempCopy(t, "multi.yaml"), order: 0})
	doc, err := LoadDocument(context.Background(), d.source, "apps/v1")
	if err != nil {
		t.Fatal(err)
	}
	d.send(editDocMsg{apiVersion: "apps/v1", doc: doc})
	if d.cmd == nil || d.model().state != stateEdit {
		t.Fatal("the screen opens and the other schemas load")
	}
	objs := objectsOf(d)
	if objs[1].State() != edit.StateUnbound || objs[2].State() != edit.StateUnbound {
		t.Fatalf("states %v %v before the loads", objs[1].State(), objs[2].State())
	}
	pending := d.cmd
	d.send(sizeMsg(60, 10))
	d.press("j")
	d.cmd = pending
	d.run()
	for i, o := range objectsOf(d) {
		if o.State() != edit.StateBound {
			t.Errorf("object %d is %v after the loads", i, o.State())
		}
	}
}

func currentIdentity(d *driver) string { return d.model().ed.obj.Identity() }

func (d *driver) wantStatus(want string) {
	d.t.Helper()
	if !strings.Contains(d.screen(), want) {
		d.t.Errorf("screen lacks %q:\n%s", want, d.screen())
	}
}

// TEST-E4-009
func TestSwitchingKeepsEachObjectsState(t *testing.T) {
	for _, file := range []string{"multi.yaml", "list-get.yaml"} {
		t.Run(file, func(t *testing.T) {
			d := editDriver(t, 100, 30, options{file: file})
			editGoTo(t, d, "spec.replicas")
			d.press("+")
			dep := d.model().ed.obj
			d.press("}")
			if currentIdentity(d) != "Service web" || d.model().ed.s.Dirty() {
				t.Fatalf("on %q, dirty %v", currentIdentity(d), d.model().ed.s.Dirty())
			}
			editGoTo(t, d, "spec.ports")
			d.press("o") // the order mode belongs to this object
			if d.model().ed.s.Order() == dep.Session().Order() {
				t.Error("the order mode is per object")
			}
			d.press("{")
			m := d.model()
			if m.ed.obj != dep || m.ed.s.Row().Path.String() != "spec.replicas" || !strings.Contains(yamlOf(d), "replicas: 3") {
				t.Errorf("back on %s at %s", m.ed.obj.Identity(), m.ed.s.Row().Path)
			}
			d.press("}")
			if m = d.model(); m.ed.s.Row().Path.String() != "spec.ports" || m.ed.s.Order() == dep.Session().Order() {
				t.Errorf("the Service keeps its cursor and order: %s", m.ed.s.Row().Path)
			}
			// both objects undo on their own
			svc := d.model().ed.obj
			editGoTo(t, d, "metadata.name")
			d.press("<enter><c-u>svc2<enter>")
			if !strings.Contains(yamlOf(d), "name: svc2") {
				t.Fatalf("rename failed:\n%s", yamlOf(d))
			}
			if !svc.Session().Undo() || strings.Contains(svc.Session().YAML(), "svc2") || !strings.Contains(dep.Session().YAML(), "replicas: 3") {
				t.Error("undo in one object leaves the other")
			}
			if !dep.Session().Undo() || strings.Contains(dep.Session().YAML(), "replicas: 3") {
				t.Error("the Deployment's edit is undone in the Deployment")
			}
		})
	}
}

func TestSwitchingNoticesAtTheEnds(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "multi.yaml"})
	d.press("{")
	d.wantStatus("first object")
	if currentIdentity(d) != "Deployment web" {
		t.Errorf("moved to %s", currentIdentity(d))
	}
	d.press("}}")
	if currentIdentity(d) != "ConfigMap web-config" {
		t.Errorf("on %s", currentIdentity(d))
	}
	d.press("}")
	d.wantStatus("last object")
	d.press(":p<enter>")
	if currentIdentity(d) != "Service web" {
		t.Errorf(":p went to %s", currentIdentity(d))
	}
	d.press(":next<enter>")
	if currentIdentity(d) != "ConfigMap web-config" {
		t.Errorf(":next went to %s", currentIdentity(d))
	}
	d.press(":n<enter>")
	d.wantStatus("last object")

	one := editDriver(t, 100, 30, options{file: "deployment-get.yaml"})
	for _, k := range []string{"}", "{", ":n<enter>", ":prev<enter>"} {
		one.press(k)
		one.wantStatus("the file has one object")
	}
}

func TestSwitchingSkipsObjectsThatCannotBeOpened(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "multi-unserved.yaml"})
	d.press("}")
	if currentIdentity(d) != "Deployment web" {
		t.Errorf("} skips the Gadget: on %s", currentIdentity(d))
	}
	d.press("{")
	if currentIdentity(d) != "ConfigMap first" {
		t.Errorf("{ skips the Gadget: on %s", currentIdentity(d))
	}
	// only objects that can be opened are jump targets; the objects list shows the others
	d.press(":Gadget<enter>")
	d.wantStatus(`unknown command "Gadget"`)
}

func TestSwitchingIsRefusedInEditMode(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "multi.yaml"})
	editGoTo(t, d, "spec.replicas")
	d.press("<enter>")
	m := d.model()
	if !m.ed.editing {
		t.Fatal("edit mode")
	}
	m.gotoObject(1)
	if m.ed.obj != objectsOf(d)[0] || !m.ed.statusErr || !strings.Contains(m.ed.status, "finish the edit") {
		t.Errorf("switch in edit mode: on %s, status %q", m.ed.obj.Identity(), m.ed.status)
	}
	// the keys are text there
	d.press("}")
	if currentIdentity(d) != "Deployment web" {
		t.Error("} is typed in edit mode")
	}
}

func TestJumpsByKindAndName(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "multi.yaml"})
	for command, want := range map[string]string{
		":svc<enter>":            "Service web",
		":web-config<enter>":     "ConfigMap web-config",
		":Deployment/web<enter>": "Deployment web",
		":configmap<enter>":      "ConfigMap web-config",
	} {
		d.press(command)
		if got := currentIdentity(d); got != want {
			t.Errorf("%s went to %s, want %s", command, got, want)
		}
	}
	d.press(":zzzzz<enter>")
	d.wantStatus(`unknown command "zzzzz"`)
	// a command word wins over a name
	d.press(":q<enter>")
	d.run()
	if !d.quit {
		t.Error(":q is quit, whatever the objects are called")
	}
}

func TestHeaderNamesTheObject(t *testing.T) {
	for _, size := range []struct{ w, h int }{{60, 10}, {80, 24}, {140, 30}} {
		d := editDriver(t, size.w, size.h, options{file: "multi.yaml"})
		d.press("}")
		head := lines(d)[0]
		if w := len([]rune(head)); w > size.w+0 && !strings.Contains(head, "…") {
			t.Errorf("%dx%d: header too wide: %q", size.w, size.h, head)
		}
		if size.w >= 140 && !strings.Contains(head, "2/3 Service web (v1)") {
			t.Errorf("%dx%d: header lacks the position: %q", size.w, size.h, head)
		}
		checkFits(t, d, size.w, size.h)
	}
	one := editDriver(t, 140, 30, options{file: "deployment-get.yaml"})
	if strings.Contains(lines(one)[0], "1/1") {
		t.Errorf("a file with one object has no position: %q", lines(one)[0])
	}
}

func TestSwitchingRestoresTheScrollPosition(t *testing.T) {
	d := editDriver(t, 60, 12, options{file: "multi.yaml"})
	editGoTo(t, d, "spec.template.spec.containers.image")
	top := d.model().ed.top
	if top == 0 {
		t.Fatal("the tree should have scrolled")
	}
	d.press("}")
	if d.model().ed.top != 0 {
		t.Errorf("the Service starts at the top: %d", d.model().ed.top)
	}
	d.press("{")
	if got := d.model().ed.top; got != top {
		t.Errorf("scroll position %d, want %d", got, top)
	}
}

func TestPrintWritesTheWholeFile(t *testing.T) {
	for _, file := range []string{"multi.yaml", "list-get.yaml"} {
		d := editDriver(t, 100, 30, options{file: file, print: true})
		editGoTo(t, d, "spec.replicas")
		d.press("+}")
		d.press("q")
		d.press("n") // quit without saving
		d.run()
		if !d.quit {
			t.Fatalf("%s: did not quit", file)
		}
		got := d.model().Result()
		if !strings.Contains(got, "replicas: 3") || !strings.Contains(got, "kind: Service") || !strings.Contains(got, "kind: ConfigMap") {
			t.Errorf("%s: the print lacks objects:\n%s", file, got)
		}
		if file == "list-get.yaml" && !strings.Contains(got, "kind: List") {
			t.Errorf("a List is printed as a List:\n%s", got)
		}
	}
}

func TestFileErrorsCountAllObjectsWhenSaving(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "multi-unserved.yaml"})
	editGoTo(t, d, "metadata.name")
	d.press("<enter><c-u>x<enter><c-s>")
	d.run()
	d.wantStatus("1 error: Gadget g1 cannot be opened; save anyway?")
}

// fiftyConfigMaps is a file of 50 ConfigMaps in documents.
func fiftyConfigMaps(t *testing.T) string {
	const n = 50
	t.Helper()
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "---\napiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: cm-%d\n  namespace: shop\n", i+1)
	}
	path := filepath.Join(t.TempDir(), "many.yaml")
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func openObjectsList(t *testing.T, d *driver) {
	t.Helper()
	d.press(":o<enter>")
	if d.model().ed.overlay != editOverlayObjects {
		t.Fatal("the objects list is not open")
	}
}

// TEST-E4-011
func TestObjectsOverlayShowsTheTable(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "multi-unserved.yaml"})
	editGoTo(t, d, "metadata.name")
	d.press("<enter><c-u>x<enter>")
	openObjectsList(t, d)
	screen := d.screen()
	for _, want := range []string{"state", "kind", "name", "namespace", "version", "ConfigMap", "Gadget", "Deployment", "schema for example.org/", "●"} {
		if !strings.Contains(screen, want) {
			t.Errorf("screen lacks %q:\n%s", want, screen)
		}
	}
	d.press("<down>")
	if !strings.Contains(d.screen(), "schema for example.org/v9 could not be loaded") {
		t.Errorf("the reason of the highlighted object is shown whole:\n%s", d.screen())
	}
}

func TestObjectsOverlayStates(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "multi-problems.yaml"})
	m := d.model()
	objs := m.ed.ws.Objects()
	m.ed.ws.Objects()[0].Session() // bound
	d.m = m
	openObjectsList(t, d)
	screen := d.screen()
	for _, want := range []string{"✗1", "not an object", "schema for example.org/"} {
		if !strings.Contains(screen, want) {
			t.Errorf("screen lacks %q:\n%s", want, screen)
		}
	}
	if len(objs) != 5 {
		t.Errorf("%d objects", len(objs))
	}
	d.press("<esc>")
	// a warning and an unbound object
	st, _ := d.model().objectState(objs[2])
	if st != "✗1" {
		t.Errorf("state of the ConfigMap with a bad name: %q", st)
	}
	fresh, err := edit.ParseWorkspace("x.yaml", []byte("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: a\n"))
	if err != nil {
		t.Fatal(err)
	}
	if st, _ := d.model().objectState(fresh.Objects()[0]); st != "?" {
		t.Errorf("an object without its schema yet is %q", st)
	}
}

func TestObjectsOverlayAtSizes(t *testing.T) {
	for _, file := range []string{"deployment-get.yaml", "multi.yaml", fiftyConfigMaps(t)} {
		for _, size := range []struct{ w, h int }{{60, 10}, {80, 24}, {140, 40}} {
			d := editDriver(t, size.w, size.h, options{file: file})
			openObjectsList(t, d)
			checkFits(t, d, size.w, size.h)
			screen := d.screen()
			if !strings.Contains(screen, "name") || !strings.Contains(screen, "kind") {
				t.Errorf("%s at %dx%d lacks the columns:\n%s", filepath.Base(file), size.w, size.h, screen)
			}
			for _, hint := range []string{"enter open", "esc clear/close", "up/down pgup/pgdn select", "ctrl+n new", "ctrl+d delete", "alt+up/down move"} {
				if !strings.Contains(screen, hint) {
					t.Errorf("%s at %dx%d hides shortcut %q:\n%s", filepath.Base(file), size.w, size.h, hint, screen)
				}
			}
			if size.w == 60 && (strings.Contains(screen, "version") || strings.Contains(screen, "namespace")) {
				t.Errorf("60 columns drop version and namespace:\n%s", screen)
			}
			if size.w >= 140 && !strings.Contains(screen, "version") {
				t.Errorf("a wide screen has all columns:\n%s", screen)
			}
			d.press("<esc>")
			if d.model().ed.overlay != editOverlayNone {
				t.Error("esc closes the list")
			}
		}
	}
}

func TestObjectsFooterDoesNotChangeFilteringOrMouseSelection(t *testing.T) {
	d := editDriver(t, 60, 10, options{file: "multi.yaml", ascii: true, noColor: true})
	openObjectsList(t, d)
	d.press("<down>")
	selected := d.model().highlighted()
	r := d.model().objectsRect()
	d.click(r.X+5, r.Y+r.H-2)
	if d.model().highlighted() != selected || d.model().ed.overlay != editOverlayObjects {
		t.Fatal("clicking a shortcut hint selected an object or closed the list")
	}
	d.press("?")
	if d.model().ed.objects.input.Value() != "?" || d.model().ed.overlay != editOverlayObjects {
		t.Fatal("? must remain filter text")
	}
	checkFits(t, d, 60, 10)
	for _, hint := range []string{"ctrl+n new", "ctrl+d delete", "alt+up/down move"} {
		d.wantStatus(hint)
	}
	d.press("<esc>")
	if d.model().ed.objects.input.Value() != "" || d.model().highlighted() != 0 {
		t.Fatal("esc did not clear the filter")
	}
	d.press("<enter>")
	if currentIdentity(d) != "Deployment web" || d.model().ed.overlay != editOverlayNone {
		t.Fatal("enter no longer opens the highlighted object")
	}
}

func TestObjectsOverlayDropsColumnsBeforeRows(t *testing.T) {
	d := editDriver(t, 80, 24, options{file: fiftyConfigMaps(t)})
	openObjectsList(t, d)
	screen := d.screen()
	if !strings.Contains(screen, "version") {
		t.Errorf("80 columns still have the version:\n%s", screen)
	}
	rows := strings.Count(screen, "shop")
	if want := d.model().objectsListH(); rows != want {
		t.Errorf("%d rows shown, want %d", rows, want)
	}
}

func TestObjectsOverlayFiltersAndOpens(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "multi.yaml"})
	openObjectsList(t, d)
	if m := d.model(); m.highlighted() != 0 {
		t.Errorf("the highlight starts on the current object: %d", m.highlighted())
	}
	d.press("web-c")
	if shown := d.model().ed.objects.shown; len(shown) != 1 || shown[0] != 2 {
		t.Errorf("filter web-c shows %v", shown)
	}
	d.press("<esc>") // clears the filter
	if d.model().ed.overlay != editOverlayObjects || len(d.model().ed.objects.shown) != 3 {
		t.Error("the first esc clears the filter")
	}
	d.press("svc")
	d.press("<enter>")
	if d.model().ed.overlay != editOverlayNone || currentIdentity(d) != "Service web" {
		t.Errorf("enter opens the highlighted object: on %s", currentIdentity(d))
	}
	openObjectsList(t, d)
	d.press("<down><enter>")
	if currentIdentity(d) != "ConfigMap web-config" {
		t.Errorf("down, enter: on %s", currentIdentity(d))
	}
	// the filter matches the namespace too
	n := editDriver(t, 100, 30, options{file: "list-get.yaml"})
	openObjectsList(t, n)
	n.press("shop/")
	if got := len(n.model().ed.objects.shown); got != 3 {
		t.Errorf("namespace filter shows %d", got)
	}
	n.press("zzz")
	if !strings.Contains(n.screen(), "no object matches") {
		t.Errorf("empty filter result:\n%s", n.screen())
	}
	n.press("<enter>")
	if n.model().ed.overlay != editOverlayNone {
		t.Error("enter on nothing closes the list")
	}
}

func TestObjectsOverlayEnterOnAnObjectWithoutASchema(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "multi-unserved.yaml"})
	openObjectsList(t, d)
	d.press("<down><enter>")
	if currentIdentity(d) != "ConfigMap first" {
		t.Errorf("the object stays: %s", currentIdentity(d))
	}
	d.wantStatus("Gadget g1 cannot be opened")
}

func TestObjectsOverlayResizesWhileOpen(t *testing.T) {
	d := editDriver(t, 140, 40, options{file: fiftyConfigMaps(t)})
	openObjectsList(t, d)
	d.press("<down><down>")
	for _, size := range []struct{ w, h int }{{60, 10}, {80, 24}, {140, 40}} {
		d.send(sizeMsg(size.w, size.h))
		checkFits(t, d, size.w, size.h)
		if d.model().ed.overlay != editOverlayObjects || d.model().highlighted() != 2 {
			t.Errorf("%dx%d: overlay %v highlight %d", size.w, size.h, d.model().ed.overlay, d.model().highlighted())
		}
	}
}

func TestObjectsOverlayMouse(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "multi.yaml"})
	openObjectsList(t, d)
	r := d.model().objectsRect()
	d.wheel(r.X+5, r.Y+3, wheelDown)
	if d.model().highlighted() != 1 {
		t.Errorf("the wheel moves one entry: %d", d.model().highlighted())
	}
	d.wheel(r.X+5, r.Y+3, wheelUp)
	d.click(r.X+5, r.Y+3+2) // the third row
	if d.model().highlighted() != 2 || d.model().ed.overlay != editOverlayObjects || currentIdentity(d) != "Deployment web" {
		t.Errorf("a click only highlights: %d", d.model().highlighted())
	}
	d.click(0, 0)
	if d.model().ed.overlay != editOverlayNone {
		t.Error("a click outside closes the list")
	}
}

func TestObjectsOverlayNoColorAndASCII(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "multi-problems.yaml", ascii: true, noColor: true})
	openObjectsList(t, d)
	screen := d.screen()
	for _, want := range []string{"x1", "not an object"} {
		if !strings.Contains(screen, want) {
			t.Errorf("screen lacks %q:\n%s", want, screen)
		}
	}
	for _, bad := range []string{"✗", "●", "…", "╔"} {
		if strings.Contains(screen, bad) {
			t.Errorf("ASCII screen has %q:\n%s", bad, screen)
		}
	}
}

func objectNames(d *driver) []string {
	var out []string
	for _, o := range objectsOf(d) {
		out = append(out, o.Identity())
	}
	return out
}

func (d *driver) wantObjects(want ...string) {
	d.t.Helper()
	if got := objectNames(d); strings.Join(got, ",") != strings.Join(want, ",") {
		d.t.Errorf("objects %v, want %v", got, want)
	}
}

// addConfigMap adds a ConfigMap after the highlighted object of the open
// list, picking the kind in the picker.
func addConfigMap(t *testing.T, d *driver) {
	t.Helper()
	d.press("<c-n>")
	d.run() // the resource list is read on first use
	if d.model().ed.overlay != editOverlayKind {
		t.Fatalf("the kind picker is not open:\n%s", d.screen())
	}
	d.press("configmaps<enter>")
	d.run()
}

// TEST-E4-012
func TestAddObjectFromTheListAndSave(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "multi.yaml"})
	openObjectsList(t, d)
	d.press("<down><down>")
	addConfigMap(t, d)
	if d.model().ed.overlay != editOverlayNone || currentIdentity(d) != "ConfigMap" || d.model().ed.ws.Index() != 3 {
		t.Fatalf("the new object is open: %q at %d", currentIdentity(d), d.model().ed.ws.Index())
	}
	d.wantEditCursor("metadata.name")
	if d.model().ed.editing {
		t.Error("edit mode is not started")
	}
	d.press("<enter>extra<enter><c-s>")
	d.run()
	d.wantObjects("Deployment web", "Service web", "ConfigMap web-config", "ConfigMap extra")
	want, err := os.ReadFile(testdata + "/edit/multi.added.golden.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if got := fileText(t, d); got != string(want) {
		t.Errorf("saved file differs from the golden:\n%s", got)
	}
}

func TestAddObjectIntoAList(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "list-get.yaml"})
	openObjectsList(t, d)
	addConfigMap(t, d)
	d.wantObjects("Deployment web", "ConfigMap", "Service web", "ConfigMap web-config")
	d.press("<enter>extra<enter><c-s>")
	d.run()
	text := fileText(t, d)
	if !strings.Contains(text, "kind: List") || strings.Count(text, "- apiVersion:") != 4 || strings.Contains(text, "\n---") {
		t.Errorf("the object is a List item:\n%s", text)
	}
}

func TestNewObjectCommandAndCancel(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "multi.yaml"})
	d.press(":newobj<enter>")
	d.run()
	if d.model().ed.overlay != editOverlayKind {
		t.Fatal("the kind picker is open")
	}
	d.press("deploy")
	if got := len(d.model().ed.kind.p.matches); got == 0 || got == len(d.model().ed.kind.p.all) {
		t.Errorf("the filter works: %d matches", got)
	}
	d.press("<esc><esc>")
	if d.model().ed.overlay != editOverlayNone || d.model().ed.ws.Len() != 3 {
		t.Error("esc clears the filter, then cancels")
	}
	d.wantStatus("") // no crash; the status line is free
	d.press(":newobj<enter>")
	d.press("zzzzzz<enter>")
	if d.model().ed.overlay != editOverlayKind || !strings.Contains(d.screen(), "no match") {
		t.Errorf("enter with no match keeps the picker:\n%s", d.screen())
	}
}

func TestDuplicateObjectCommand(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "multi.yaml"})
	d.press(":dupobj<enter>")
	d.wantObjects("Deployment web", "Deployment web-copy", "Service web", "ConfigMap web-config")
	if d.model().ed.ws.Index() != 1 || !strings.Contains(lines(d)[0], "2/4") || d.model().ed.obj.State() != edit.StateBound {
		t.Errorf("the copy is open: %d %q", d.model().ed.ws.Index(), lines(d)[0])
	}
	d.press("u")
	d.wantObjects("Deployment web", "Service web", "ConfigMap web-config")
	d.wantStatus("undid duplicate object")
}

func TestDeleteObjectAsksFirst(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "multi.yaml"})
	openObjectsList(t, d)
	d.press("<down><c-d>")
	if d.model().ed.overlay != editOverlayConfirm || !strings.Contains(d.screen(), "Delete Service web?") {
		t.Fatalf("a confirmation asks:\n%s", d.screen())
	}
	d.press("<esc>")
	if d.model().ed.overlay != editOverlayObjects || d.model().ed.ws.Len() != 3 || d.model().highlighted() != 1 {
		t.Errorf("esc keeps the object and the list: %v, %d objects, highlight %d", d.model().ed.overlay, d.model().ed.ws.Len(), d.model().highlighted())
	}
	d.press("<c-d>y")
	d.wantObjects("Deployment web", "ConfigMap web-config")
	if d.model().ed.overlay != editOverlayObjects || len(d.model().ed.objects.shown) != 2 || d.model().highlighted() != 1 {
		t.Errorf("the list stays open and consistent: %v %v", d.model().ed.overlay, d.model().ed.objects.shown)
	}
	d.press("<esc>u")
	d.wantObjects("Deployment web", "Service web", "ConfigMap web-config")
	d.wantStatus("undid delete object")
	d.press("U")
	d.wantObjects("Deployment web", "ConfigMap web-config")
	d.wantStatus("redid delete object")

	one := editDriver(t, 100, 30, options{file: "deployment-get.yaml"})
	one.press(":delobj<enter>")
	one.wantStatus("a file needs at least one object")
	openObjectsList(t, one)
	one.press("<c-d>")
	if !strings.Contains(one.screen(), "a file needs at least one object") || one.model().ed.overlay != editOverlayObjects {
		t.Errorf("the list says why:\n%s", one.screen())
	}
}

func TestDeleteTheCurrentObjectFromTheEditScreen(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "multi.yaml"})
	d.press(":delobj<enter>y")
	d.wantObjects("Service web", "ConfigMap web-config")
	if currentIdentity(d) != "Service web" || d.model().ed.overlay != editOverlayNone {
		t.Errorf("the next object is open: %s", currentIdentity(d))
	}
}

func TestMoveObjects(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "multi.yaml"})
	d.press(":objdown<enter>")
	d.wantObjects("Service web", "Deployment web", "ConfigMap web-config")
	if currentIdentity(d) != "Deployment web" || d.model().ed.ws.Index() != 1 {
		t.Errorf("the object stays open after it moved: %s at %d", currentIdentity(d), d.model().ed.ws.Index())
	}
	d.press(":objup<enter>:objup<enter>")
	d.wantStatus("already the first object")
	d.press("u")
	d.wantObjects("Service web", "Deployment web", "ConfigMap web-config")
	d.press("u")
	d.wantObjects("Deployment web", "Service web", "ConfigMap web-config")

	openObjectsList(t, d)
	d.press("<a-dn><a-dn>")
	d.wantObjects("Service web", "ConfigMap web-config", "Deployment web")
	if d.model().highlighted() != 2 {
		t.Errorf("the highlight follows: %d", d.model().highlighted())
	}
	d.press("<a-dn>")
	if !strings.Contains(d.screen(), "already the last object") {
		t.Errorf("the end is said in the list:\n%s", d.screen())
	}
	d.press("<a-up>")
	d.wantObjects("Service web", "Deployment web", "ConfigMap web-config")
}

func TestUndoFollowsFileTimeAcrossObjects(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "multi.yaml"})
	editGoTo(t, d, "spec.replicas")
	d.press("+") // an edit in the Deployment
	d.press("}")
	editGoTo(t, d, "metadata.name")
	d.press("<enter><c-u>svc2<enter>") // then one in the Service
	d.press("}")                       // the cursor is elsewhere
	d.press("u")
	if currentIdentity(d) != "Service web" || strings.Contains(objectsOf(d)[1].Text(), "svc2") {
		t.Errorf("the last change is undone first, in its object: on %s", currentIdentity(d))
	}
	d.wantEditCursor("metadata.name")
	d.press("u")
	if currentIdentity(d) != "Deployment web" || strings.Contains(objectsOf(d)[0].Text(), "replicas: 3") {
		t.Errorf("then the one before: on %s", currentIdentity(d))
	}
	d.press("u")
	d.wantStatus("nothing to undo")
	d.press("UU")
	if !strings.Contains(objectsOf(d)[1].Text(), "svc2") || currentIdentity(d) != "Service svc2" {
		t.Errorf("redo: on %s", currentIdentity(d))
	}
}

func TestStructureChangesMakeTheFileDirty(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "multi.yaml"})
	if strings.Contains(lines(d)[0], "[+]") {
		t.Fatal("clean at the start")
	}
	d.press(":objdown<enter>")
	if !strings.Contains(lines(d)[0], "[+]") {
		t.Errorf("a move is a change: %q", lines(d)[0])
	}
	d.press(":objup<enter>")
	if strings.Contains(lines(d)[0], "[+]") {
		t.Errorf("moving back is no change: %q", lines(d)[0])
	}
}

// TEST-E4-013
func TestSaveAsksForErrorsOfOtherObjects(t *testing.T) {
	text := "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: fine\n---\napiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: Bad_Name\n---\napiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: Also_Bad\n"
	path := filepath.Join(t.TempDir(), "cm.yaml")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	d := editDriver(t, 100, 30, options{file: path})
	d.press("<c-s>")
	d.run()
	d.wantStatus("2 errors in 2 objects; save anyway?")
	d.press("<esc>")
	if strings.Contains(lines(d)[0], "✗") {
		t.Errorf("the open object has no errors: %q", lines(d)[0])
	}
	// one object with errors is named
	d.press("}")
	editGoTo(t, d, "metadata.name")
	d.press("<enter><c-u>fine-too<enter>")
	d.press("}")
	editGoTo(t, d, "metadata.name")
	d.press("<enter><c-u>fine-three<enter><c-s>")
	d.run()
	if d.model().ed.overlay != editOverlayNone || !strings.Contains(fileText(t, d), "fine-three") {
		t.Errorf("without errors the file is saved:\n%s", d.screen())
	}
}

func TestQuitAsksForChangesInOtherObjects(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "multi.yaml"})
	editGoTo(t, d, "spec.replicas")
	d.press("+}")
	d.press("q")
	if !strings.Contains(d.screen(), "has unsaved changes") {
		t.Errorf("quit asks:\n%s", d.screen())
	}
	d.press("<esc>")
	if d.quit {
		t.Error("esc stays")
	}
}

func TestReloadKeepsTheObjectByKindAndName(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "multi.yaml"})
	d.press("}")
	path := d.model().ed.ws.Path()
	swapped := "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: first\n---\napiVersion: v1\nkind: Service\nmetadata:\n  name: web\n"
	if err := os.WriteFile(path, []byte(swapped), 0o600); err != nil {
		t.Fatal(err)
	}
	d.press("<c-r>")
	d.run()
	if currentIdentity(d) != "Service web" || d.model().ed.ws.Index() != 1 {
		t.Errorf("the Service is still open after the reload: %s at %d", currentIdentity(d), d.model().ed.ws.Index())
	}
	d.wantObjects("ConfigMap first", "Service web")
	gone := "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: first\n---\napiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: second\n"
	if err := os.WriteFile(path, []byte(gone), 0o600); err != nil {
		t.Fatal(err)
	}
	d.press("<c-r>")
	d.run()
	if currentIdentity(d) != "ConfigMap second" {
		t.Errorf("the position is kept when the object is gone: %s", currentIdentity(d))
	}
	// the journal starts fresh
	d.press("u")
	d.wantStatus("nothing to undo")
}

func TestReloadLoadsTheSchemasOfANewKind(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml"})
	path := d.model().ed.ws.Path()
	mixed := "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: coredns\n---\napiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: c\n"
	if err := os.WriteFile(path, []byte(mixed), 0o600); err != nil {
		t.Fatal(err)
	}
	d.press("<c-r>")
	d.run()
	if o := objectsOf(d); len(o) != 2 || o[1].State() != edit.StateBound {
		t.Errorf("the other object is bound after its schema loaded: %v", objectNames(d))
	}
}

func TestNewFileGrowsIntoSeveralObjects(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new.yaml")
	d := newDriver(t, 100, 30, options{newFile: path, resource: "deploy", order: 0})
	d.start()
	if d.model().state != stateEdit || !strings.Contains(lines(d)[0], "[new]") {
		t.Fatalf("a new file opens: %v", d.model().state)
	}
	d.press("<enter>web<enter>")
	d.press(":newobj<enter>")
	d.press("configmaps<enter>")
	d.run()
	d.press("<enter>cfg<enter>")
	if !strings.Contains(lines(d)[0], "[new]") || !strings.Contains(lines(d)[0], "2/2") {
		t.Errorf("header: %q", lines(d)[0])
	}
	d.press("<c-s>")
	d.run()
	d.press("y") // the Deployment skeleton still lacks required fields
	d.run()
	d.press("f") // keep the file key order despite conventional display mode
	d.run()
	data, err := os.ReadFile(path) //nolint:gosec // temporary test file
	if err != nil {
		t.Fatal(err)
	}
	if got := string(data); !strings.Contains(got, "kind: Deployment") || !strings.Contains(got, "\n---\napiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: cfg") {
		t.Errorf("both objects are written:\n%s", got)
	}
}

// TEST-E4-011 (mouse)
func TestKindPickerMouse(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "multi.yaml"})
	d.press(":newobj<enter>")
	d.run()
	r := d.model().kindRect()
	d.wheel(r.X+5, r.Y+3, wheelDown)
	if d.model().ed.kind.p.cursor != 1 {
		t.Errorf("the wheel moves one entry: %d", d.model().ed.kind.p.cursor)
	}
	d.wheel(r.X+5, r.Y+3, wheelUp)
	d.click(r.X+5, r.Y+2+2) // the third entry
	if d.model().ed.kind.p.cursor != 2 || d.model().ed.overlay != editOverlayKind || d.model().ed.ws.Len() != 3 {
		t.Errorf("a click only highlights: %d", d.model().ed.kind.p.cursor)
	}
	d.click(0, 0)
	if d.model().ed.overlay != editOverlayNone {
		t.Error("a click outside closes the picker")
	}
}

func TestMouseWorksOnTheTreeAfterASwitch(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "multi.yaml"})
	d.press("}")
	r := d.model().geometry().treeRect
	d.click(r.X+markerWidth+4, r.Y+2)
	if got := editPath(d); got == "" || d.model().ed.s.Cursor() != 2 {
		t.Errorf("a click selects the row of the Service: cursor %d", d.model().ed.s.Cursor())
	}
	d.wheel(r.X+5, r.Y+2, wheelDown)
	if d.model().ed.s.Cursor() != 5 {
		t.Errorf("the wheel moves the cursor of the Service: %d", d.model().ed.s.Cursor())
	}
	if d.model().ed.ws.Objects()[0].Session().Cursor() != 0 {
		t.Error("the Deployment's cursor is untouched")
	}
}

// Every new overlay and the header fit down to 60x10, with one and with
// 50 objects, in ASCII and without color.
func TestObjectOverlaysFitEverywhere(t *testing.T) {
	files := map[string]string{"one": "deployment-get.yaml", "fifty": fiftyConfigMaps(t)}
	for name, file := range files {
		for _, size := range []struct{ w, h int }{{60, 10}, {80, 24}, {140, 40}} {
			for _, plain := range []bool{false, true} {
				d := editDriver(t, size.w, size.h, options{file: file, ascii: plain, noColor: plain})
				if len(lines(d)[0]) == 0 {
					t.Fatal("no header")
				}
				checkFits(t, d, size.w, size.h)
				for _, open := range []string{":o<enter>", ":newobj<enter>"} {
					d.press(open)
					d.run()
					checkFits(t, d, size.w, size.h)
					if d.model().ed.overlay == editOverlayNone {
						t.Errorf("%s %dx%d: %s did not open", name, size.w, size.h, open)
					}
					d.press("<down><down><pgdn><esc><esc>")
					if d.model().ed.overlay != editOverlayNone {
						d.press("<esc>")
					}
				}
				if name == "fifty" {
					d.press("}")
					d.press(":o<enter><c-d>")
					checkFits(t, d, size.w, size.h)
					d.press("<esc><esc>")
				}
			}
		}
	}
}
