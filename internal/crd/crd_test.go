package crd

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ninlil/kubectl-curio/internal/schema"
)

const testdata = "../../testdata"

func readFile(t *testing.T, rel string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(testdata, rel)) //nolint:gosec // test fixture path
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func parseFile(t *testing.T, rel string) []CRD {
	t.Helper()
	crds, err := Parse(strings.NewReader(string(readFile(t, rel))))
	if err != nil {
		t.Fatalf("%s: %v", rel, err)
	}
	return crds
}

// document is the schema document of one group-version of the CRDs, with
// ObjectMeta added as the cluster-less path does.
func document(t *testing.T, crds []CRD, gv string) *schema.Document {
	t.Helper()
	docs, _ := Documents(crds)
	raw, ok := docs[gv]
	if !ok {
		t.Fatalf("no document for %s", gv)
	}
	if err := AddObjectMeta(raw); err != nil {
		t.Fatal(err)
	}
	data, err := Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := schema.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// shape is what the editor and the checks read of a field, without the
// text and the names of types, which a CRD has no component for.
func shape(f schema.Field) string {
	return fmt.Sprintf("%s base=%s format=%s array=%v map=%v req=%v enum=%v def=%q hasdef=%v limits=%+v items=%+v list=%s keys=%v free=%v notes=%v access=%v dep=%q",
		f.Name, f.Base, f.Format, f.Array, f.Map, f.Required, f.Enum, f.Default, f.HasDefault, f.Limits, f.ItemLimits, f.ListType, f.ListKeys, f.FreeForm, f.Notes, f.Access, f.Deprecation)
}

func compareTrees(t *testing.T, want, got *schema.Document, w, g schema.Field, path string) {
	t.Helper()
	if shape(w) != shape(g) {
		t.Errorf("%s differs:\nhand-written %s\nfrom the CRD %s", path, shape(w), shape(g))
	}
	if !w.Expandable() || !g.Expandable() {
		if w.Expandable() != g.Expandable() {
			t.Errorf("%s: expandable %v, CRD %v", path, w.Expandable(), g.Expandable())
		}
		return
	}
	wk, gk := want.Children(w), got.Children(g)
	if len(wk) != len(gk) {
		t.Errorf("%s: %d children, CRD has %d", path, len(wk), len(gk))
		return
	}
	for i := range wk {
		compareTrees(t, want, got, wk[i], gk[i], path+"."+wk[i].Name)
	}
}

// TEST-E5-008
func TestWidgetCRDMatchesTheHandWrittenDocument(t *testing.T) {
	hand, err := schema.Parse(readFile(t, "openapi/crd-constraints.json"))
	if err != nil {
		t.Fatal(err)
	}
	conv := document(t, parseFile(t, "crd/widget-crd.yaml"), "example.com/v1")

	wf, ok := hand.Lookup("example.com", "v1", "Widget")
	if !ok {
		t.Fatal("hand-written document has no Widget")
	}
	gf, ok := conv.Lookup("example.com", "v1", "Widget")
	if !ok {
		t.Fatal("converted document has no Widget")
	}
	if rs := conv.Resources(); len(rs) != 1 || rs[0].Name != "widgets" || rs[0].Kind != "Widget" || rs[0].Group != "example.com" || rs[0].Version != "v1" {
		t.Errorf("Resources = %+v", rs)
	}
	spec := func(d *schema.Document, f schema.Field) schema.Field {
		for _, c := range d.Children(f) {
			if c.Name == "spec" {
				return c
			}
		}
		t.Fatal("no spec")
		return schema.Field{}
	}
	compareTrees(t, hand, conv, spec(hand, wf), spec(conv, gf), "spec")

	// the envelope the API server adds
	var names []string
	for _, c := range conv.Children(gf) {
		names = append(names, c.Name)
	}
	if got := strings.Join(names, ","); !strings.Contains(got, "apiVersion") || !strings.Contains(got, "kind") || !strings.Contains(got, "metadata") {
		t.Errorf("children of Widget: %s", got)
	}
	for _, c := range conv.Children(gf) {
		if c.Name == "metadata" {
			kids := conv.Children(c)
			if len(kids) == 0 || c.Component != "io.k8s.apimachinery.pkg.apis.meta.v1.ObjectMeta" {
				t.Errorf("metadata: component %q, %d children", c.Component, len(kids))
			}
		}
	}
}

func TestParseCRDFields(t *testing.T) {
	crds := parseFile(t, "crd/widget-crd.yaml")
	if len(crds) != 1 {
		t.Fatalf("%d CRDs", len(crds))
	}
	c := crds[0]
	if c.Name != "widgets.example.com" || c.Group != "example.com" || c.Kind != "Widget" || c.ListKind != "WidgetList" ||
		c.Plural != "widgets" || c.Singular != "widget" || !c.Namespaced || len(c.ShortNames) != 1 || c.ShortNames[0] != "wg" || len(c.Versions) != 1 {
		t.Errorf("CRD = %+v", c)
	}
	gizmo := parseFile(t, "crd/no-schema.yaml")[0]
	if gizmo.Namespaced || gizmo.ListKind != "GizmoList" || gizmo.Singular != "gizmo" {
		t.Errorf("defaults: %+v", gizmo)
	}
}

func TestTwoVersionsGiveTwoDocuments(t *testing.T) {
	crds := parseFile(t, "crd/two-versions.yaml")
	docs, warnings := Documents(crds)
	if len(warnings) != 0 || len(docs) != 2 || docs["example.com/v1"] == nil || docs["example.com/v2"] == nil {
		t.Fatalf("docs %v warnings %v", GroupVersions(crds), warnings)
	}
	if got := strings.Join(GroupVersions(crds), " "); got != "example.com/v1 example.com/v2" {
		t.Errorf("GroupVersions = %s", got)
	}
	v2 := document(t, crds, "example.com/v2")
	f, _ := v2.Lookup("example.com", "v2", "Widget")
	var hasColor bool
	for _, c := range v2.Children(f) {
		if c.Name == "spec" {
			for _, k := range v2.Children(c) {
				hasColor = hasColor || k.Name == "color"
			}
		}
	}
	if !hasColor {
		t.Error("v2 has no color field")
	}
}

func TestVersionWithoutSchemaIsAWarning(t *testing.T) {
	crds := parseFile(t, "crd/no-schema.yaml")
	docs, warnings := Documents(crds)
	if len(docs) != 1 || docs["example.com/v1"] == nil {
		t.Errorf("documents for %v", GroupVersions(crds))
	}
	if len(warnings) != 1 || warnings[0] != "CRD gizmos.example.com: version v2beta1 has no schema, skipped" {
		t.Errorf("warnings = %q", warnings)
	}
}

func TestInvalidCRDs(t *testing.T) {
	const good = "apiVersion: apiextensions.k8s.io/v1\nkind: CustomResourceDefinition\nmetadata:\n  name: a.b.c\nspec:\n  group: b.c\n  names: {kind: A, plural: as}\n  versions: []\n"
	tests := []struct {
		name, text, want string
	}{
		{"old apiVersion", "apiVersion: apiextensions.k8s.io/v1beta1\nkind: CustomResourceDefinition\nmetadata:\n  name: old\n", `document 2: CustomResourceDefinition "old" has apiVersion "apiextensions.k8s.io/v1beta1"`},
		{"no group", "apiVersion: apiextensions.k8s.io/v1\nkind: CustomResourceDefinition\nmetadata:\n  name: x\nspec:\n  names: {kind: A, plural: as}\n", `document 2: CustomResourceDefinition "x": spec.group is missing`},
		{"no kind", "apiVersion: apiextensions.k8s.io/v1\nkind: CustomResourceDefinition\nmetadata:\n  name: x\nspec:\n  group: g\n  names: {plural: as}\n", "spec.names.kind is missing"},
		{"no plural", "apiVersion: apiextensions.k8s.io/v1\nkind: CustomResourceDefinition\nmetadata:\n  name: x\nspec:\n  group: g\n  names: {kind: A}\n", "spec.names.plural is missing"},
		{"not yaml", "a: [\n", "document 2:"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			crds, err := Parse(strings.NewReader(good + "---\n" + tt.text))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %v, want %q", err, tt.want)
			}
			if len(crds) != 1 || crds[0].Name != "a.b.c" {
				t.Errorf("the valid CRD is not kept: %+v", crds)
			}
		})
	}
	if crds, err := Parse(strings.NewReader("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: x\n---\n")); err != nil || len(crds) != 0 {
		t.Errorf("other documents are ignored: %v %v", crds, err)
	}
}

func TestListOfCRDs(t *testing.T) {
	text := "apiVersion: v1\nkind: List\nitems:\n" + indent(string(readFile(t, "crd/widget-crd.yaml")), "- ") +
		indent(string(readFile(t, "crd/no-schema.yaml")), "- ")
	crds, err := Parse(strings.NewReader(text))
	if err != nil || len(crds) != 2 {
		t.Fatalf("%d CRDs, error %v", len(crds), err)
	}
}

// indent makes a document the item of a YAML sequence.
func indent(doc, dash string) string {
	lines := strings.Split(strings.TrimSuffix(doc, "\n"), "\n")
	for i, l := range lines {
		if i == 0 {
			lines[i] = dash + l
		} else {
			lines[i] = "  " + l
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

func TestExtensionsPassThrough(t *testing.T) {
	docs, _ := Documents(parseFile(t, "crd/widget-crd.yaml"))
	data, _ := Marshal(docs["example.com/v1"])
	for _, want := range []string{
		`"x-kubernetes-int-or-string":true`, `"x-kubernetes-preserve-unknown-fields":true`, `"x-kubernetes-list-type":"set"`,
		`"x-kubernetes-list-map-keys":["name"]`, `"x-kubernetes-validations":[{"message":"large counts need mode B"`,
		`"x-kubernetes-group-version-kind":[{"group":"example.com","kind":"Widget","version":"v1"}]`,
		`"/apis/example.com/v1/widgets"`, `"com.example.v1.WidgetList"`,
	} {
		if !strings.Contains(string(data), want) {
			t.Errorf("document lacks %s", want)
		}
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
}

func TestFirstCRDWinsForTheSameKind(t *testing.T) {
	a := parseFile(t, "crd/widget-and-instance.yaml")
	b := parseFile(t, "crd/widget-crd.yaml")
	docs, _ := Documents(append(a, b...))
	if strings.Contains(string(mustMarshal(t, docs["example.com/v1"])), "retriesMissing") {
		t.Error("the second CRD of the same kind was used")
	}
	docs, _ = Documents(append(b, a...))
	if !strings.Contains(string(mustMarshal(t, docs["example.com/v1"])), "retriesMissing") {
		t.Error("the first CRD of the same kind was not used")
	}
}

func mustMarshal(t *testing.T, doc map[string]any) []byte {
	t.Helper()
	data, err := Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestComponentName(t *testing.T) {
	for in, want := range map[string]string{
		"example.com":              "com.example.v1.Widget",
		"cert-manager.io":          "io.cert-manager.v1.Widget",
		"monitoring.coreos.com":    "com.coreos.monitoring.v1.Widget",
		"k8s.cni.cncf.io":          "io.cncf.cni.k8s.v1.Widget",
		"singlelabel":              "singlelabel.v1.Widget",
		"helm.cattle.io":           "io.cattle.helm.v1.Widget",
		"networking.example.local": "local.example.networking.v1.Widget",
	} {
		if got := ComponentName(in, "v1", "Widget"); got != want {
			t.Errorf("ComponentName(%q) = %q, want %q", in, got, want)
		}
	}
}

// The embedded ObjectMeta is a copy of the cluster's: a document that has
// its own ObjectMeta keeps it, and the copy equals the recorded one.
func TestEmbeddedObjectMetaMatchesTheRecordedDocument(t *testing.T) {
	var recorded struct {
		Components struct {
			Schemas map[string]json.RawMessage `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(readFile(t, "openapi/v1.json"), &recorded); err != nil {
		t.Fatal(err)
	}
	var embedded map[string]json.RawMessage
	if err := json.Unmarshal(objectMetaJSON, &embedded); err != nil {
		t.Fatal(err)
	}
	if _, ok := embedded[objectMetaComponent]; !ok {
		t.Fatal("no ObjectMeta in the embedded copy")
	}
	for name, got := range embedded {
		want, ok := recorded.Components.Schemas[name]
		if !ok {
			t.Errorf("%s is not in testdata/openapi/v1.json", name)
			continue
		}
		var a, b any
		_ = json.Unmarshal(got, &a)
		_ = json.Unmarshal(want, &b)
		if fmt.Sprint(a) != fmt.Sprint(b) {
			t.Errorf("%s differs from testdata/openapi/v1.json", name)
		}
	}
}

func TestAddObjectMetaKeepsTheClusters(t *testing.T) {
	doc := map[string]any{"components": map[string]any{"schemas": map[string]any{objectMetaComponent: map[string]any{"type": "object", "description": "cluster"}}}}
	if err := AddObjectMeta(doc); err != nil {
		t.Fatal(err)
	}
	schemas := doc["components"].(map[string]any)["schemas"].(map[string]any)
	if got := schemas[objectMetaComponent].(map[string]any)["description"]; got != "cluster" || len(schemas) != 1 {
		t.Errorf("the cluster's ObjectMeta was replaced: %v (%d components)", got, len(schemas))
	}
	empty := map[string]any{}
	if err := AddObjectMeta(empty); err != nil {
		t.Fatal(err)
	}
	if got := len(empty["components"].(map[string]any)["schemas"].(map[string]any)); got != 5 {
		t.Errorf("%d components added, want 5", got)
	}
}
