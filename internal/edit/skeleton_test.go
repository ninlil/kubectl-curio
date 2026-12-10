package edit

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ninlil/kubectl-curio/internal/schema"
	"github.com/ninlil/kubectl-curio/internal/validate"
)

func loadSchema(t *testing.T, file string) *schema.Document {
	t.Helper()
	data, err := os.ReadFile(file) //nolint:gosec // test fixture path
	if err != nil {
		t.Fatal(err)
	}
	doc, err := schema.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// twoGroups has a kind without schema and one kind in two groups.
const twoGroups = `{"paths": {}, "components": {"schemas": {
  "io.a.v1.Thing": {"type": "object", "x-kubernetes-group-version-kind": [{"group": "a.example", "version": "v1", "kind": "Thing"}],
    "properties": {"apiVersion": {"type": "string"}, "kind": {"type": "string"}, "metadata": {"type": "object"}, "spec": {"type": "object", "properties": {"a": {"type": "string"}}}}},
  "io.b.v1.Thing": {"type": "object", "x-kubernetes-group-version-kind": [{"group": "b.example", "version": "v1", "kind": "Thing"}],
    "required": ["data"],
    "properties": {"apiVersion": {"type": "string"}, "kind": {"type": "string"}, "metadata": {"type": "object"}, "data": {"type": "object", "properties": {"b": {"type": "string"}}}}},
  "io.a.v1.Empty": {"type": "object", "x-kubernetes-group-version-kind": [{"group": "a.example", "version": "v1", "kind": "Empty"}],
    "x-kubernetes-preserve-unknown-fields": true,
    "properties": {"apiVersion": {"type": "string"}, "kind": {"type": "string"}, "metadata": {"type": "object"}}}
}}}`

func TestSkeletonGoldens(t *testing.T) {
	tests := []struct {
		schema, apiVersion, kind, golden string
	}{
		{schemaFixture, "apps/v1", "Deployment", "skeleton-deployment.golden.yaml"},
		{coreSchema, "v1", "ConfigMap", "skeleton-configmap.golden.yaml"},
		{"../../testdata/openapi/crd-constraints.json", "example.com/v1", "Widget", "skeleton-widget.golden.yaml"},
	}
	for _, tt := range tests {
		text, err := SkeletonText(loadSchema(t, tt.schema), tt.apiVersion, tt.kind)
		if err != nil {
			t.Fatal(err)
		}
		wantGolden(t, []byte(text), tt.golden)
	}

	doc, err := schema.Parse([]byte(twoGroups))
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct{ apiVersion, kind, want string }{
		{"a.example/v1", "Empty", "apiVersion: a.example/v1\nkind: Empty\nmetadata: {}\n"},
		{"a.example/v1", "Thing", "apiVersion: a.example/v1\nkind: Thing\nmetadata: {}\nspec: {}\n"},
		{"b.example/v1", "Thing", "apiVersion: b.example/v1\nkind: Thing\nmetadata: {}\ndata: {}\n"},
	} {
		if got, err := SkeletonText(doc, tt.apiVersion, tt.kind); err != nil || got != tt.want {
			t.Errorf("%s %s: %v\n%s", tt.apiVersion, tt.kind, err, got)
		}
	}
	var be *BindError
	if _, err := SkeletonText(doc, "a.example/v2", "Thing"); !errors.As(err, &be) || err.Error() != "the schema of a.example/v2 has no kind Thing" {
		t.Errorf("unknown kind: %v", err)
	}
}

func TestSkeletonProblems(t *testing.T) {
	w, err := NewSkeleton("new.yaml", loadSchema(t, schemaFixture), "apps/v1", "Deployment")
	if err != nil {
		t.Fatal(err)
	}
	if !w.New() || !w.Dirty() || w.QuitState() != QuitUnsaved {
		t.Error("a new file is dirty until saved")
	}
	rules := map[string]validate.Severity{}
	for _, p := range w.Current().Session().Problems() {
		rules[p.Rule+" "+strings.Join(p.Path, ".")] = p.Severity
	}
	for k, sev := range map[string]validate.Severity{
		"required spec.selector":        validate.SeverityError,
		"required spec.template":        validate.SeverityError,
		"k8s/object-name metadata.name": validate.SeverityWarning,
	} {
		if got, ok := rules[k]; !ok || got != sev {
			t.Errorf("%s: %v %v; problems %v", k, got, ok, rules)
		}
	}
}

func TestNewFileSave(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "new.yaml")
	doc := loadSchema(t, coreSchema)
	w, err := NewSkeleton(path, doc, "v1", "ConfigMap")
	if err != nil {
		t.Fatal(err)
	}
	if changed, err := w.DiskCheck().Changed(); changed || err != nil {
		t.Errorf("a missing new file is unchanged: %v %v", changed, err)
	}
	commitAt(t, w.Current().Session(), "metadata.name", "web")
	if err := w.Save(SaveOptions{}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path) //nolint:gosec // temporary file
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: web\n" {
		t.Errorf("saved:\n%s", got)
	}
	if st, _ := os.Stat(path); st.Mode().Perm() != 0o644 {
		t.Errorf("mode %v", st.Mode().Perm())
	}
	if w.New() || w.Dirty() {
		t.Error("saved: no longer new")
	}

	// created meanwhile: the overwrite question
	other := filepath.Join(dir, "other.yaml")
	w2, _ := NewSkeleton(other, doc, "v1", "ConfigMap")
	if err := os.WriteFile(other, []byte("x: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if changed, _ := w2.DiskCheck().Changed(); !changed {
		t.Error("a file created meanwhile is a change on disk")
	}
	if err := w2.Save(SaveOptions{}); !errors.Is(err, ErrChangedOnDisk) {
		t.Errorf("save over it: %v", err)
	}

	w3, _ := NewSkeleton(filepath.Join(dir, "no", "new.yaml"), doc, "v1", "ConfigMap")
	if err := w3.Save(SaveOptions{}); err == nil || err.Error() != "directory "+filepath.Join(dir, "no")+" does not exist" {
		t.Errorf("missing directory: %v", err)
	}
	w4, _ := NewSkeleton(dir, doc, "v1", "ConfigMap")
	if err := w4.Save(SaveOptions{Overwrite: true}); err == nil || !strings.Contains(err.Error(), "is a directory") {
		t.Errorf("a directory: %v", err)
	}
}

func TestSaveAs(t *testing.T) {
	dir := t.TempDir()
	path := copyFixture(t, "indent4.yaml", 0o600)
	w := openBound(t, path, schemaFixture)
	target := filepath.Join(dir, "copy.yaml")

	if changed, _ := w.DiskCheckAt(target).Changed(); changed {
		t.Error("a missing target is no change")
	}
	job, err := w.PrepareSaveAs(target, SaveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := job.Write(); err != nil {
		t.Fatal(err)
	}
	w.FinishSave(job)
	if w.Path() != target || w.Dirty() {
		t.Errorf("path %s dirty %v", w.Path(), w.Dirty())
	}
	orig, _ := os.ReadFile(path)     //nolint:gosec // temporary file
	copied, _ := os.ReadFile(target) //nolint:gosec // temporary file
	if string(orig) != string(copied) {
		t.Error("unchanged documents are written raw")
	}

	if changed, _ := w.DiskCheckAt(path).Changed(); !changed {
		t.Error("an existing target is a change")
	}
	if _, err := w.PrepareSaveAs(filepath.Join(dir, "x.json"), SaveOptions{}); !errors.Is(err, ErrJSON) {
		t.Errorf("json target: %v", err)
	}
}
