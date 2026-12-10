package schema

import (
	"context"
	"reflect"
	"testing"
	"time"
)

func loadFixture(t *testing.T) *Document {
	t.Helper()
	doc, err := FixtureLoader("../../testdata/openapi/apps-v1.json", 0)(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func names(fs []Field) []string {
	out := make([]string, len(fs))
	for i, f := range fs {
		out[i] = f.Name
	}
	return out
}

func find(t *testing.T, fs []Field, name string) Field {
	t.Helper()
	for _, f := range fs {
		if f.Name == name {
			return f
		}
	}
	t.Fatalf("field %q not found in %v", name, names(fs))
	return Field{}
}

func TestResources(t *testing.T) {
	doc := loadFixture(t)
	var got []string
	for _, r := range doc.Resources() {
		got = append(got, r.Name)
	}
	want := []string{"controllerrevisions", "daemonsets", "deployments", "replicasets", "statefulsets"}
	if len(got) != len(want) {
		t.Fatalf("resources = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("resources = %v, want %v", got, want)
		}
	}
}

func TestLazyChildren(t *testing.T) {
	doc := loadFixture(t)
	dep := doc.Resources()[2]
	root := doc.RootField(dep)

	top := doc.Children(root)
	spec := find(t, top, "spec")
	if spec.Type != "DeploymentSpec" || !spec.Expandable() {
		t.Fatalf("spec = %q expandable=%v", spec.Type, spec.Expandable())
	}
	if spec.Description == "" {
		t.Error("spec lost its field-level description")
	}

	specChildren := doc.Children(spec)
	if !find(t, specChildren, "selector").Required || !find(t, specChildren, "template").Required {
		t.Error("selector and template should be required")
	}
	if find(t, specChildren, "replicas").Expandable() {
		t.Error("replicas is a scalar")
	}

	tmpl := doc.Children(find(t, specChildren, "template"))
	podSpec := find(t, tmpl, "spec")
	containers := find(t, doc.Children(podSpec), "containers")
	if containers.Type != "[]Container" || !containers.Expandable() {
		t.Fatalf("containers = %q expandable=%v", containers.Type, containers.Expandable())
	}
	if _, ok := containers.Extensions["x-kubernetes-patch-merge-key"]; !ok {
		t.Errorf("containers extensions = %v", containers.Extensions)
	}
	if labels := find(t, doc.Children(find(t, top, "metadata")), "labels"); labels.Type != "map[string]string" || labels.Expandable() {
		t.Errorf("labels = %q expandable=%v", labels.Type, labels.Expandable())
	}
}

func TestCycleIsNotExpanded(t *testing.T) {
	doc, err := Parse([]byte(`{
	  "paths": {"/apis/x/v1/nodes": {"get": {"x-kubernetes-action": "list",
	    "responses": {"200": {"content": {"application/json": {"schema": {"$ref": "#/components/schemas/x.v1.NodeList"}}}}}}}},
	  "components": {"schemas": {
	    "x.v1.Node": {"type": "object", "properties": {
	      "next": {"allOf": [{"$ref": "#/components/schemas/x.v1.Node"}]}}},
	    "x.v1.NodeList": {"type": "object"}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	next := doc.Children(doc.RootField(doc.Resources()[0]))[0]
	if !next.Cycle || next.Expandable() || len(doc.Children(next)) != 0 {
		t.Fatalf("next = %+v, want cycle marker", next)
	}
}

func TestFixtureLoaderHonoursContext(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if _, err := FixtureLoader("unused", time.Minute)(ctx); err == nil {
		t.Fatal("expected context error")
	}
}

func TestRecordedFixturesParse(t *testing.T) {
	tests := []struct {
		file     string
		resource string // a plural that must be listed
	}{
		{"apps-v1.json", "deployments"},
		{"v1.json", "nodes"},
		{"apiextensions-v1.json", "customresourcedefinitions"},
		{"crd-helm-cattle-io-v1.json", "helmcharts"},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			doc, err := FixtureLoader("../../testdata/openapi/"+tt.file, 0)(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range doc.Resources() {
				if r.Name == tt.resource {
					return
				}
			}
			t.Fatalf("%s not listed in %s", tt.resource, tt.file)
		})
	}
}

func TestLookupByGroupVersionKind(t *testing.T) {
	tests := []struct {
		file                 string
		group, version, kind string
		component            string
		field                string // a child the root must have
	}{
		{"apps-v1.json", "apps", "v1", "Deployment", "io.k8s.api.apps.v1.Deployment", "spec"},
		{"v1.json", "", "v1", "Node", "io.k8s.api.core.v1.Node", "status"},
		{"v1.json", "", "v1", "Pod", "io.k8s.api.core.v1.Pod", "spec"},
		{"crd-helm-cattle-io-v1.json", "helm.cattle.io", "v1", "HelmChart", "io.cattle.helm.v1.HelmChart", "spec"},
	}
	for _, tt := range tests {
		t.Run(tt.kind, func(t *testing.T) {
			doc, err := FixtureLoader("../../testdata/openapi/"+tt.file, 0)(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			root, ok := doc.Lookup(tt.group, tt.version, tt.kind)
			if !ok {
				t.Fatalf("%s/%s %s not found", tt.group, tt.version, tt.kind)
			}
			if root.Name != tt.kind || root.Component != tt.component || root.Description == "" {
				t.Errorf("root = %q %q desc=%q", root.Name, root.Component, root.Description)
			}
			find(t, doc.Children(root), tt.field)
		})
	}

	doc := loadFixture(t)
	if _, ok := doc.Lookup("apps", "v1", "Nope"); ok {
		t.Error("unknown kind must not be found")
	}
	if _, ok := doc.Lookup("", "v1", "Deployment"); ok {
		t.Error("the group is part of the key")
	}
}

const crdDoc = `{
  "paths": {},
  "components": {"schemas": {
    "io.example.v1.Widget": {
      "description": "A widget.",
      "type": "object",
      "x-kubernetes-group-version-kind": [{"group": "example.io", "version": "v1", "kind": "Widget"}],
      "properties": {
        "apiVersion": {"type": "string"},
        "kind": {"type": "string"},
        "spec": {"type": "object", "properties": {
          "port": {"x-kubernetes-int-or-string": true, "anyOf": [{"type": "integer"}, {"type": "string"}]},
          "ports": {"type": "array", "items": {"x-kubernetes-int-or-string": true, "anyOf": [{"type": "integer"}, {"type": "string"}]}},
          "anything": {"type": "object", "x-kubernetes-preserve-unknown-fields": true},
          "template": {"type": "object", "x-kubernetes-embedded-resource": true, "x-kubernetes-preserve-unknown-fields": true},
          "labels": {"type": "object", "additionalProperties": true},
          "plain": {"type": "object"},
          "untyped": {}
        }}
      }
    },
    "io.example.v1.Empty": {
      "type": "object",
      "x-kubernetes-group-version-kind": [{"group": "example.io", "version": "v1", "kind": "Empty"}],
      "x-kubernetes-preserve-unknown-fields": true,
      "properties": {"apiVersion": {"type": "string"}, "kind": {"type": "string"}, "metadata": {"type": "object"}}
    }
  }}
}`

func TestCRDAnnotationsAndTypes(t *testing.T) {
	doc, err := Parse([]byte(crdDoc))
	if err != nil {
		t.Fatal(err)
	}
	root, _ := doc.Lookup("example.io", "v1", "Widget")
	if root.NoSchema {
		t.Error("Widget has a spec and must not be marked NoSchema")
	}

	specField := find(t, doc.Children(root), "spec")
	kids := doc.Children(specField)
	tests := []struct {
		name   string
		typ    string
		notes  []string
		format string
	}{
		{"port", "IntOrString", []string{"int-or-string"}, "int-or-string"},
		{"ports", "[]IntOrString", []string{"int-or-string"}, "int-or-string"},
		{"anything", "Object", []string{"preserve-unknown-fields"}, ""},
		{"template", "Object", []string{"preserve-unknown-fields", "embedded-resource"}, ""},
		{"labels", "map[string]any", nil, ""},
		{"plain", "Object", nil, ""},
		{"untyped", "any", nil, ""},
	}
	for _, tt := range tests {
		f := find(t, kids, tt.name)
		if f.Type != tt.typ || !reflect.DeepEqual(f.Notes, tt.notes) || (tt.format != "" && f.Format != tt.format) {
			t.Errorf("%s: type=%q notes=%v format=%q, want %q %v %q", tt.name, f.Type, f.Notes, f.Format, tt.typ, tt.notes, tt.format)
		}
	}
	if f := find(t, kids, "port"); f.Base != "string" || f.Format != "int-or-string" {
		t.Error("an inlined int-or-string must be classified like the built-in one")
	}
}

func TestNoSchemaWhenOnlyTheEnvelopeIsDescribed(t *testing.T) {
	doc, err := Parse([]byte(crdDoc))
	if err != nil {
		t.Fatal(err)
	}
	root, ok := doc.Lookup("example.io", "v1", "Empty")
	if !ok || !root.NoSchema {
		t.Fatalf("Empty root = %+v ok=%v", root, ok)
	}
	if !reflect.DeepEqual(root.Notes, []string{"preserve-unknown-fields"}) {
		t.Errorf("notes = %v", root.Notes)
	}

	helm, err := FixtureLoader("../../testdata/openapi/crd-helm-cattle-io-v1.json", 0)(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if hc, _ := helm.Lookup("helm.cattle.io", "v1", "HelmChart"); hc.NoSchema {
		t.Error("HelmChart has a spec")
	}
}

// expandAll visits the whole tree below f; a recursive type must end in a
// cycle marker, otherwise the walk would not terminate.
func expandAll(doc *Document, f Field, visited *int, cycles map[string]bool) {
	*visited++
	if *visited > 200000 {
		return
	}
	if f.Cycle {
		cycles[f.Component] = true
	}
	for _, c := range doc.Children(f) {
		expandAll(doc, c, visited, cycles)
	}
}

func TestRecursiveTypeEndsInCycleMarker(t *testing.T) {
	doc, err := FixtureLoader("../../testdata/openapi/apiextensions-v1.json", 0)(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	root, _ := doc.Lookup("apiextensions.k8s.io", "v1", "CustomResourceDefinition")
	chain, err := doc.Walk(root, []string{"spec", "versions", "schema", "openAPIV3Schema"})
	if err != nil {
		t.Fatal(err)
	}
	props := chain[len(chain)-1]
	if props.Component != "io.k8s.apiextensions-apiserver.pkg.apis.apiextensions.v1.JSONSchemaProps" {
		t.Fatalf("openAPIV3Schema = %+v", props)
	}

	// The first JSONSchemaProps is expanded; its recursive fields are markers.
	kids := doc.Children(props)
	for _, name := range []string{"properties", "allOf", "not"} {
		c := find(t, kids, name)
		if !c.Cycle || c.Expandable() || len(doc.Children(c)) != 0 {
			t.Errorf("%s = %q cycle=%v expandable=%v", name, c.Type, c.Cycle, c.Expandable())
		}
	}
	if find(t, kids, "type").Cycle {
		t.Error("scalars are never cycle markers")
	}

	var visited int
	cycles := map[string]bool{}
	expandAll(doc, root, &visited, cycles)
	if visited >= 200000 {
		t.Fatal("expansion did not terminate")
	}
	if !cycles[props.Component] {
		t.Errorf("cycles = %v", cycles)
	}
}
