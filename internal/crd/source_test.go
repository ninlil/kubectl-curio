package crd

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/ninlil/kubectl-curio/internal/cluster"
	"github.com/ninlil/kubectl-curio/internal/schema"
)

// withoutWidgets is the fixture source of a cluster that does not serve example.com/v1.
func withoutWidgets() cluster.Source {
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

func fieldNames(t *testing.T, src cluster.Source, gv, group, version, kind string) (*schema.Document, []string) {
	t.Helper()
	data, err := src.OpenAPI(context.Background(), gv)
	if err != nil {
		t.Fatalf("OpenAPI(%s): %v", gv, err)
	}
	doc, err := schema.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	root, ok := doc.Lookup(group, version, kind)
	if !ok {
		t.Fatalf("%s: no kind %s", gv, kind)
	}
	var names []string
	for _, c := range doc.Children(root) {
		if c.Name == "spec" {
			for _, k := range doc.Children(c) {
				names = append(names, k.Name)
			}
		}
	}
	return doc, names
}

// TEST-E5-009
func TestSourceMergesWithTheClusterDocument(t *testing.T) {
	const gizmo = `apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata: {name: gizmos.apps}
spec:
  group: apps
  names: {kind: Gizmo, plural: gizmos}
  scope: Namespaced
  versions:
  - name: v1
    schema:
      openAPIV3Schema:
        type: object
        properties:
          spec: {type: object, properties: {size: {type: integer}}}
`
	crds, err := Parse(strings.NewReader(gizmo))
	if err != nil {
		t.Fatal(err)
	}
	src := NewSource(cluster.NewFixture(testdata), crds)
	data, err := src.OpenAPI(context.Background(), "apps/v1")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := schema.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]bool{}
	for _, r := range doc.Resources() {
		kinds[r.Kind] = true
	}
	if !kinds["Deployment"] || !kinds["StatefulSet"] || !kinds["Gizmo"] {
		t.Errorf("resources of the merged document: %v", kinds)
	}
	f, _ := doc.Lookup("apps", "v1", "Deployment")
	for _, c := range doc.Children(f) {
		if c.Name == "metadata" && !c.Expandable() {
			t.Error("the cluster's ObjectMeta is lost")
		}
	}
}

func TestSourcePrecedence(t *testing.T) {
	schemaFile := parseFile(t, "crd/widget-crd.yaml")
	fileCRD := parseFile(t, "crd/widget-and-instance.yaml")
	gv := "example.com/v1"

	_, names := fieldNames(t, NewSource(cluster.NewFixture(testdata)), gv, "example.com", "v1", "Widget")
	if !slices.Contains(names, "retriesMissing") || !slices.Contains(names, "ratio") {
		t.Fatalf("the cluster's Widget: %v", names)
	}

	// the CRD of the file wins over the cluster
	file := NewSource(cluster.NewFixture(testdata))
	file.SetFile(fileCRD)
	_, names = fieldNames(t, file, gv, "example.com", "v1", "Widget")
	if slices.Contains(names, "retriesMissing") || !slices.Contains(names, "count") {
		t.Errorf("the file's Widget does not win over the cluster: %v", names)
	}

	// a --schema CRD wins over the one of the file
	both := NewSource(cluster.NewFixture(testdata), schemaFile)
	both.SetFile(fileCRD)
	_, names = fieldNames(t, both, gv, "example.com", "v1", "Widget")
	if !slices.Contains(names, "retriesMissing") || !slices.Contains(names, "ratio") {
		t.Errorf("--schema does not win over the file: %v", names)
	}

	// the other kinds of the cluster stay
	data, _ := file.OpenAPI(context.Background(), gv)
	doc, _ := schema.Parse(data)
	if _, ok := doc.Lookup("example.com", "v1", "WidgetList"); !ok {
		t.Error("the list type of the document is gone")
	}
}

func TestSourceServesAGroupVersionTheClusterDoesNot(t *testing.T) {
	crds := parseFile(t, "crd/gadget-and-instance.yaml")
	src := NewSource(cluster.NewFixture(testdata), crds)
	doc, names := fieldNames(t, src, "acme.example/v1", "acme.example", "v1", "Gadget")
	if !slices.Contains(names, "size") {
		t.Errorf("fields of Gadget: %v", names)
	}
	// ObjectMeta comes from the embedded copy
	root, _ := doc.Lookup("acme.example", "v1", "Gadget")
	for _, c := range doc.Children(root) {
		if c.Name == "metadata" && len(doc.Children(c)) < 5 {
			t.Errorf("metadata has %d fields", len(doc.Children(c)))
		}
	}

	// a cluster that cannot be reached does not matter for the CRD's kinds
	dead := errors.New("connection refused")
	src = NewSource(Unavailable(dead), crds)
	if _, names := fieldNames(t, src, "acme.example/v1", "acme.example", "v1", "Gadget"); !slices.Contains(names, "size") {
		t.Errorf("fields of Gadget without a cluster: %v", names)
	}
	// but another group-version fails as the base does
	if _, err := src.OpenAPI(context.Background(), "apps/v1"); !errors.Is(err, dead) {
		t.Errorf("OpenAPI(apps/v1) = %v, want the base's error", err)
	}
	if _, err := NewSource(cluster.NewFixture(testdata), crds).OpenAPI(context.Background(), "nope.example/v1"); !errors.Is(err, cluster.ErrNotServed) {
		t.Errorf("an unknown group-version: %v", err)
	}
}

func TestSourceFileCRDWorksWhereTheClusterDoesNotServeTheGroup(t *testing.T) {
	src := NewSource(withoutWidgets())
	if _, err := src.OpenAPI(context.Background(), "example.com/v1"); !errors.Is(err, cluster.ErrNotServed) {
		t.Fatalf("setup: %v", err)
	}
	src.SetFile(parseFile(t, "crd/widget-and-instance.yaml"))
	if _, names := fieldNames(t, src, "example.com/v1", "example.com", "v1", "Widget"); !slices.Contains(names, "count") {
		t.Errorf("fields of Widget: %v", names)
	}
}

func TestSourceDiscover(t *testing.T) {
	ctx := context.Background()
	crds := parseFile(t, "crd/gadget-and-instance.yaml")
	d, _, err := NewSource(cluster.NewFixture(testdata), crds).Discover(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, r := range d.Resources {
		if r.Group == "acme.example" && r.Version == "v1" && r.Name == "gadgets" && r.Kind == "Gadget" && r.Namespaced && r.SingularName == "gadget" {
			found = true
		}
	}
	if !found {
		t.Error("the Gadget resource is not discovered")
	}
	if !slices.ContainsFunc(d.Groups, func(g cluster.APIGroup) bool { return g.Name == "acme.example" && g.PreferredVersion == "v1" }) {
		t.Error("the group of the CRD is not discovered")
	}
	base, _, _ := cluster.NewFixture(testdata).Discover(ctx)
	if len(d.Resources) != len(base.Resources)+1 {
		t.Errorf("%d resources, the cluster has %d", len(d.Resources), len(base.Resources))
	}

	// a CRD for a resource the cluster has replaces it
	widgets := NewSource(cluster.NewFixture(testdata), parseFile(t, "crd/widget-crd.yaml"))
	d, _, _ = widgets.Discover(ctx)
	n := 0
	for _, r := range d.Resources {
		if r.Group == "example.com" && r.Name == "widgets" {
			n++
			if len(r.ShortNames) != 1 || r.ShortNames[0] != "wg" {
				t.Errorf("the CRD's resource was not used: %+v", r)
			}
		}
	}
	if n != 1 {
		t.Errorf("%d widgets resources", n)
	}

	// a dead cluster with CRDs lists the CRDs; without CRDs it fails
	dead := errors.New("connection refused")
	d, _, err = NewSource(Unavailable(dead), crds).Discover(ctx)
	if err != nil || len(d.Resources) != 1 {
		t.Errorf("dead base with CRDs: %v, %d resources", err, len(d.Resources))
	}
	if _, _, err = NewSource(Unavailable(dead)).Discover(ctx); !errors.Is(err, dead) {
		t.Errorf("dead base without CRDs: %v", err)
	}
}

func TestSourceSetFileChangesTheDocuments(t *testing.T) {
	src := NewSource(withoutWidgets())
	if got := src.SetFile(parseFile(t, "crd/two-versions.yaml")); strings.Join(got, " ") != "example.com/v1 example.com/v2" {
		t.Errorf("changed = %v", got)
	}
	if _, names := fieldNames(t, src, "example.com/v2", "example.com", "v2", "Widget"); !slices.Contains(names, "color") {
		t.Errorf("v2 fields: %v", names)
	}
	if got := src.SetFile(parseFile(t, "crd/gadget-and-instance.yaml")); strings.Join(got, " ") != "acme.example/v1 example.com/v1 example.com/v2" {
		t.Errorf("changed = %v", got)
	}
	if _, err := src.OpenAPI(context.Background(), "example.com/v2"); !errors.Is(err, cluster.ErrNotServed) {
		t.Errorf("the old CRDs are still served: %v", err)
	}
}

func TestSourceWarnings(t *testing.T) {
	src := NewSource(withoutWidgets(), parseFile(t, "crd/no-schema.yaml"))
	if w := src.Warnings(); len(w) != 1 || !strings.Contains(w[0], "v2beta1") {
		t.Errorf("warnings = %q", w)
	}
	if src.Context() != "fixture" {
		t.Errorf("Context = %q", src.Context())
	}
}
