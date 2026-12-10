package edit

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// diffCount is the number of lines of cur that differ from base.
func diffCount(base, cur string) int {
	n := 0
	for _, c := range ChangedLines(base, cur) {
		if c {
			n++
		}
	}
	return n
}

// TEST-E5-002: a value change differs from its input in the changed lines only.
func TestPatchedGoldensDifferInChangedLines(t *testing.T) {
	tests := []struct {
		input, golden string
		lines         int
	}{
		{"deployment-get.yaml", "deployment-get.replicas.golden.yaml", 1},
		{"comments.yaml", "comments.replicas.golden.yaml", 1},
		{"indent4.yaml", "indent4.replicas.golden.yaml", 1},
		{"multi.yaml", "multi.replicas.golden.yaml", 1},
		{"list-get.yaml", "list-get.replicas.golden.yaml", 1},
		{"list-get.yaml", "list-get.two-items.golden.yaml", 2},
	}
	for _, tt := range tests {
		t.Run(tt.golden, func(t *testing.T) {
			in, golden := readFixture(t, tt.input), readFixture(t, tt.golden)
			if got := diffCount(in, golden); got != tt.lines {
				t.Errorf("%d lines differ from %s, want %d", got, tt.input, tt.lines)
			}
			if got := strings.Count(in, "\n"); got != strings.Count(golden, "\n") {
				t.Errorf("line count changed from %d to %d", got, strings.Count(golden, "\n"))
			}
		})
	}
}

func readSaved(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path) //nolint:gosec // temporary file
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestPatchedSaveTwiceAndUndo(t *testing.T) {
	path := copyFixture(t, "comments.yaml", 0o600)
	orig := readSaved(t, path)
	w := openBound(t, path, schemaFixture)
	s := w.Current().Session()

	commitAt(t, s, "spec.replicas", "4")
	if got, all := w.Current().Text(), string(w.Bytes()); !strings.Contains(all, got) {
		t.Fatalf("Bytes do not hold Text:\n%s\n---\n%s", got, all)
	}
	if err := w.Save(SaveOptions{}); err != nil {
		t.Fatal(err)
	}
	first := readSaved(t, path)
	if diffCount(orig, first) != 1 {
		t.Fatalf("first save is not one line:\n%s", first)
	}

	// the second patch uses the positions of the text written by the first
	commitAt(t, s, "spec.replicas", "6")
	if err := w.Save(SaveOptions{}); err != nil {
		t.Fatal(err)
	}
	second := readSaved(t, path)
	if diffCount(orig, second) != 1 || !strings.Contains(second, "replicas: 6") {
		t.Fatalf("second save is not one line:\n%s", second)
	}

	if !s.Undo() {
		t.Fatal("nothing to undo after a save")
	}
	if err := w.Save(SaveOptions{}); err != nil {
		t.Fatal(err)
	}
	if got := readSaved(t, path); got != orig {
		t.Errorf("undo and save did not give the original back:\n%s", got)
	}
}

func TestPatchedSaveKeepsCRLF(t *testing.T) {
	data := strings.ReplaceAll(readFixture(t, "comments.yaml"), "\n", "\r\n")
	path := filepath.Join(t.TempDir(), "crlf.yaml")
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	w := openBound(t, path, schemaFixture)
	commitAt(t, w.Current().Session(), "spec.replicas", "4")
	if err := w.Save(SaveOptions{}); err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(data, "replicas: 2", "replicas: 4", 1)
	if got := readSaved(t, path); got != want {
		t.Errorf("CRLF text not kept:\n%q", got)
	}
	if strings.Contains(w.Current().Text(), "\r") {
		t.Error("Text has a carriage return")
	}
}

func TestStructureChangeEncodesAgain(t *testing.T) {
	path := copyFixture(t, "comments.yaml", 0o600)
	w := openBound(t, path, schemaFixture)
	commitAt(t, w.Current().Session(), "spec.minReadySeconds", "5")
	if _, ok := w.Current().patchedText(); ok {
		t.Fatal("an added field was patched")
	}
	if !strings.Contains(string(w.Bytes()), w.Current().Text()) {
		t.Fatal("Bytes do not hold Text")
	}
	if err := w.Save(SaveOptions{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readSaved(t, path), "minReadySeconds: 5") {
		t.Error("the added field was not saved")
	}
	// the written text is the base of the next patch
	commitAt(t, w.Current().Session(), "spec.replicas", "9")
	if _, ok := w.Current().patchedText(); !ok {
		t.Error("a value change after a save was not patched")
	}
}

func TestPatchedMultiObjectKeepsOthers(t *testing.T) {
	w := openMulti(t, "multi-comments.yaml")
	in := readFixture(t, "multi-comments.yaml")
	var obj *Object
	for _, o := range w.Objects() {
		if o.Kind() == "Deployment" {
			obj = o
			break
		}
	}
	if obj == nil {
		t.Skip("no Deployment in the fixture")
	}
	commitAt(t, obj.Session(), "spec.replicas", "7")
	got := string(w.Bytes())
	if diffCount(in, got) != 1 {
		t.Fatalf("not a one-line change:\n%s", got)
	}
	if !slices.Contains(strings.Split(got, "\n"), "  replicas: 7") && !strings.Contains(got, "replicas: 7") {
		t.Errorf("value not written:\n%s", got)
	}
}

// A clean and a value change save as deletions and one changed line: the
// lines that are left are the input's, unchanged and in order.
func TestCleanAndEditSaveAsDeletionsAndTheEditedLine(t *testing.T) {
	path := copyFixture(t, "deployment-get.yaml", 0o600)
	orig := readSaved(t, path)
	w := openBound(t, path, schemaFixture)
	s := w.Current().Session()
	if _, ok := s.Clean(); !ok {
		t.Fatal("nothing cleaned")
	}
	commitAt(t, s, "spec.replicas", "3")
	if err := w.Save(SaveOptions{}); err != nil {
		t.Fatal(err)
	}
	got := readSaved(t, path)
	if n := diffCount(orig, got); n != 1 {
		t.Errorf("%d lines of the saved file are not in the input, want the one edited line", n)
	}
	if !strings.Contains(got, "replicas: 3") || strings.Contains(got, "managedFields") || strings.Contains(got, "resourceVersion") {
		t.Errorf("saved:\n%s", got)
	}
	// every line of the saved file but the edited one is a line of the input, in the same order
	in := strings.Split(orig, "\n")
	i := 0
	for _, l := range strings.Split(got, "\n") {
		if l == "  replicas: 3" {
			continue
		}
		for i < len(in) && in[i] != l {
			i++
		}
		if i == len(in) {
			t.Fatalf("the line %q is not in the input after the lines before it", l)
		}
		i++
	}
}
