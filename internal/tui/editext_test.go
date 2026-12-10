package tui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// fakeEditor replaces the external editor: edit gets the file's text and
// returns the new text, or an error for a failed run. It records the files.
type fakeEditor struct {
	files []string
	modes []os.FileMode
	seen  []string
}

func useFakeEditor(t *testing.T, edit func(text string) (string, error)) *fakeEditor {
	t.Helper()
	f := &fakeEditor{}
	oldRun, oldEnv := runEditor, editorEnv
	t.Cleanup(func() { runEditor, editorEnv = oldRun, oldEnv })
	editorEnv = func(k string) string {
		if k == "EDITOR" {
			return "fake-editor --wait"
		}
		return ""
	}
	runEditor = func(argv []string, path string) tea.Cmd {
		if strings.Join(argv, " ") != "fake-editor --wait" {
			t.Errorf("argv %q", argv)
		}
		return func() tea.Msg {
			f.files = append(f.files, path)
			st, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			f.modes = append(f.modes, st.Mode().Perm())
			data, _ := os.ReadFile(path) //nolint:gosec // the test's temp file
			f.seen = append(f.seen, string(data))
			out, err := edit(string(data))
			if err == nil {
				_ = os.WriteFile(path, []byte(out), 0o600)
			}
			return externalDoneMsg{path: path, err: err}
		}
	}
	return f
}

func (f *fakeEditor) checkRemoved(t *testing.T) {
	t.Helper()
	for i, p := range f.files {
		if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("temp file %s is left", p)
		}
		if f.modes[i] != 0o600 {
			t.Errorf("temp file mode %v", f.modes[i])
		}
	}
}

func cmDriver(t *testing.T, resource string) *driver {
	t.Helper()
	return editDriver(t, 100, 30, options{file: tempCopyFrom(t, filepath.Join(testdata, "edit", "configmap.yaml")), resource: resource})
}

// TEST-016: a multi-line value goes to the editor and comes back as one
// undo step.
func TestExternalEditorMultiLine(t *testing.T) {
	f := useFakeEditor(t, func(text string) (string, error) {
		return strings.Replace(text, "8080", "9090", 1), nil
	})
	d := cmDriver(t, "data")
	d.press("<right>")
	editGoTo(t, d, "data")
	m := d.model()
	m.ed.s.Select([]string{"data", "nginx.conf"})
	d.m = m
	d.press("<enter>")
	d.run()
	if !strings.Contains(yamlOf(d), "  nginx.conf: |\n    server {\n      listen 9090;\n    }\n") {
		t.Errorf("YAML:\n%s", yamlOf(d))
	}
	if len(f.files) != 1 || !strings.HasSuffix(f.files[0], ".conf") || f.seen[0] != "server {\n  listen 8080;\n}\n" {
		t.Errorf("files %q seen %q", f.files, f.seen)
	}
	f.checkRemoved(t)
	d.press("u")
	if !strings.Contains(yamlOf(d), "listen 8080;") {
		t.Error("one undo step")
	}
}

func TestExternalEditorOutcomes(t *testing.T) {
	var next func(string) (string, error)
	f := useFakeEditor(t, func(text string) (string, error) { return next(text) })
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml", resource: "spec.selector"})
	before := yamlOf(d)

	next = func(text string) (string, error) { return text, nil }
	d.press("e")
	d.run()
	if !strings.Contains(d.screen(), "no change") || yamlOf(d) != before || d.model().ed.s.Undo() {
		t.Errorf("unchanged:\n%s", d.screen())
	}

	next = func(string) (string, error) { return "", errors.New("exit status 1") }
	d.press("e")
	d.run()
	if !strings.Contains(d.screen(), "error: editor failed: exit status 1") || yamlOf(d) != before {
		t.Errorf("failed editor:\n%s", d.screen())
	}

	next = func(string) (string, error) { return "matchLabels: [\n", nil }
	d.press("e")
	d.run()
	if !strings.Contains(d.screen(), "error: invalid YAML: ") || !strings.Contains(d.screen(), "press e to fix it") || yamlOf(d) != before {
		t.Errorf("invalid YAML:\n%s", d.screen())
	}
	next = func(text string) (string, error) { //nolint:unparam // the editor's signature
		if text != "matchLabels: [\n" {
			t.Errorf("e reopens the failed text, got %q", text)
		}
		return "matchLabels:\n  k8s-app: dns\n", nil
	}
	d.press("e")
	d.run()
	if !strings.Contains(yamlOf(d), "k8s-app: dns") {
		t.Errorf("fixed:\n%s", yamlOf(d))
	}
	f.checkRemoved(t)

	// a string scalar: the newline the editor adds is dropped
	next = func(string) (string, error) { return "other\n", nil }
	editGoTo(t, d, "metadata.name")
	d.press("e")
	d.run()
	if !strings.Contains(yamlOf(d), "  name: other\n") {
		t.Errorf("scalar:\n%s", yamlOf(d))
	}
	f.checkRemoved(t)
}

func TestNoEditorFound(t *testing.T) {
	oldEnv, oldLook := editorEnv, lookPath
	t.Cleanup(func() { editorEnv, lookPath = oldEnv, oldLook })
	editorEnv = func(string) string { return "" }
	lookPath = func(string) (string, error) { return "", errors.New("no") }
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml", resource: "spec.selector"})
	d.press("e")
	if d.cmd != nil || !strings.Contains(d.screen(), "error: no editor found; set $EDITOR") {
		t.Errorf("screen:\n%s", d.screen())
	}
}

// TestEditorHelper is the editor of TestEditorCommandRoundTrip when run as
// a helper process: it appends a line to the file it is given last.
func TestEditorHelper(t *testing.T) {
	if os.Getenv("CURIO_EDITOR_HELPER") != "1" {
		t.Skip("helper process")
	}
	path := os.Args[len(os.Args)-1]
	data, err := os.ReadFile(path) //nolint:gosec // the helper's argument
	if err != nil {
		os.Exit(3)
	}
	if err := os.WriteFile(path, append(data, "edited\n"...), 0o600); err != nil { //nolint:gosec // the helper's argument
		os.Exit(4)
	}
	os.Exit(0)
}

func TestEditorCommandRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.txt")
	if err := os.WriteFile(path, []byte("text\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := editorCommand([]string{os.Args[0], "-test.run=^TestEditorHelper$", "--"}, path)
	c.Env = append(os.Environ(), "CURIO_EDITOR_HELPER=1")
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if got, _ := os.ReadFile(path); string(got) != "text\nedited\n" { //nolint:gosec // temp file
		t.Errorf("file %q", got)
	}
}
