package edit

import (
	"bytes"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata/edit")

// copyFixture copies a file of testdata/edit into a temporary directory.
func copyFixture(t *testing.T, name string, mode os.FileMode) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("../../testdata/edit", name)) //nolint:gosec // test fixture path
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, mode); err != nil { //nolint:gosec // temporary test file
		t.Fatal(err)
	}
	return path
}

// openBound opens path and binds its object to the schema fixture.
func openBound(t *testing.T, path, schemaFile string) *Workspace {
	t.Helper()
	w, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Current().Bind(parseDoc(t, schemaFile)); err != nil {
		t.Fatal(err)
	}
	return w
}

func commitAt(t *testing.T, s *Session, path, text string) {
	t.Helper()
	if err := s.GoTo(strings.Split(path, ".")); err != nil {
		t.Fatal(err)
	}
	if err := s.Commit(text); err != nil {
		t.Fatal(err)
	}
}

func wantGolden(t *testing.T, got []byte, name string) {
	t.Helper()
	golden := filepath.Join("../../testdata/edit", name)
	if *update {
		if err := os.WriteFile(golden, got, 0o600); err != nil { //nolint:gosec // golden fixture
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden) //nolint:gosec // test fixture path
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs:\n%s", name, got)
	}
}

func TestSaveGoldens(t *testing.T) {
	tests := []struct {
		file, schema, path, value, golden string
	}{
		{"deployment-get.yaml", schemaFixture, "spec.replicas", "3", "deployment-get.replicas.golden.yaml"},
		{"indent4.yaml", schemaFixture, "spec.replicas", "5", "indent4.replicas.golden.yaml"},
		{"comments.yaml", schemaFixture, "spec.replicas", "4", "comments.replicas.golden.yaml"},
		{"empty-docs.yaml", "../../testdata/openapi/v1.json", "metadata.name", "other", "empty-docs.name.golden.yaml"},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			path := copyFixture(t, tt.file, 0o640)
			w := openBound(t, path, tt.schema)
			if w.Dirty() {
				t.Fatal("dirty before an edit")
			}
			commitAt(t, w.Current().Session(), tt.path, tt.value)
			if !w.Dirty() || w.QuitState() != QuitUnsaved {
				t.Fatal("not dirty after an edit")
			}
			if err := w.Save(SaveOptions{}); err != nil {
				t.Fatal(err)
			}
			got, _ := os.ReadFile(path) //nolint:gosec // temporary file
			wantGolden(t, got, tt.golden)
			if w.Dirty() || w.QuitState() != QuitClean {
				t.Error("dirty after saving")
			}
			if st, _ := os.Stat(path); st.Mode().Perm() != 0o640 {
				t.Errorf("mode = %v, want 0640", st.Mode().Perm())
			}
			if err := w.Save(SaveOptions{}); err != nil {
				t.Fatal(err)
			}
			if again, _ := os.ReadFile(path); !bytes.Equal(again, got) { //nolint:gosec // temporary file
				t.Error("a second save changed the file")
			}
			if entries, _ := os.ReadDir(filepath.Dir(path)); len(entries) != 1 {
				t.Errorf("temporary files left: %v", entries)
			}
		})
	}
}

func TestSaveKeepsHiddenValues(t *testing.T) {
	path := copyFixture(t, "deployment-get.yaml", 0o600)
	w := openBound(t, path, schemaFixture)
	commitAt(t, w.Current().Session(), "spec.replicas", "2")
	if err := w.Save(SaveOptions{}); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path) //nolint:gosec // temporary file
	for _, want := range []string{"uid: c9bc17dc-0201-4efc-a878-694cd5e644e7", "resourceVersion: \"58064\"", "availableReplicas: 1", "manager: k3s", "replicas: 2\n"} {
		if !bytes.Contains(got, []byte(want)) {
			t.Errorf("saved file lacks %q", want)
		}
	}
}

func TestSaveChangedOnDisk(t *testing.T) {
	path := copyFixture(t, "indent4.yaml", 0o600)
	w := openBound(t, path, schemaFixture)
	commitAt(t, w.Current().Session(), "spec.replicas", "7")
	if p, err := w.PlanSave(); err != nil || p.ChangedOnDisk || p.Errors != 0 {
		t.Fatalf("PlanSave = %+v, %v", p, err)
	}
	if err := os.WriteFile(path, []byte("# edited elsewhere\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if p, _ := w.PlanSave(); !p.ChangedOnDisk {
		t.Error("external change not detected")
	}
	if err := w.Save(SaveOptions{}); !errors.Is(err, ErrChangedOnDisk) {
		t.Errorf("Save = %v, want ErrChangedOnDisk", err)
	}
	if err := w.Save(SaveOptions{Overwrite: true}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); !bytes.Contains(got, []byte("replicas: 7")) { //nolint:gosec // temporary file
		t.Errorf("overwrite did not write:\n%s", got)
	}

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if p, _ := w.PlanSave(); !p.ChangedOnDisk {
		t.Error("a deleted file counts as changed")
	}
}

func TestSaveThroughSymlink(t *testing.T) {
	path := copyFixture(t, "indent4.yaml", 0o600)
	link := filepath.Join(t.TempDir(), "link.yaml")
	if err := os.Symlink(path, link); err != nil {
		t.Skip(err)
	}
	w := openBound(t, link, schemaFixture)
	commitAt(t, w.Current().Session(), "spec.replicas", "6")
	if err := w.Save(SaveOptions{}); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Lstat(link); err != nil || st.Mode()&os.ModeSymlink == 0 {
		t.Errorf("link replaced: %v %v", st, err)
	}
	if got, _ := os.ReadFile(path); !bytes.Contains(got, []byte("replicas: 6")) { //nolint:gosec // temporary file
		t.Error("target not written")
	}
}

func TestSaveFailureLeavesNoTemporaryFile(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	path := copyFixture(t, "indent4.yaml", 0o600)
	w := openBound(t, path, schemaFixture)
	commitAt(t, w.Current().Session(), "spec.replicas", "8")
	dir := filepath.Dir(path)
	if err := os.Chmod(dir, 0o500); err != nil { //nolint:gosec // test directory
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) }) //nolint:gosec // test directory
	if err := w.Save(SaveOptions{}); err == nil {
		t.Fatal("save into a read-only directory succeeded")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("temporary files left: %v", entries)
	}
	if !w.Dirty() {
		t.Error("a failed save must keep the changes")
	}
}

func TestSaveJSONRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cm.json")
	if err := os.WriteFile(path, []byte(`{"apiVersion": "v1", "kind": "ConfigMap", "metadata": {"name": "x"}}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	w := openBound(t, path, "../../testdata/openapi/v1.json")
	commitAt(t, w.Current().Session(), "metadata.name", "y")
	if err := w.Save(SaveOptions{}); !errors.Is(err, ErrJSON) {
		t.Errorf("Save = %v, want ErrJSON", err)
	}
}

func TestReload(t *testing.T) {
	path := copyFixture(t, "empty-docs.yaml", 0o600)
	w := openBound(t, path, "../../testdata/openapi/v1.json")
	if err := os.WriteFile(path, []byte("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: fresh\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := w.Reload(); err != nil {
		t.Fatal(err)
	}
	if w.Current().Name() != "fresh" || w.Current().Bound() {
		t.Errorf("reloaded %q bound=%v", w.Current().Name(), w.Current().Bound())
	}
	if err := os.WriteFile(path, []byte("a: 1\n b: 2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := w.Reload(); err == nil || w.Current().Name() != "fresh" {
		t.Errorf("a failed reload must keep the workspace: %v", err)
	}
}

func TestChangesDuringASaveStayDirty(t *testing.T) {
	path := copyFixture(t, "indent4.yaml", 0o600)
	w := openBound(t, path, schemaFixture)
	s := w.Current().Session()
	commitAt(t, s, "spec.replicas", "3")
	job, err := w.PrepareSave(SaveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	commitAt(t, s, "metadata.name", "other") // while the job is written
	if err := job.Write(); err != nil {
		t.Fatal(err)
	}
	w.FinishSave(job)
	if !w.Dirty() || !s.Row().Modified {
		t.Error("the change made during the save is not on disk and must stay dirty")
	}
	if got, _ := os.ReadFile(path); !bytes.Contains(got, []byte("replicas: 3")) { //nolint:gosec // temporary file
		t.Errorf("file:\n%s", got)
	}
	s.Undo()
	if w.Dirty() {
		t.Error("undoing to the saved state is clean")
	}
}
