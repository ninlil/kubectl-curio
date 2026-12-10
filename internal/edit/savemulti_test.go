package edit

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// bindObjects binds every object that has a schema in the fixture loader.
func bindObjects(t *testing.T, w *Workspace) {
	t.Helper()
	load := fixtureLoader(t)
	for _, o := range w.Objects() {
		if o.State() == StateInvalid {
			continue
		}
		doc, err := load(context.Background(), o.APIVersion())
		if err != nil {
			o.SetInvalid(err.Error())
			continue
		}
		if err := o.Bind(doc); err != nil {
			t.Fatalf("binding %s: %v", o.Identity(), err)
		}
	}
}

func openMulti(t *testing.T, name string) *Workspace {
	t.Helper()
	w, err := Open(copyFixture(t, name, 0o600))
	if err != nil {
		t.Fatal(err)
	}
	bindObjects(t, w)
	return w
}

func readFixture(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("../../testdata/edit", name)) //nolint:gosec // test fixture path
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TEST-E4-003
func TestUnchangedFilesRoundTrip(t *testing.T) {
	for _, name := range []string{"multi.yaml", "multi-comments.yaml", "multi-mixed.yaml", "list-get.yaml", "list-mixed.yaml", "empty-docs.yaml"} {
		w := openMulti(t, name)
		if got := w.Bytes(); string(got) != readFixture(t, name) {
			t.Errorf("%s: unchanged bytes differ:\n%s", name, got)
		}
		if w.Dirty() {
			t.Errorf("%s is dirty after opening", name)
		}
	}
}

// TEST-E4-004
func TestSaveSeveralObjectsGoldens(t *testing.T) {
	tests := []struct {
		file, golden string
		changes      []struct {
			obj         int
			path, value string
		}
	}{
		{"multi.yaml", "multi.replicas.golden.yaml", []struct {
			obj         int
			path, value string
		}{{0, "spec.replicas", "3"}}},
		{"list-get.yaml", "list-get.replicas.golden.yaml", []struct {
			obj         int
			path, value string
		}{{0, "spec.replicas", "3"}}},
		{"list-get.yaml", "list-get.two-items.golden.yaml", []struct {
			obj         int
			path, value string
		}{{0, "spec.replicas", "3"}, {2, "metadata.name", "web-cfg"}}},
	}
	for _, tt := range tests {
		t.Run(tt.golden, func(t *testing.T) {
			w := openMulti(t, tt.file)
			for _, c := range tt.changes {
				commitAt(t, w.Objects()[c.obj].Session(), c.path, c.value)
			}
			wantGolden(t, w.Bytes(), tt.golden)
		})
	}

	// the documents that did not change are byte-identical
	w := openMulti(t, "multi.yaml")
	commitAt(t, w.Objects()[0].Session(), "spec.replicas", "3")
	orig := readFixture(t, "multi.yaml")
	_, rest, _ := strings.Cut(orig, "---\napiVersion: v1\nkind: Service")
	tail := "---\napiVersion: v1\nkind: Service" + rest
	if got := string(w.Bytes()); !strings.HasSuffix(got, tail) || strings.Contains(got, "replicas: 2") {
		t.Errorf("other documents changed:\n%s", got)
	}
}

func TestSaveKeepsInvalidObjectsRaw(t *testing.T) {
	w := openMulti(t, "multi-mixed.yaml")
	commitAt(t, w.Objects()[0].Session(), "metadata.name", "second")
	orig := readFixture(t, "multi-mixed.yaml")
	got := string(w.Bytes())
	_, rest, _ := strings.Cut(orig, "---\njust a scalar")
	if !strings.HasSuffix(got, "---\njust a scalar"+rest) || !strings.Contains(got, "name: second") {
		t.Errorf("raw documents not kept:\n%s", got)
	}

	l := openMulti(t, "list-mixed.yaml")
	commitAt(t, l.Objects()[0].Session(), "metadata.name", "second")
	out := string(l.Bytes())
	for _, want := range []string{"- just a scalar", "kind: List", "name: g1", "resourceVersion: \"\""} {
		if !strings.Contains(out, want) {
			t.Errorf("List lost %q:\n%s", want, out)
		}
	}
}

func TestSaveSeveralObjectsLineEndings(t *testing.T) {
	text := strings.ReplaceAll(readFixture(t, "multi.yaml"), "\n", "\r\n")
	w, err := ParseWorkspace("x.yaml", []byte(strings.TrimSuffix(text, "\r\n")))
	if err != nil {
		t.Fatal(err)
	}
	bindObjects(t, w)
	commitAt(t, w.Objects()[2].Session(), "metadata.name", "web-cfg")
	got := string(w.Bytes())
	if strings.Count(got, "\r\n") != strings.Count(got, "\n") || strings.HasSuffix(got, "\n") || !strings.HasSuffix(got, "mode: production") {
		t.Errorf("CRLF or final newline lost: %q", got[len(got)-40:])
	}
	head, _, _ := strings.Cut(text, "---\r\napiVersion: v1\r\nkind: ConfigMap")
	if !strings.HasPrefix(got, head) {
		t.Error("the unchanged documents were not kept as they were")
	}
}

func TestSaveTwiceKeepsSiblings(t *testing.T) {
	for _, name := range []string{"multi.yaml", "list-get.yaml"} {
		path := copyFixture(t, name, 0o600)
		w, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		bindObjects(t, w)
		commitAt(t, w.Objects()[0].Session(), "spec.replicas", "3")
		if err := w.Save(SaveOptions{}); err != nil {
			t.Fatal(err)
		}
		if w.Dirty() || w.Objects()[0].Dirty() {
			t.Errorf("%s: dirty after save", name)
		}
		if text := w.Objects()[0].Text(); !strings.Contains(text, "replicas: 3") {
			t.Errorf("%s: the saved object's text is stale:\n%s", name, text)
		}
		commitAt(t, w.Objects()[2].Session(), "metadata.name", "web-cfg")
		if !w.Dirty() || w.Objects()[0].Dirty() {
			t.Errorf("%s: only the ConfigMap is dirty", name)
		}
		if err := w.Save(SaveOptions{}); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(path) //nolint:gosec // temporary test file
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(data, []byte("replicas: 3")) || !bytes.Contains(data, []byte("name: web-cfg")) {
			t.Errorf("%s: both changes are kept:\n%s", name, data)
		}
		again, err := Open(path)
		if err != nil || again.Len() != 3 {
			t.Errorf("%s: the saved file reopens with 3 objects: %v", name, err)
		}
	}
}

func TestPlanSaveCountsErrorsOfAllObjects(t *testing.T) {
	w := openMulti(t, "multi.yaml")
	plan, err := w.PlanSave()
	if err != nil || plan.Errors != 0 {
		t.Fatalf("clean file: %+v %v", plan, err)
	}
	commitAt(t, w.Objects()[2].Session(), "metadata.name", "web-cfg")
	if plan, _ = w.PlanSave(); plan.Errors != 0 {
		t.Errorf("a change without errors: %+v", plan)
	}
	// an object that cannot be opened is one error, also when nothing else is wrong
	m := openMulti(t, "multi-mixed.yaml")
	if plan, _ = m.PlanSave(); plan.Errors != 4 {
		t.Errorf("multi-mixed.yaml: %d errors, want 4 (3 not objects, 1 without schema)", plan.Errors)
	}
}
