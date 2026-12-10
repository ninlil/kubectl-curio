package edit

import (
	"os"
	"slices"
	"strings"
	"testing"
)

const newConfigMap = "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: new\n"

func identities(w *Workspace) []string {
	var out []string
	for _, o := range w.Objects() {
		out = append(out, o.Identity())
	}
	return out
}

// reparsed is the workspace of the bytes w would save.
func reparsed(t *testing.T, w *Workspace) *Workspace {
	t.Helper()
	r, err := ParseWorkspace("x.yaml", w.Bytes())
	if err != nil {
		t.Fatalf("the result does not parse: %v\n%s", err, w.Bytes())
	}
	return r
}

func parseText(t *testing.T, text string) *Workspace {
	t.Helper()
	w, err := ParseWorkspace("x.yaml", []byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return w
}

// TEST-E4-006
func TestAddObject(t *testing.T) {
	tests := []struct {
		file  string
		after int
		want  []string
	}{
		{"multi.yaml", 0, []string{"Deployment web", "ConfigMap new", "Service web", "ConfigMap web-config"}},
		{"multi.yaml", 1, []string{"Deployment web", "Service web", "ConfigMap new", "ConfigMap web-config"}},
		{"multi.yaml", 2, []string{"Deployment web", "Service web", "ConfigMap web-config", "ConfigMap new"}},
		{"multi-comments.yaml", 0, []string{"ConfigMap web-config", "ConfigMap new", "Service web"}},
		{"list-get.yaml", 0, []string{"Deployment web", "ConfigMap new", "Service web", "ConfigMap web-config"}},
		{"list-get.yaml", 2, []string{"Deployment web", "Service web", "ConfigMap web-config", "ConfigMap new"}},
	}
	for _, tt := range tests {
		w := openFixture(t, tt.file)
		o, err := w.Add(newConfigMap, tt.after)
		if err != nil {
			t.Fatal(err)
		}
		if o != w.Current() || w.Index() != tt.after+1 || o.State() != StateUnbound {
			t.Errorf("%s after %d: current %d state %d", tt.file, tt.after, w.Index(), o.State())
		}
		if !w.Dirty() {
			t.Errorf("%s after %d: not dirty", tt.file, tt.after)
		}
		if got := identities(reparsed(t, w)); !slices.Equal(got, tt.want) {
			t.Errorf("%s after %d: %v, want %v", tt.file, tt.after, got, tt.want)
		}
		if got := identities(w); !slices.Equal(got, tt.want) {
			t.Errorf("%s after %d: workspace has %v", tt.file, tt.after, got)
		}
	}

	w := openFixture(t, "multi.yaml")
	if _, err := w.Add("- a\n- b\n", 0); err == nil {
		t.Error("a list is not an object")
	}
	if _, err := w.Add(newConfigMap, 5); err == nil {
		t.Error("no such object")
	}
}

func TestAddAfterLastDocumentWithoutFinalNewline(t *testing.T) {
	w := parseText(t, "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: a")
	if _, err := w.Add(newConfigMap, 0); err != nil {
		t.Fatal(err)
	}
	want := "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: a\n---\napiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: new"
	if got := string(w.Bytes()); got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestDuplicateObject(t *testing.T) {
	w := openFixture(t, "multi.yaml")
	d, err := w.Duplicate(0)
	if err != nil || d.Name() != "web-copy" || w.Index() != 1 {
		t.Fatalf("Duplicate: %v %q at %d", err, d.Name(), w.Index())
	}
	if d2, _ := w.Duplicate(0); d2.Name() != "web-copy2" {
		t.Errorf("second copy is %q", d2.Name())
	}
	// the Service has the name web too, but another kind
	want := []string{"Deployment web", "Deployment web-copy2", "Deployment web-copy", "Service web", "ConfigMap web-config"}
	if got := identities(reparsed(t, w)); !slices.Equal(got, want) {
		t.Errorf("objects %v, want %v", got, want)
	}
	if strings.Count(string(w.Bytes()), "replicas: 2") != 3 {
		t.Error("the copy is a deep copy of the object")
	}

	// namespaces are kept apart
	n := parseText(t, "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: a\n  namespace: x\n---\napiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: a-copy\n  namespace: y\n")
	if c, _ := n.Duplicate(0); c.Name() != "a-copy" {
		t.Errorf("name in another namespace does not count: %q", c.Name())
	}

	l := openFixture(t, "list-get.yaml")
	c, err := l.Duplicate(1)
	if err != nil || c.Name() != "web-copy" || c.list == nil || l.Len() != 4 {
		t.Fatalf("List item copy: %v %+v", err, c)
	}
	if got := identities(reparsed(t, l)); !slices.Equal(got, []string{"Deployment web", "Service web", "Service web-copy", "ConfigMap web-config"}) {
		t.Errorf("List objects %v", got)
	}
}

func TestDuplicateInvalidObjectStaysInvalid(t *testing.T) {
	w := openMulti(t, "multi-mixed.yaml")
	d, err := w.Duplicate(4)
	if err != nil || d.State() != StateInvalid || !strings.Contains(d.Reason(), "example.com/v9") || d.Name() != "g1-copy" {
		t.Fatalf("copy of an object without a schema: %v state %d %q %q", err, d.State(), d.Reason(), d.Name())
	}
	if !strings.Contains(string(w.Bytes()), "name: g1-copy") {
		t.Error("the copy is saved")
	}
	s, _ := w.Duplicate(1) // a scalar document
	if s.State() != StateInvalid || s.Reason() != "not an object" {
		t.Errorf("copy of a scalar: %d %q", s.State(), s.Reason())
	}
}

func TestDeleteObject(t *testing.T) {
	tests := []struct {
		file string
		del  int
		want []string
	}{
		{"multi.yaml", 0, []string{"Service web", "ConfigMap web-config"}},
		{"multi.yaml", 1, []string{"Deployment web", "ConfigMap web-config"}},
		{"multi.yaml", 2, []string{"Deployment web", "Service web"}},
		{"multi-comments.yaml", 0, []string{"Service web"}},
		{"list-get.yaml", 0, []string{"Service web", "ConfigMap web-config"}},
		{"list-get.yaml", 2, []string{"Deployment web", "Service web"}},
	}
	for _, tt := range tests {
		w := openFixture(t, tt.file)
		if err := w.Delete(tt.del); err != nil {
			t.Fatal(err)
		}
		if got := identities(reparsed(t, w)); !slices.Equal(got, tt.want) {
			t.Errorf("%s delete %d: %v, want %v", tt.file, tt.del, got, tt.want)
		}
		if w.Index() < 0 || w.Index() >= w.Len() {
			t.Errorf("%s delete %d: current %d", tt.file, tt.del, w.Index())
		}
	}

	one := parseText(t, newConfigMap)
	if err := one.Delete(0); err == nil || err.Error() != "a file needs at least one object" {
		t.Errorf("the last object: %v", err)
	}
	if err := openFixture(t, "multi.yaml").Delete(3); err == nil {
		t.Error("no such object")
	}

	// the comment-only document and the separators stay
	c := openFixture(t, "multi-comments.yaml")
	if err := c.Delete(0); err != nil {
		t.Fatal(err)
	}
	if got := string(c.Bytes()); !strings.Contains(got, "# nothing here yet\n---\napiVersion: v1\nkind: Service") || strings.Contains(got, "web-config") {
		t.Errorf("after deleting the first object:\n%s", got)
	}

	// the current object follows its object
	m := openFixture(t, "multi.yaml")
	m.cur = 2
	_ = m.Delete(0)
	if m.Index() != 1 || m.Current().Name() != "web-config" {
		t.Errorf("current after deleting an earlier object: %d", m.Index())
	}
	e := openFixture(t, "multi.yaml")
	e.cur = 1
	_ = e.Delete(1)
	if e.Index() != 1 || e.Current().Kind() != "ConfigMap" {
		t.Errorf("current after deleting the current object: %d", e.Index())
	}
}

func TestDeleteAllItemsOfList(t *testing.T) {
	w := parseText(t, "apiVersion: v1\nkind: List\nitems:\n- apiVersion: v1\n  kind: ConfigMap\n  metadata:\n    name: a\n---\napiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: b\n")
	if err := w.Delete(0); err != nil {
		t.Fatal(err)
	}
	if got := string(w.Bytes()); !strings.Contains(got, "items: []") || !strings.Contains(got, "name: b") {
		t.Errorf("an emptied List stays:\n%s", got)
	}
	if _, err := w.Add(newConfigMap, 0); err != nil {
		t.Fatal(err)
	}
	if got := identities(reparsed(t, w)); !slices.Equal(got, []string{"ConfigMap b", "ConfigMap new"}) {
		t.Errorf("objects %v", got)
	}
}

func TestMoveObject(t *testing.T) {
	w := openFixture(t, "multi.yaml")
	orig := readFixture(t, "multi.yaml")
	if _, err := w.Move(0, -1); err == nil || err.Error() != "already the first object" {
		t.Errorf("move up at the top: %v", err)
	}
	if _, err := w.Move(2, 1); err == nil || err.Error() != "already the last object" {
		t.Errorf("move down at the end: %v", err)
	}
	if _, err := w.Move(0, 2); err == nil {
		t.Error("only neighbours swap")
	}
	if w.Dirty() {
		t.Error("refused moves change nothing")
	}
	if j, err := w.Move(0, 1); err != nil || j != 1 || w.Index() != 1 {
		t.Fatalf("Move: %d %v current %d", j, err, w.Index())
	}
	if !w.Dirty() {
		t.Error("a move is a change")
	}
	got := string(w.Bytes())
	dep, rest, _ := strings.Cut(orig, "---\napiVersion: v1\nkind: Service")
	svc, _, _ := strings.Cut("apiVersion: v1\nkind: Service"+rest, "---\napiVersion: v1\nkind: ConfigMap")
	if !strings.HasPrefix(got, svc+"---\n"+dep+"---\n") {
		t.Errorf("unchanged objects are not byte-identical:\n%s", got)
	}
	wantGolden(t, w.Bytes(), "multi.moved.golden.yaml")
	if _, err := w.Move(1, -1); err != nil {
		t.Fatal(err)
	}
	if w.Dirty() || string(w.Bytes()) != orig {
		t.Error("moving back restores the file")
	}
}

func TestMoveKeepsSeparatorsAndComments(t *testing.T) {
	w := openFixture(t, "multi-comments.yaml")
	if _, err := w.Move(0, 1); err != nil {
		t.Fatal(err)
	}
	got := string(w.Bytes())
	svc := "apiVersion: v1\nkind: Service\nmetadata:\n  name: web\nspec:\n  ports:\n  - port: 80\n"
	cm := "# the web workload\napiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: web-config\n  namespace: shop\ndata:\n  mode: production\n"
	// the comment-only document and the closing "..." are not payloads
	if want := "---\n" + svc + "---\n# nothing here yet\n---\n" + cm + "...\n"; got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestMoveKeepsFinalNewlineStyle(t *testing.T) {
	w := parseText(t, "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: a\n---\napiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: b")
	if _, err := w.Move(1, -1); err != nil {
		t.Fatal(err)
	}
	want := "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: b\n---\napiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: a"
	if got := string(w.Bytes()); got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestMoveAcrossDocumentAndListItem(t *testing.T) {
	text := "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: doc\n---\napiVersion: v1\nkind: List\nmetadata:\n  resourceVersion: \"\"\nitems:\n- apiVersion: v1\n  kind: ConfigMap\n  metadata:\n    name: item\n"
	w := parseText(t, text)
	if _, err := w.Move(0, 1); err != nil {
		t.Fatal(err)
	}
	r := reparsed(t, w)
	if got := identities(r); !slices.Equal(got, []string{"ConfigMap item", "ConfigMap doc"}) {
		t.Fatalf("objects %v\n%s", got, w.Bytes())
	}
	if r.Objects()[0].list != nil || r.Objects()[1].list == nil {
		t.Errorf("the item is now the document and the document the item:\n%s", w.Bytes())
	}
	if !strings.Contains(string(w.Bytes()), "resourceVersion: \"\"") {
		t.Error("the List's own keys stay")
	}
}

func TestStructureChangesSurviveSave(t *testing.T) {
	for _, name := range []string{"multi.yaml", "list-get.yaml"} {
		path := copyFixture(t, name, 0o600)
		w, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		bindObjects(t, w)
		if _, err := w.Move(0, 1); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Add(newConfigMap, 0); err != nil {
			t.Fatal(err)
		}
		if err := w.Delete(2); err != nil {
			t.Fatal(err)
		}
		if err := w.Save(SaveOptions{}); err != nil {
			t.Fatal(err)
		}
		if w.Dirty() {
			t.Errorf("%s: dirty after save", name)
		}
		saved, err := os.ReadFile(path) //nolint:gosec // temporary test file
		if err != nil {
			t.Fatal(err)
		}
		r, err := ParseWorkspace("x.yaml", saved)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"Service web", "ConfigMap new", "ConfigMap web-config"}
		if got := identities(r); !slices.Equal(got, want) || !slices.Equal(identities(w), want) {
			t.Errorf("%s: saved %v, workspace %v, want %v", name, identities(r), identities(w), want)
		}
		if _, err := w.Move(2, -1); err != nil {
			t.Fatal(err)
		}
		if !w.Dirty() {
			t.Errorf("%s: a move after a save is a change", name)
		}
	}
}

func TestChangedObjectsMoveWithTheirChanges(t *testing.T) {
	for _, name := range []string{"multi.yaml", "list-get.yaml"} {
		w := openMulti(t, name)
		commitAt(t, w.Objects()[0].Session(), "spec.replicas", "7")
		if _, err := w.Move(0, 1); err != nil {
			t.Fatal(err)
		}
		r := reparsed(t, w)
		if got := identities(r); got[0] != "Service web" || got[1] != "Deployment web" {
			t.Fatalf("%s: objects %v", name, got)
		}
		if got := r.Objects()[1].Text(); !strings.Contains(got, "replicas: 7") {
			t.Errorf("%s: the change moved with its object:\n%s", name, got)
		}
	}
}

func TestMoveInCRLFFile(t *testing.T) {
	text := strings.ReplaceAll("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: a\n---\napiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: b\n", "\n", "\r\n")
	w := parseText(t, text)
	if _, err := w.Move(0, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Add(newConfigMap, 0); err != nil {
		t.Fatal(err)
	}
	got := string(w.Bytes())
	if strings.Count(got, "\r\n") != strings.Count(got, "\n") {
		t.Errorf("mixed line endings: %q", got)
	}
}
