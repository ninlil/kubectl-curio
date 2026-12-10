package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ninlil/kubectl-curio/internal/cluster"
	"github.com/ninlil/kubectl-curio/internal/crd"
	"github.com/ninlil/kubectl-curio/internal/edit"
)

// widgetsAbsent is a cluster that does not serve example.com/v1.
func widgetsAbsent() cluster.Source {
	f := cluster.NewFixture(testdata)
	files := map[string]string{}
	for gv, name := range cluster.DefaultFixtureFiles {
		if gv != "example.com/v1" {
			files[gv] = name
		}
	}
	f.Files = files
	return f
}

// crdFile copies testdata/crd/widget-and-instance.yaml to a temporary directory.
func crdFile(t *testing.T) string {
	t.Helper()
	return tempCopyFrom(t, filepath.Join(testdata, "crd", "widget-and-instance.yaml"))
}

// crdDriver opens a file with CRDs the way main does: the source holds the
// CRDs of the file, the cluster does not serve their group.
func crdDriver(t *testing.T, path string, o options) *driver {
	t.Helper()
	ws, err := edit.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	crds, err := crd.ParseTexts(ws.CRDSources())
	if err != nil {
		t.Fatal(err)
	}
	src := crd.NewSource(widgetsAbsent())
	src.SetFile(crds)
	o.file, o.source, o.schemas = path, src, src
	return editDriver(t, 100, 30, o)
}

func errorsOf(d *driver, kind string) int {
	for _, o := range objectsOf(d) {
		if o.Kind() == kind {
			return o.Counts().Errors
		}
	}
	return -1
}

// TEST-E5-009, TEST-E5-013: after ctrl+r the instances are bound to the schema of the changed CRD.
func TestReloadGivesTheChangedCRDToTheInstances(t *testing.T) {
	path := crdFile(t)
	d := crdDriver(t, path, options{})
	d.run()
	d.wantObjects("CustomResourceDefinition widgets.example.com", "Widget demo")
	if n := errorsOf(d, "Widget"); n == 0 {
		t.Fatalf("count 20 is above the maximum of the CRD in the file: %d errors", n)
	}

	data, err := os.ReadFile(path) //nolint:gosec // temporary file
	if err != nil {
		t.Fatal(err)
	}
	raised := strings.Replace(string(data), "maximum: 10", "maximum: 100", 1)
	if raised == string(data) {
		t.Fatal("the fixture has no maximum")
	}
	if err := os.WriteFile(path, []byte(raised), 0o600); err != nil { //nolint:gosec // temporary test file
		t.Fatal(err)
	}
	d.press("<c-r>")
	d.run()
	if !strings.HasPrefix(d.model().ed.status, "reloaded ") {
		t.Fatalf("status %q", d.model().ed.status)
	}
	if n := errorsOf(d, "Widget"); n != 0 {
		t.Errorf("the instance still has %d errors after the CRD allows 20", n)
	}

	// and back: a stricter CRD gives the instance its problem again
	if err := os.WriteFile(path, data, 0o600); err != nil { //nolint:gosec // temporary test file
		t.Fatal(err)
	}
	d.press("<c-r>")
	d.run()
	if n := errorsOf(d, "Widget"); n == 0 {
		t.Error("the instance has no problem with the stricter CRD")
	}
}

func TestFileCRDInstanceOpensWhereNobodyServesTheGroup(t *testing.T) {
	// the file starts with the instance only, whose group nobody serves
	dir := t.TempDir()
	path := filepath.Join(dir, "g.yaml")
	instance := "apiVersion: acme.example/v1\nkind: Gadget\nmetadata:\n  name: demo\nspec:\n  size: 30\n"
	if err := os.WriteFile(path, []byte(instance), 0o600); err != nil {
		t.Fatal(err)
	}
	src := crd.NewSource(widgetsAbsent())
	d := newDriver(t, 100, 30, options{file: path, source: src, schemas: src})
	d.start()
	if m := d.model(); m.state != stateFailed {
		t.Fatalf("an instance whose schema nobody has opens: state %v", m.state)
	}

	// the same instance with its CRD in the file opens
	both := strings.Replace(readCRDText(t, "gadget-and-instance.yaml"), "size: 3\n", "size: 30\n", 1)
	if err := os.WriteFile(path, []byte(both), 0o600); err != nil {
		t.Fatal(err)
	}
	src = crd.NewSource(widgetsAbsent())
	d = newDriver(t, 100, 30, options{file: path, source: src, schemas: src})
	d.start()
	d.run()
	if m := d.model(); m.state != stateEdit {
		t.Fatalf("state %v err %v", m.state, m.err)
	}
}

func readCRDText(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(testdata, "crd", name)) //nolint:gosec // test fixture path
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestSchemaNoteIsOnTheStatusLine(t *testing.T) {
	path := crdFile(t)
	d := crdDriver(t, path, options{schemaNote: "CRD: document 3: CustomResourceDefinition \"x\": spec.group is missing"})
	d.wantStatus("CRD: document 3")
	if !d.model().ed.statusErr {
		t.Error("the note is not drawn as a problem")
	}
}

// TEST-E5-013: the objects list and the kind picker with the CRDs of the file.
func TestObjectsListOpensTheInstanceOfAFileCRD(t *testing.T) {
	d := crdDriver(t, crdFile(t), options{})
	d.run()
	d.wantObjects("CustomResourceDefinition widgets.example.com", "Widget demo")
	d.press("}")
	d.run()
	if o := d.model().ed.obj; o.Kind() != "Widget" || !o.Bound() {
		t.Fatalf("the instance is not open: %s state %v", o.Identity(), o.State())
	}
	var required bool
	for _, r := range d.model().ed.s.Rows() {
		if r.Path.String() == "spec.retries" || r.Path.String() == "spec" {
			required = required || r.Required
		}
	}
	if !required {
		t.Error("the instance does not show the CRD's required field")
	}
	if n := errorsOf(d, "CustomResourceDefinition"); n < 0 {
		t.Error("the CRD object is missing")
	}
}

func TestKindPickerOffersTheKindsOfTheFileCRDs(t *testing.T) {
	path := crdFile(t)
	d := crdDriver(t, path, options{})
	d.run()
	d.press(":newobj<enter>")
	d.run()
	d.press("widgets")
	if !strings.Contains(d.screen(), "widgets") || !strings.Contains(d.screen(), "example.com/v1") {
		t.Fatalf("the picker does not offer Widget:\n%s", d.screen())
	}
	d.press("<enter>")
	d.run()
	m := d.model()
	if m.ed.ws.Len() != 3 || m.ed.obj.Kind() != "Widget" {
		t.Fatalf("no new Widget: %v", objectNames(d))
	}
	var required bool
	for _, p := range m.ed.s.Problems() {
		required = required || p.Rule == "required" && strings.Join(p.Path, ".") == "spec.retries"
	}
	if !required {
		t.Errorf("the skeleton has no problem for the required field of the CRD:\n%s", m.ed.s.YAML())
	}
}

func TestCRDObjectWithoutTheClusterSaysWhy(t *testing.T) {
	f := cluster.NewFixture(testdata)
	files := map[string]string{}
	for gv, name := range cluster.DefaultFixtureFiles {
		if gv != "example.com/v1" && gv != "apiextensions.k8s.io/v1" {
			files[gv] = name
		}
	}
	f.Files = files
	path := crdFile(t)
	ws, err := edit.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	crds, _ := crd.ParseTexts(ws.CRDSources())
	src := crd.NewSource(f)
	src.SetFile(crds)
	// the first object is the CRD itself, whose schema only the cluster has
	d := newDriver(t, 100, 30, options{file: path, source: src, schemas: src})
	d.start()
	if m := d.model(); m.state != stateFailed || m.Err() == nil || !strings.Contains(m.Err().Error(), "apiextensions.k8s.io/v1") {
		t.Fatalf("state %v err %v", m.state, m.Err())
	}

	// the instance first: the file opens, the CRD object says why it cannot be opened
	other := filepath.Join(t.TempDir(), "w.yaml")
	data, _ := os.ReadFile(path) //nolint:gosec // temporary file
	parts := strings.SplitN(string(data), "---\n", 2)
	swapped := parts[1] + "---\n" + parts[0]
	if err := os.WriteFile(other, []byte(swapped), 0o600); err != nil { //nolint:gosec // temporary test file
		t.Fatal(err)
	}
	ws, _ = edit.Open(other)
	crds, _ = crd.ParseTexts(ws.CRDSources())
	src = crd.NewSource(f)
	src.SetFile(crds)
	d = newDriver(t, 100, 30, options{file: other, source: src, schemas: src})
	d.start()
	d.run()
	if m := d.model(); m.state != stateEdit {
		t.Fatalf("state %v err %v", m.state, m.Err())
	}
	var reason string
	for _, o := range objectsOf(d) {
		if o.Kind() == "CustomResourceDefinition" {
			reason = o.Reason()
		}
	}
	if !strings.Contains(reason, "apiextensions.k8s.io/v1") {
		t.Errorf("the CRD object does not say why: %q", reason)
	}
}
