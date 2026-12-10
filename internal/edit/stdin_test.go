package edit

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readTestdata(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("../../testdata/edit", name)) //nolint:gosec // test fixture path
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// zeroReader yields n zero bytes lazily.
type zeroReader struct{ n int }

func (z *zeroReader) Read(p []byte) (int, error) {
	if z.n == 0 {
		return 0, io.EOF
	}
	n := min(len(p), z.n)
	clear(p[:n])
	z.n -= n
	return n, nil
}

func TestReadWorkspace(t *testing.T) {
	tests := []struct {
		name    string
		input   io.Reader
		objects int
		wantErr error
		errText string
	}{
		{"one object", bytes.NewReader(readTestdata(t, "deployment-get.yaml")), 1, nil, ""},
		{"list", bytes.NewReader(readTestdata(t, "list-get.yaml")), 3, nil, ""},
		{"documents", bytes.NewReader(readTestdata(t, "multi.yaml")), 3, nil, ""},
		{"empty", strings.NewReader(""), 0, ErrEmptyInput, ""},
		{"whitespace", strings.NewReader(" \n\t\r\n"), 0, ErrEmptyInput, ""},
		{"comments only", strings.NewReader("# nothing\n"), 0, nil, "<stdin> has no objects"},
		{"syntax error", strings.NewReader("a: 1\n b: 2\n"), 0, nil, "<stdin>: yaml: line 2"},
		{"too large", &zeroReader{n: MaxInput + 1}, 0, ErrInputTooLarge, ""},
		{"largest", io.MultiReader(strings.NewReader("a: 1\n"), &zeroReader{n: MaxInput - 5}), 0, nil, "<stdin>"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w, err := ReadWorkspace(tt.input)
			switch {
			case tt.wantErr != nil:
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("error = %v, want %v", err, tt.wantErr)
				}
				return
			case tt.errText != "":
				if err == nil || !strings.HasPrefix(err.Error(), tt.errText) {
					t.Fatalf("error = %v, want prefix %q", err, tt.errText)
				}
				return
			case err != nil:
				t.Fatal(err)
			}
			if !w.Stdin() || w.Path() != "" || w.SourceName() != StdinName {
				t.Errorf("Stdin=%v Path=%q SourceName=%q", w.Stdin(), w.Path(), w.SourceName())
			}
			if w.New() || w.Dirty() || w.QuitState() != QuitClean {
				t.Error("an untouched stdin workspace must be clean and not new")
			}
			if w.Len() != tt.objects {
				t.Errorf("objects = %d, want %d", w.Len(), tt.objects)
			}
		})
	}
}

func TestReadWorkspaceKeepsTheText(t *testing.T) {
	in := "\xef\xbb\xbfapiVersion: v1\r\nkind: ConfigMap\r\nmetadata:\r\n  name: x\r\n"
	w, err := ReadWorkspace(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(w.Bytes()); got != in {
		t.Errorf("Bytes = %q, want %q", got, in)
	}
}

func TestSourceNameOfAFile(t *testing.T) {
	path := copyFixture(t, "deployment-get.yaml", 0o600)
	w, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if w.Stdin() || w.SourceName() != path {
		t.Errorf("Stdin=%v SourceName=%q", w.Stdin(), w.SourceName())
	}
}

// stdinBound reads name from stdin and binds its current object.
func stdinBound(t *testing.T, name string) *Workspace {
	t.Helper()
	w, err := ReadWorkspace(bytes.NewReader(readTestdata(t, name)))
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Current().Bind(parseDoc(t, schemaFixture)); err != nil {
		t.Fatal(err)
	}
	return w
}

func TestStdinRefusesSaveAndReload(t *testing.T) {
	w := stdinBound(t, "deployment-get.yaml")
	commitAt(t, w.Current().Session(), "spec.replicas", "3")
	if err := w.Save(SaveOptions{}); !errors.Is(err, ErrNoFile) {
		t.Errorf("Save = %v, want ErrNoFile", err)
	}
	if _, err := w.PrepareSave(SaveOptions{}); !errors.Is(err, ErrNoFile) {
		t.Errorf("PrepareSave = %v, want ErrNoFile", err)
	}
	err := w.Reload()
	if !errors.Is(err, ErrNoFile) || !errors.Is(err, ErrNoFileReload) || !strings.Contains(err.Error(), "cannot be read again") {
		t.Errorf("Reload = %v", err)
	}
	if !w.Dirty() || !w.Stdin() {
		t.Error("a refused save or reload must change nothing")
	}
	if changed, err := w.DiskCheck().Changed(); changed || err != nil {
		t.Errorf("Changed = %v, %v", changed, err)
	}
	if p, err := w.PlanSave(); err != nil || p.ChangedOnDisk {
		t.Errorf("PlanSave = %+v, %v", p, err)
	}
}

func TestStdinSaveAs(t *testing.T) {
	w := stdinBound(t, "deployment-get.yaml")
	commitAt(t, w.Current().Session(), "spec.replicas", "3")
	target := filepath.Join(t.TempDir(), "web.yaml")

	job, err := w.PrepareSaveAs(target, SaveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := job.Write(); err != nil {
		t.Fatal(err)
	}
	w.FinishSave(job)

	got, _ := os.ReadFile(target) //nolint:gosec // temporary file
	wantGolden(t, got, "deployment-get.replicas.golden.yaml")
	if w.Stdin() || w.Path() != target || w.SourceName() != target || w.Dirty() {
		t.Errorf("Stdin=%v Path=%q Dirty=%v", w.Stdin(), w.Path(), w.Dirty())
	}
	if st, _ := os.Stat(target); st.Mode().Perm() != 0o644 {
		t.Errorf("mode = %v, want 0644", st.Mode().Perm())
	}

	commitAt(t, w.Current().Session(), "spec.replicas", "4")
	if err := w.Save(SaveOptions{}); err != nil {
		t.Fatalf("Save after save as: %v", err)
	}
	if err := os.WriteFile(target, []byte("changed: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if changed, _ := w.DiskCheck().Changed(); !changed {
		t.Error("the disk check must work after a save as")
	}
	if err := w.Reload(); err != nil {
		t.Errorf("Reload after save as: %v", err)
	}
}

func TestStdinSaveAsRules(t *testing.T) {
	t.Run("existing target", func(t *testing.T) {
		w := stdinBound(t, "deployment-get.yaml")
		target := copyFixture(t, "indent4.yaml", 0o600)
		job, err := w.PrepareSaveAs(target, SaveOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if err := job.Write(); !errors.Is(err, ErrChangedOnDisk) {
			t.Errorf("Write = %v, want ErrChangedOnDisk", err)
		}
		job, _ = w.PrepareSaveAs(target, SaveOptions{Overwrite: true})
		if err := job.Write(); err != nil {
			t.Errorf("overwrite: %v", err)
		}
	})
	t.Run("json target", func(t *testing.T) {
		w := stdinBound(t, "deployment-get.yaml")
		if _, err := w.PrepareSaveAs(filepath.Join(t.TempDir(), "x.json"), SaveOptions{}); !errors.Is(err, ErrJSON) {
			t.Errorf("error = %v, want ErrJSON", err)
		}
	})
	t.Run("json input", func(t *testing.T) {
		in := `{"apiVersion": "v1", "kind": "ConfigMap", "metadata": {"name": "x"}}` + "\n"
		w, err := ReadWorkspace(strings.NewReader(in))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.PrepareSave(SaveOptions{}); !errors.Is(err, ErrNoFile) {
			t.Errorf("PrepareSave = %v, want ErrNoFile", err)
		}
		if _, err := w.PrepareSaveAs(filepath.Join(t.TempDir(), "x.yaml"), SaveOptions{}); !errors.Is(err, ErrJSON) {
			t.Errorf("PrepareSaveAs = %v, want ErrJSON", err)
		}
		if string(w.Bytes()) != in {
			t.Errorf("Bytes = %q", w.Bytes())
		}
	})
	t.Run("list", func(t *testing.T) {
		w := stdinBound(t, "list-get.yaml")
		target := filepath.Join(t.TempDir(), "list.yaml")
		job, err := w.PrepareSaveAs(target, SaveOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if err := job.Write(); err != nil {
			t.Fatal(err)
		}
		got, _ := os.ReadFile(target) //nolint:gosec // temporary file
		if !bytes.Equal(got, readTestdata(t, "list-get.yaml")) || !bytes.HasPrefix(got, []byte("apiVersion: v1\n")) {
			t.Errorf("an unchanged List must be written as it was:\n%s", got)
		}
	})
}

func TestCheckOverStdin(t *testing.T) {
	data := readTestdata(t, "deployment-problems.yaml")
	w, err := ReadWorkspace(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	ds, err := w.Check(context.Background(), fixtureLoader(t))
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	WriteReport(&b, w.SourceName(), ds)
	want := strings.ReplaceAll(string(readTestdata(t, "deployment-problems.check.txt")), "testdata/edit/deployment-problems.yaml", StdinName)
	if b.String() != want {
		t.Errorf("report differs:\n%s", b.String())
	}

	clean, err := ReadWorkspace(strings.NewReader("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: x\n"))
	if err != nil {
		t.Fatal(err)
	}
	ds, err = clean.Check(context.Background(), fixtureLoader(t))
	if err != nil {
		t.Fatal(err)
	}
	b.Reset()
	WriteReport(&b, clean.SourceName(), ds)
	if b.String() != "<stdin>: no problems\n" {
		t.Errorf("report = %q", b.String())
	}
}
