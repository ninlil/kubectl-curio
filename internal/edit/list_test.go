package edit

import (
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/ninlil/kubectl-curio/internal/schema"
)

// TEST-E4-002
func TestListItemsAreObjects(t *testing.T) {
	w := openFixture(t, "list-get.yaml")
	want := []struct{ identity, ns string }{
		{"Deployment web", "shop"}, {"Service web", "shop"}, {"ConfigMap web-config", "shop"},
	}
	if w.Len() != len(want) {
		t.Fatalf("Len = %d", w.Len())
	}
	for i, o := range w.Objects() {
		if o.Identity() != want[i].identity || o.Namespace() != want[i].ns || o.State() != StateUnbound || o.list == nil || o.item != i {
			t.Errorf("object %d = %q ns %q state %d", i, o.Identity(), o.Namespace(), o.State())
		}
	}
	if got := w.Bytes(); string(got) != string(w.File().loaded) {
		t.Error("an unchanged List does not round-trip")
	}
	if first := w.Objects()[1].FirstLine(); first != 46 {
		t.Errorf("the Service starts on file line %d, want 46", first)
	}
}

func TestListMixedItems(t *testing.T) {
	w := openFixture(t, "list-mixed.yaml")
	want := []struct {
		identity, reason string
		state            ObjState
	}{
		{"ConfigMap first", "", StateUnbound},
		{"not an object", "not an object", StateInvalid},
		{"List", "a nested List is not supported", StateInvalid},
		{"Gadget g1", "", StateUnbound},
		{"Deployment last", "", StateUnbound},
	}
	if w.Len() != len(want) {
		t.Fatalf("Len = %d", w.Len())
	}
	for i, o := range w.Objects() {
		if o.Identity() != want[i].identity || o.Reason() != want[i].reason || o.State() != want[i].state {
			t.Errorf("object %d = %q state %d reason %q", i, o.Identity(), o.State(), o.Reason())
		}
	}
	if w.Current() != w.Objects()[0] {
		t.Error("the first item is the current object")
	}
}

func TestEmptyList(t *testing.T) {
	_, err := Open("../../testdata/edit/list-empty.yaml")
	if err == nil || err.Error() != "../../testdata/edit/list-empty.yaml: the List has no items" {
		t.Errorf("empty List: %v", err)
	}
	// an empty List next to an object is fine
	w, err := ParseWorkspace("x.yaml", []byte("apiVersion: v1\nkind: List\nitems:\n---\napiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: c\n"))
	if err != nil || w.Len() != 1 || w.Current().Name() != "c" {
		t.Errorf("empty List and a document: %v", err)
	}
}

func TestListAmongDocuments(t *testing.T) {
	text := "kind: Pod\napiVersion: v1\nmetadata:\n  name: p\n---\napiVersion: v1\nkind: List\nitems:\n- apiVersion: v1\n  kind: ConfigMap\n  metadata:\n    name: a\n- apiVersion: v1\n  kind: ConfigMap\n  metadata:\n    name: b\n"
	w, err := ParseWorkspace("x.yaml", []byte(text))
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, o := range w.Objects() {
		ids = append(ids, o.Identity())
	}
	if strings.Join(ids, ",") != "Pod p,ConfigMap a,ConfigMap b" {
		t.Errorf("objects = %v", ids)
	}
	if w.Objects()[2].FirstLine() != 13 || w.Objects()[0].FirstLine() != 1 {
		t.Errorf("first lines %d, %d", w.Objects()[0].FirstLine(), w.Objects()[2].FirstLine())
	}
}

func TestListItemProblemLines(t *testing.T) {
	text := "apiVersion: v1\nitems:\n" +
		"- apiVersion: v1\n  kind: ConfigMap\n  metadata:\n    name: a\n" +
		"- apiVersion: v1\n  kind: ConfigMap\n  metadata:\n    name: b\n" +
		"- apiVersion: v1\n  kind: ConfigMap\n  metadata:\n    name: c\n  data:\n    key: [1]\n" +
		"kind: List\n"
	w, err := ParseWorkspace("x.yaml", []byte(text))
	if err != nil {
		t.Fatal(err)
	}
	doc := parseDoc(t, "../../testdata/openapi/v1.json")
	for _, o := range w.Objects() {
		if err := o.Bind(doc); err != nil {
			t.Fatal(err)
		}
	}
	var lines []int
	for _, d := range w.Diagnostics() {
		if d.Object != 2 {
			t.Errorf("a problem in object %d: %+v", d.Object, d.Problem)
		}
		lines = append(lines, d.Line)
	}
	if len(lines) != 1 || lines[0] != 16 {
		t.Errorf("problem lines = %v, want [16]", lines)
	}
}

func TestListItemText(t *testing.T) {
	w := openFixture(t, "list-get.yaml")
	o := w.Objects()[2]
	text := o.Text()
	if !strings.HasPrefix(text, "apiVersion: v1\ndata:\n  mode: production\nkind: ConfigMap\n") || strings.Contains(text, "items") {
		t.Errorf("item text:\n%s", text)
	}
}

// listOf200 is a List with 200 items of three kinds.
func listOf200() []byte {
	items := []string{
		"- apiVersion: v1\n  kind: ConfigMap\n  metadata:\n    name: cm%d\n  data:\n    a: \"1\"\n",
		"- apiVersion: v1\n  kind: Service\n  metadata:\n    name: svc%d\n  spec:\n    ports:\n    - port: 80\n",
		"- apiVersion: apps/v1\n  kind: Deployment\n  metadata:\n    name: dep%d\n  spec:\n    replicas: 2\n    selector:\n      matchLabels:\n        app: x\n    template:\n      metadata:\n        labels:\n          app: x\n      spec:\n        containers:\n        - name: x\n          image: nginx\n",
	}
	var b strings.Builder
	b.WriteString("apiVersion: v1\nkind: List\nitems:\n")
	for i := range 200 {
		b.WriteString(strings.ReplaceAll(items[i%3], "%d", strconv.Itoa(i)))
	}
	return []byte(b.String())
}

// BenchmarkOpenList records the cost of opening and binding a List of 200
// items (RISK-E4-002).
func BenchmarkOpenList(b *testing.B) {
	docs := map[string]*schema.Document{}
	for av, file := range map[string]string{"v1": "../../testdata/openapi/v1.json", "apps/v1": schemaFixture} {
		data, err := os.ReadFile(file) //nolint:gosec // test fixture path
		if err != nil {
			b.Fatal(err)
		}
		if docs[av], err = schema.Parse(data); err != nil {
			b.Fatal(err)
		}
	}
	data := listOf200()
	b.ResetTimer()
	for range b.N {
		w, err := ParseWorkspace("x.yaml", data)
		if err != nil {
			b.Fatal(err)
		}
		for _, o := range w.Objects() {
			if err := o.Bind(docs[o.APIVersion()]); err != nil {
				b.Fatal(err)
			}
		}
		_ = w.Diagnostics()
	}
}
