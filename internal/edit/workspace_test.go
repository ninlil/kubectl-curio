package edit

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/ninlil/kubectl-curio/internal/schema"
)

// docCache keeps the parsed documents: parsing the big fixtures once per
// test run keeps the race runs short. The tests do not run in parallel.
var docCache = map[string]*schema.Document{}

func parseDoc(t *testing.T, file string) *schema.Document {
	t.Helper()
	if doc, ok := docCache[file]; ok {
		return doc
	}
	data, err := os.ReadFile(file) //nolint:gosec // test fixture path
	if err != nil {
		t.Fatal(err)
	}
	doc, err := schema.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	docCache[file] = doc
	return doc
}

func TestWorkspaceRefusals(t *testing.T) {
	if _, err := ParseWorkspace("x.yaml", []byte("# nothing\n---\n...\n")); err == nil || err.Error() != "x.yaml has no objects" {
		t.Errorf("no objects: %v", err)
	}
	_, err := ParseWorkspace("x.yaml", []byte("# head\n---\na: 1\nb: [\n"))
	if err == nil || !strings.HasPrefix(err.Error(), "x.yaml: yaml: line 4") {
		t.Errorf("parse error should name the file line: %v", err)
	}
	if _, err := Open("../../testdata/edit/no-such-file.yaml"); err == nil || !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing file: %v", err)
	}
}

func TestBindErrors(t *testing.T) {
	apps := parseDoc(t, schemaFixture)
	tests := []struct{ obj, want string }{
		{"- a\n- b\n", "the document is not a mapping"},
		{"kind: Deployment\n", "the object has no apiVersion"},
		{"apiVersion: apps/v1\n", "the object has no kind"},
		{"apiVersion: example.com/v1\nkind: List\nitems: []\n", "a List needs apiVersion v1 and an items sequence"},
		{"apiVersion: apps/v1\nkind: DeploymentList\nitems: []\n", "typed lists such as DeploymentList are not supported; use kubectl get -o yaml, which writes a List"},
		{"apiVersion: apps/v1\nkind: Gadget\n", "the schema of apps/v1 has no kind Gadget"},
		// kind-only matching would have taken apps/v1 Deployment
		{"apiVersion: extensions/v1beta1\nkind: Deployment\n", "the schema of extensions/v1beta1 has no kind Deployment"},
	}
	for _, tt := range tests {
		w, err := ParseWorkspace("x.yaml", []byte(tt.obj))
		if err != nil {
			t.Fatal(err)
		}
		err = w.Current().Bind(apps)
		var be *BindError
		if !errors.As(err, &be) || err.Error() != tt.want {
			t.Errorf("Bind(%q) = %v, want %q", tt.obj, err, tt.want)
		}
		if w.Current().Bound() {
			t.Errorf("Bind(%q) bound the object", tt.obj)
		}
	}
}

func TestObjectIdentityAndIndent(t *testing.T) {
	w, err := Open("../../testdata/edit/empty-docs.yaml")
	if err != nil {
		t.Fatal(err)
	}
	o := w.Current()
	if o.APIVersion() != "v1" || o.Kind() != "ConfigMap" || o.Name() != "settings" || o.Indent() != 2 {
		t.Errorf("object = %s %s %s indent %d", o.APIVersion(), o.Kind(), o.Name(), o.Indent())
	}
	for raw, want := range map[string]int{
		"a:\n    b: 1\n":                      4,
		"a:\n  b:\n    c: 1\n":                2,
		"items:\n- a: 1\n  b: 2\n":            2,
		"a: 1\n":                              2,
		"a:\n   # c\n   b: 1\nc: |\n     x\n": 3,
	} {
		if got := detectIndent(raw); got != want {
			t.Errorf("detectIndent(%q) = %d, want %d", raw, got, want)
		}
	}
}

func openFixture(t *testing.T, name string) *Workspace {
	t.Helper()
	w, err := Open("../../testdata/edit/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

// TEST-E4-001
func TestOpenSeveralObjects(t *testing.T) {
	tests := []struct {
		file       string
		identities []string
		namespaces []string
		states     []ObjState
		cur        int
	}{
		{"multi.yaml", []string{"Deployment web", "Service web", "ConfigMap web-config"}, []string{"", "", ""}, []ObjState{0, 0, 0}, 0},
		{"multi-comments.yaml", []string{"ConfigMap web-config", "Service web"}, []string{"shop", ""}, []ObjState{0, 0}, 0},
		{
			"multi-mixed.yaml",
			[]string{"ConfigMap first", "not an object", "not an object", "not an object", "Gadget g1"},
			[]string{"", "", "", "", ""},
			[]ObjState{StateUnbound, StateInvalid, StateInvalid, StateInvalid, StateUnbound},
			0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			w := openFixture(t, tt.file)
			if w.Len() != len(tt.identities) || w.Index() != tt.cur {
				t.Fatalf("Len %d Index %d", w.Len(), w.Index())
			}
			for i, o := range w.Objects() {
				if o.Identity() != tt.identities[i] || o.Namespace() != tt.namespaces[i] || o.State() != tt.states[i] {
					t.Errorf("object %d = %q ns %q state %d", i, o.Identity(), o.Namespace(), o.State())
				}
			}
			if got := w.Bytes(); !bytes.Equal(got, w.File().loaded) {
				t.Error("unchanged file does not round-trip")
			}
		})
	}
}

func TestNavigation(t *testing.T) {
	w := openFixture(t, "multi.yaml")
	if w.Prev() {
		t.Error("Prev at the first object moved")
	}
	moved1 := w.Next()
	if moved2 := w.Next(); !moved1 || !moved2 || w.Index() != 2 {
		t.Errorf("Next twice: index %d", w.Index())
	}
	if w.Next() || w.Index() != 2 {
		t.Error("Next at the last object moved")
	}
	if !w.Prev() || w.Index() != 1 {
		t.Errorf("Prev: index %d", w.Index())
	}
	if err := w.SetCurrent(7); err == nil {
		t.Error("SetCurrent out of range")
	}

	m := openFixture(t, "multi-mixed.yaml")
	if err := m.SetCurrent(1); err == nil || !strings.Contains(err.Error(), "not an object") || m.Index() != 0 {
		t.Errorf("SetCurrent on an invalid object: %v, index %d", err, m.Index())
	}
	if !m.Next() || m.Index() != 4 {
		t.Errorf("Next skips invalid objects: index %d", m.Index())
	}
	if m.Next() || !m.Prev() || m.Index() != 0 {
		t.Errorf("Prev skips invalid objects: index %d", m.Index())
	}
	m.objects[0].SetInvalid("no schema")
	m.objects[4].SetInvalid("no schema")
	if m.FirstOpenable() != 0 {
		t.Error("FirstOpenable without a candidate is 0")
	}
}

func TestFindObject(t *testing.T) {
	w := openFixture(t, "multi.yaml")
	tests := []struct {
		cur   int
		query string
		want  int
		ok    bool
	}{
		{0, "service", 1, true},
		{0, "web-config", 2, true},
		{1, "Deployment/web", 0, true}, // wraps once
		{0, "web", 1, true},            // the first match after the current object
		{2, "web", 0, true},
		{0, "Deployment web", 0, true}, // only the current object matches: found after a full turn
		{0, "nothing", 0, false},
	}
	for _, tt := range tests {
		w.cur = tt.cur
		got, ok := w.Find(tt.query)
		if ok != tt.ok || ok && got != tt.want {
			t.Errorf("Find(%q) from %d = %d, %v; want %d, %v", tt.query, tt.cur, got, ok, tt.want, tt.ok)
		}
	}
	c := openFixture(t, "multi-comments.yaml")
	if i, ok := c.Find("shop/"); !ok || i != 0 {
		t.Errorf("namespace tier: %d %v", i, ok)
	}
}

func TestMatchObject(t *testing.T) {
	mk := func(kn ...string) []*Object {
		var out []*Object
		for _, s := range kn {
			k, n, _ := strings.Cut(s, " ")
			out = append(out, &Object{node: &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{
				Kind: yaml.MappingNode, Content: []*yaml.Node{
					{Kind: yaml.ScalarNode, Value: "kind"},
					{Kind: yaml.ScalarNode, Value: k},
					{Kind: yaml.ScalarNode, Value: "metadata"},
					{Kind: yaml.MappingNode, Content: []*yaml.Node{
						{Kind: yaml.ScalarNode, Value: "name"}, {Kind: yaml.ScalarNode, Value: n},
					}},
				},
			}}}})
		}
		return out
	}
	old := mk("A a", "B b", "C c")
	tests := []struct {
		name  string
		i     int
		fresh []*Object
		want  int
	}{
		{"same place", 1, mk("A a", "B b", "C c"), 1},
		{"moved", 1, mk("B b", "A a"), 0},
		{"gone, clamped", 2, mk("A a", "B b"), 1},
		{"gone, in range", 0, mk("X x", "Y y"), 0},
	}
	for _, tt := range tests {
		if got := matchObject(old, tt.i, tt.fresh); got != tt.want {
			t.Errorf("%s: got %d, want %d", tt.name, got, tt.want)
		}
	}
}

func TestSyntaxErrorLineInLaterDocument(t *testing.T) {
	data := "apiVersion: v1\nkind: A\n---\napiVersion: v1\nkind: B\n---\na: 1\n b: 2\n"
	_, err := ParseWorkspace("x.yaml", []byte(data))
	var se *SyntaxError
	if !errors.As(err, &se) || se.Line != 8 {
		t.Errorf("syntax error = %v", err)
	}
}
