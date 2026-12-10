package tree

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/ninlil/kubectl-curio/internal/schema"
)

func load(t *testing.T, file, group, version, kind string) (*schema.Document, schema.Field) {
	t.Helper()
	doc, err := schema.FixtureLoader("../../testdata/openapi/"+file, 0)(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	root, ok := doc.Lookup(group, version, kind)
	if !ok {
		t.Fatalf("%s %s not found", group, kind)
	}
	return doc, root
}

func deployment(t *testing.T) *Tree {
	t.Helper()
	doc, root := load(t, "apps-v1.json", "apps", "v1", "Deployment")
	return New(doc, root, schema.OrderConventional)
}

func paths(t *Tree) []string {
	var out []string
	for _, r := range t.Rows() {
		out = append(out, joinPath(r.Path))
	}
	return out
}

func joinPath(p []string) string {
	s := ""
	for i, seg := range p {
		if i > 0 {
			s += "."
		}
		s += seg
	}
	return s
}

func moveTo(t *testing.T, tr *Tree, path string) {
	t.Helper()
	for i, r := range tr.Rows() {
		if joinPath(r.Path) == path {
			tr.MoveTo(i)
			return
		}
	}
	t.Fatalf("row %q not visible in %v", path, paths(tr))
}

func TestNewShowsTheRootsFields(t *testing.T) {
	tr := deployment(t)
	want := []string{"", "apiVersion", "kind", "metadata", "spec", "status"}
	if got := paths(tr); !reflect.DeepEqual(got, want) {
		t.Fatalf("rows = %v", got)
	}
	root := tr.Rows()[0]
	if root.Depth != 0 || !root.Expanded || root.Field.Name != "Deployment" {
		t.Errorf("root = %+v", root)
	}
	if tr.Cursor() != 0 || tr.Selected().Field.Name != "Deployment" {
		t.Errorf("cursor = %d", tr.Cursor())
	}
}

func TestSetOrderKeepsSelectionAndExpansion(t *testing.T) {
	tr := deployment(t)
	moveTo(t, tr, "metadata")
	tr.Expand()
	below := func() []string { return paths(tr)[4:8] }
	if got, want := below(), []string{"metadata.name", "metadata.namespace", "metadata.labels", "metadata.annotations"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("conventional rows below metadata = %v, want %v", got, want)
	}
	moveTo(t, tr, "metadata.labels")

	tr.SetOrder(schema.OrderAlpha)
	if tr.Order() != schema.OrderAlpha {
		t.Fatalf("order = %v", tr.Order())
	}
	if got, want := below()[:2], []string{"metadata.annotations", "metadata.creationTimestamp"}; !reflect.DeepEqual(got, want) {
		t.Errorf("alpha rows below metadata = %v, want %v", got, want)
	}
	if got := joinPath(tr.Selected().Path); got != "metadata.labels" {
		t.Errorf("selected = %q, want metadata.labels", got)
	}
	if !tr.Rows()[3].Expanded {
		t.Error("metadata should stay expanded")
	}
	if got, want := paths(tr)[:4], []string{"", "apiVersion", "kind", "metadata"}; !reflect.DeepEqual(got, want) {
		t.Errorf("alpha root rows = %v, want %v", got, want)
	}
}

func TestFileOrderBrowsesConventionally(t *testing.T) {
	doc, root := load(t, "apps-v1.json", "apps", "v1", "Deployment")
	tr := New(doc, root, schema.OrderFile)
	if tr.Order() != schema.OrderConventional {
		t.Errorf("order = %v, want conventional", tr.Order())
	}
	tr.SetOrder(schema.OrderFile)
	if tr.Order() != schema.OrderConventional {
		t.Errorf("order after SetOrder(file) = %v, want conventional", tr.Order())
	}
}

func TestExpandAndCollapseKeepTheSelection(t *testing.T) {
	tr := deployment(t)
	moveTo(t, tr, "spec")
	if !tr.Expand() {
		t.Fatal("spec should expand")
	}
	if tr.Selected().Path[0] != "spec" || !tr.Selected().Expanded {
		t.Fatalf("selected = %+v", tr.Selected())
	}
	n := len(tr.Rows())
	if n <= 6 {
		t.Fatalf("rows = %d", n)
	}
	if tr.Expand() {
		t.Error("an open node does not expand again")
	}

	moveTo(t, tr, "spec.template")
	tr.Expand()
	moveTo(t, tr, "spec")
	tr.Collapse()
	if got := len(tr.Rows()); got != 6 {
		t.Errorf("rows after collapse = %d", got)
	}
	if tr.Selected().Field.Name != "spec" || tr.Selected().Expanded {
		t.Errorf("selected = %+v", tr.Selected())
	}

	// The state of the inner node is remembered.
	tr.Expand()
	moveTo(t, tr, "spec.template")
	if !tr.Selected().Expanded {
		t.Error("spec.template should still be open")
	}
}

func TestCollapseOnAClosedNodeSelectsTheParent(t *testing.T) {
	tr := deployment(t)
	moveTo(t, tr, "spec")
	tr.Expand()
	moveTo(t, tr, "spec.replicas") // a scalar
	tr.Collapse()
	if got := joinPath(tr.Selected().Path); got != "spec" {
		t.Fatalf("selected = %q", got)
	}
	tr.Collapse() // spec is open: closes it
	tr.Collapse() // closed: parent is the root
	if tr.Cursor() != 0 {
		t.Errorf("cursor = %d", tr.Cursor())
	}
	tr.Collapse() // the root has no parent and stays open
	if tr.Cursor() != 0 || !tr.Rows()[0].Expanded || len(tr.Rows()) != 6 {
		t.Errorf("rows = %v cursor = %d", paths(tr), tr.Cursor())
	}
}

func TestToggleAndMoveAreClamped(t *testing.T) {
	tr := deployment(t)
	moveTo(t, tr, "spec")
	tr.Toggle()
	if !tr.Selected().Expanded {
		t.Fatal("toggle should open")
	}
	tr.Toggle()
	if tr.Selected().Expanded {
		t.Fatal("toggle should close")
	}
	tr.Move(-100)
	if tr.Cursor() != 0 {
		t.Errorf("cursor = %d", tr.Cursor())
	}
	tr.Move(100)
	if tr.Cursor() != len(tr.Rows())-1 {
		t.Errorf("cursor = %d", tr.Cursor())
	}
}

func TestExpandAllOpensTheSubtree(t *testing.T) {
	tr := deployment(t)
	moveTo(t, tr, "spec")
	if truncated := tr.ExpandAll(); truncated {
		t.Fatal("the Deployment spec fits in the limit")
	}
	if got := joinPath(tr.Selected().Path); got != "spec" {
		t.Fatalf("selected = %q", got)
	}
	visible := map[string]bool{}
	for _, p := range paths(tr) {
		visible[p] = true
	}
	for _, p := range []string{"spec.template.spec.containers", "spec.template.spec.containers.image", "spec.selector.matchLabels"} {
		if !visible[p] {
			t.Errorf("%s should be visible after expand all", p)
		}
	}
	if visible["status.conditions"] {
		t.Error("siblings of the selection stay closed")
	}
}

func TestExpandAllTerminatesOnRecursiveTypes(t *testing.T) {
	doc, root := load(t, "apiextensions-v1.json", "apiextensions.k8s.io", "v1", "CustomResourceDefinition")
	tr := New(doc, root, schema.OrderConventional)
	truncated := tr.ExpandAll()
	if len(tr.Rows()) == 0 {
		t.Fatal("no rows")
	}
	var cycles int
	for _, r := range tr.Rows() {
		if r.Field.Cycle {
			cycles++
			if r.Expanded || r.Expandable() {
				t.Fatalf("cycle marker %v must stay closed", r.Path)
			}
		}
	}
	if cycles == 0 && !truncated {
		t.Error("expected a cycle marker in the expanded CRD schema")
	}
}

func TestOpenAtSelectsTheFieldWithAncestorsExpanded(t *testing.T) {
	tr := deployment(t)
	if err := tr.OpenAt([]string{"spec", "template", "spec", "containers"}); err != nil {
		t.Fatal(err)
	}
	sel := tr.Selected()
	if got := joinPath(sel.Path); got != "spec.template.spec.containers" || !sel.Expanded {
		t.Fatalf("selected = %q expanded=%v", got, sel.Expanded)
	}
	visible := paths(tr)
	for _, p := range []string{"spec.template", "spec.template.spec", "spec.template.spec.containers.image"} {
		if !contains(visible, p) {
			t.Errorf("%s not visible: %v", p, visible)
		}
	}
	if contains(visible, "status.conditions") {
		t.Error("unrelated nodes stay closed")
	}
}

func TestOpenAtIgnoresCaseAndEmptyPathSelectsTheRoot(t *testing.T) {
	tr := deployment(t)
	if err := tr.OpenAt([]string{"SPEC", "Replicas"}); err != nil {
		t.Fatal(err)
	}
	if got := joinPath(tr.Selected().Path); got != "spec.replicas" {
		t.Fatalf("selected = %q", got)
	}
	if err := tr.OpenAt(nil); err != nil || tr.Cursor() != 0 {
		t.Fatalf("root: %v cursor=%d", err, tr.Cursor())
	}
}

func TestOpenAtFailureLeavesTheTreeUnchanged(t *testing.T) {
	tr := deployment(t)
	before := paths(tr)
	err := tr.OpenAt([]string{"spec", "templat"})
	var pe *schema.PathError
	if !errors.As(err, &pe) {
		t.Fatalf("err = %v", err)
	}
	if !reflect.DeepEqual(paths(tr), before) || tr.Cursor() != 0 {
		t.Errorf("tree changed: %v", paths(tr))
	}
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
