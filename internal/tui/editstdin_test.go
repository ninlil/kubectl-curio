package tui

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/ninlil/kubectl-curio/internal/edit"
	"github.com/ninlil/kubectl-curio/internal/schema"
)

func readEdit(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(testdata, "edit", name)) //nolint:gosec // test fixture path
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// stdinDriver opens deployment-get.yaml as if piped to -f -, on spec.replicas.
func stdinDriver(t *testing.T, w, h int, printResult bool) *driver {
	t.Helper()
	return editDriver(t, w, h, options{stdin: "deployment-get.yaml", resource: "spec.replicas", print: printResult})
}

func wantStatus(t *testing.T, d *driver, want string, isErr bool) {
	t.Helper()
	if m := d.model(); m.ed.status != want || m.ed.statusErr != isErr {
		t.Errorf("status = %q (error %v), want %q (error %v)", m.ed.status, m.ed.statusErr, want, isErr)
	}
}

func TestStdinHeader(t *testing.T) {
	d := stdinDriver(t, 100, 30, false)
	head := strings.SplitN(d.screen(), "\n", 2)[0]
	if !strings.Contains(head, "<stdin>") || strings.Contains(head, "[new]") || strings.Contains(head, "[+]") {
		t.Errorf("header %q", head)
	}
	d.press("+")
	if head = strings.SplitN(d.screen(), "\n", 2)[0]; !strings.Contains(head, "<stdin> [+]") {
		t.Errorf("header after a change %q", head)
	}

	d = stdinDriver(t, 60, 10, false)
	d.press("+")
	head = strings.SplitN(d.screen(), "\n", 2)[0]
	if w := ansi.StringWidth(head); w > 60 || !strings.Contains(head, "[+]") {
		t.Errorf("header at 60 columns (%d wide) %q", w, head)
	}

	// after a save as the header shows the file, cut from the left when it is long
	d = stdinDriver(t, 60, 10, false)
	d.press("+")
	target := filepath.Join(t.TempDir(), "web.yaml")
	d.press("<c-s>" + target + "<enter>")
	d.run()
	head = strings.SplitN(d.screen(), "\n", 2)[0]
	if w := ansi.StringWidth(head); w > 60 || !strings.Contains(head, "web.yaml") || strings.Contains(head, "<stdin>") {
		t.Errorf("header after save as (%d wide) %q", w, head)
	}
	wantStatus(t, d, "saved "+target, false)
}

func TestStdinSaveAsFromCtrlS(t *testing.T) {
	d := stdinDriver(t, 100, 30, false)
	d.press("++")
	d.press("<c-s>")
	if m := d.model(); m.ed.overlay != editOverlayCommand || !m.ed.cmd.saveAs || !strings.Contains(d.screen(), "save as: ") {
		t.Fatalf("save as prompt:\n%s", d.screen())
	}
	if !strings.Contains(d.screen(), "<stdin> has no file: enter a file name") {
		t.Errorf("no hint:\n%s", d.screen())
	}
	target := filepath.Join(t.TempDir(), "web.yaml")
	d.press(target + "<enter>")
	d.run()
	got, err := os.ReadFile(target) //nolint:gosec // temporary file
	if err != nil || !bytes.Equal(got, readEdit(t, "deployment-get.replicas.golden.yaml")) {
		t.Fatalf("saved file (%v):\n%s", err, got)
	}
	if m := d.model(); m.ed.ws.Stdin() || m.ed.ws.Path() != target || m.ed.ws.Dirty() {
		t.Errorf("Stdin %v path %q dirty %v", m.ed.ws.Stdin(), m.ed.ws.Path(), m.ed.ws.Dirty())
	}

	// from now on it is a file: ctrl+s saves without a prompt
	d.press("+<c-s>")
	d.run()
	if d.model().ed.overlay != editOverlayNone || !strings.Contains(fileText(t, d), "replicas: 4") {
		t.Errorf("second save:\n%s", d.screen())
	}
}

func TestStdinPaletteSaveOpensThePrompt(t *testing.T) {
	d := stdinDriver(t, 100, 30, false)
	d.press(":save<enter>")
	if m := d.model(); m.ed.overlay != editOverlayCommand || !m.ed.cmd.saveAs {
		t.Fatalf("the palette entry save must ask for a file name:\n%s", d.screen())
	}
}

func TestStdinColonW(t *testing.T) {
	d := stdinDriver(t, 100, 30, false)
	d.press("+:w<enter>")
	d.run()
	m := d.model()
	if m.ed.overlay != editOverlayNone || !m.ed.ws.Stdin() || !m.ed.ws.Dirty() {
		t.Errorf(":w must change nothing: overlay %v stdin %v dirty %v", m.ed.overlay, m.ed.ws.Stdin(), m.ed.ws.Dirty())
	}
	wantStatus(t, d, "<stdin> has no file; use :w FILE", true)

	target := filepath.Join(t.TempDir(), "web.yaml")
	d.press(":w " + target + "<enter>")
	d.run()
	if m = d.model(); m.ed.ws.Stdin() || m.ed.ws.Path() != target {
		t.Fatalf(":w FILE: path %q", m.ed.ws.Path())
	}
	if _, err := os.Stat(target); err != nil {
		t.Error(err)
	}
}

func TestStdinColonWQ(t *testing.T) {
	for _, cmd := range []string{":wq", ":x"} {
		d := stdinDriver(t, 100, 30, true)
		d.press("++" + cmd + "<enter>")
		if m := d.model(); d.quit || !m.ed.cmd.saveAs {
			t.Fatalf("%s must ask for a name first (quit %v)", cmd, d.quit)
		}
		target := filepath.Join(t.TempDir(), "web.yaml")
		d.press(target + "<enter>")
		d.run()
		if !d.quit || !bytes.Equal([]byte(d.model().Result()), readEdit(t, "deployment-get.replicas.golden.yaml")) {
			t.Errorf("%s: quit %v result:\n%s", cmd, d.quit, d.model().Result())
		}
		if got, _ := os.ReadFile(target); !bytes.Equal(got, readEdit(t, "deployment-get.replicas.golden.yaml")) { //nolint:gosec // temporary file
			t.Errorf("%s: file differs", cmd)
		}
	}
}

func TestStdinSaveAsRules(t *testing.T) {
	d := stdinDriver(t, 100, 30, false)
	d.press("+")
	existing := filepath.Join(t.TempDir(), "old.yaml")
	if err := os.WriteFile(existing, []byte("old: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	d.press("<c-s>" + existing + "<enter>")
	d.run()
	if m := d.model(); m.ed.overlay != editOverlayConfirm || !strings.Contains(d.screen(), existing+" exists.") {
		t.Fatalf("overwrite question:\n%s", d.screen())
	}
	d.press("<esc>")
	m := d.model()
	if !m.ed.ws.Stdin() || !m.ed.ws.Dirty() {
		t.Error("cancel must leave the object as it was")
	}
	if got, _ := os.ReadFile(existing); string(got) != "old: true\n" { //nolint:gosec // temporary file
		t.Error("cancel wrote the file")
	}
	d.press("<c-s>" + existing + "<enter>")
	d.run()
	d.press("o")
	d.run()
	if m = d.model(); m.ed.ws.Stdin() || m.ed.ws.Path() != existing {
		t.Errorf("overwrite: path %q", m.ed.ws.Path())
	}

	d = stdinDriver(t, 100, 30, false)
	d.press("<c-s>" + filepath.Join(t.TempDir(), "web.json") + "<enter>")
	d.run()
	wantStatus(t, d, edit.ErrJSON.Error(), true)
	missing := filepath.Join(t.TempDir(), "no", "such", "web.yaml")
	d.press("<c-s>" + missing + "<enter>")
	d.run()
	wantStatus(t, d, "directory "+filepath.Dir(missing)+" does not exist", true)
	if !d.model().ed.ws.Stdin() {
		t.Error("a failed save as must keep the workspace without a file")
	}

	// leaving the prompt changes nothing
	d = stdinDriver(t, 100, 30, false)
	d.press("+<c-s><esc>")
	m = d.model()
	if m.ed.overlay != editOverlayNone || !m.ed.ws.Stdin() || !m.ed.ws.Dirty() {
		t.Errorf("esc: overlay %v stdin %v dirty %v", m.ed.overlay, m.ed.ws.Stdin(), m.ed.ws.Dirty())
	}
}

func TestStdinReloadIsRefused(t *testing.T) {
	for _, keys := range []string{"<c-r>", ":reload<enter>", ":e!<enter>"} {
		d := stdinDriver(t, 100, 30, false)
		d.press("+")
		before := editPath(d)
		d.press(keys)
		d.run()
		m := d.model()
		if m.ed.overlay != editOverlayNone || !m.ed.ws.Dirty() || editPath(d) != before {
			t.Errorf("%s: overlay %v dirty %v cursor %q", keys, m.ed.overlay, m.ed.ws.Dirty(), editPath(d))
		}
		wantStatus(t, d, "<stdin> cannot be read again; save it with :w FILE first", true)
	}

	d := stdinDriver(t, 100, 30, false)
	d.press("+<c-s>" + filepath.Join(t.TempDir(), "web.yaml") + "<enter>")
	d.run()
	d.press("<c-r>")
	d.run()
	if m := d.model(); m.ed.overlay != editOverlayNone || !strings.HasPrefix(m.ed.status, "reloaded ") {
		t.Errorf("after a save as a clean reload works: status %q", m.ed.status)
	}
	d.press("+<c-r>")
	if d.model().ed.overlay != editOverlayConfirm {
		t.Error("after a save as, a dirty reload asks")
	}
}

func TestStdinQuit(t *testing.T) {
	input := string(readEdit(t, "deployment-get.yaml"))

	d := stdinDriver(t, 100, 30, true)
	d.press("q")
	d.run()
	if !d.quit || d.model().Result() != input {
		t.Errorf("q on an untouched object: quit %v, result differs from the input", d.quit)
	}

	d = stdinDriver(t, 100, 30, false)
	d.press("q")
	d.run()
	if !d.quit || d.model().Result() != "" {
		t.Error("without --print nothing is printed")
	}

	d = stdinDriver(t, 100, 30, true)
	d.press("++q")
	if d.quit || d.model().ed.overlay != editOverlayConfirm {
		t.Fatal("q asks when something changed")
	}
	for _, want := range []string{"<stdin> has unsaved changes.", "y save as", "n quit without saving", "esc stay"} {
		if !strings.Contains(d.screen(), want) {
			t.Errorf("confirm lacks %q:\n%s", want, d.screen())
		}
	}
	d.press("<esc>")
	if d.quit || d.model().ed.overlay != editOverlayNone {
		t.Error("esc stays")
	}

	d.press("q" + "n")
	d.run()
	if !d.quit || !bytes.Equal([]byte(d.model().Result()), readEdit(t, "deployment-get.replicas.golden.yaml")) {
		t.Errorf("quit without saving still prints the edited text: quit %v\n%s", d.quit, d.model().Result())
	}

	d = stdinDriver(t, 100, 30, true)
	d.press("++qy")
	if d.quit || !d.model().ed.cmd.saveAs {
		t.Fatal("y asks for a file name")
	}
	target := filepath.Join(t.TempDir(), "web.yaml")
	d.press(target + "<enter>")
	d.run()
	if !d.quit || !bytes.Equal([]byte(d.model().Result()), readEdit(t, "deployment-get.replicas.golden.yaml")) {
		t.Errorf("save as and quit: quit %v", d.quit)
	}
	if _, err := os.Stat(target); err != nil {
		t.Error(err)
	}

	for _, quit := range []string{"<c-c>", ":q!<enter>"} {
		d = stdinDriver(t, 100, 30, true)
		d.press("++" + quit)
		d.run()
		if !d.quit || d.model().Result() != "" {
			t.Errorf("%s: quit %v result %q; the abort prints nothing", quit, d.quit, d.model().Result())
		}
	}
}

// REQ-012: the screen, the prompt with its hint and the quit confirm fit.
func TestStdinScreensFitEverySize(t *testing.T) {
	for _, size := range [][2]int{{60, 10}, {80, 24}, {160, 50}} {
		w, h := size[0], size[1]
		fit := func(d *driver, what string, want ...string) {
			t.Helper()
			lines := strings.Split(d.screen(), "\n")
			if len(lines) > h {
				t.Errorf("%dx%d %s: %d lines", w, h, what, len(lines))
			}
			for _, l := range lines {
				if ansi.StringWidth(l) > w {
					t.Errorf("%dx%d %s: line %q is %d wide", w, h, what, l, ansi.StringWidth(l))
				}
			}
			for _, s := range want {
				if !strings.Contains(d.screen(), s) {
					t.Errorf("%dx%d %s lacks %q:\n%s", w, h, what, s, d.screen())
				}
			}
		}
		d := stdinDriver(t, w, h, false)
		d.press("+")
		fit(d, "screen", "<stdin>", "[+]")
		d.press("<c-s>")
		fit(d, "prompt", "save as: ")
		d.press("<esc>q")
		fit(d, "confirm", "unsaved changes", "save as", "stay")
	}
}

// The prompt keeps working with the mouse on: a click inside the box
// does not close it, and a click outside does, as for any save as.
func TestStdinPromptWithTheMouse(t *testing.T) {
	d := stdinDriver(t, 100, 30, false)
	d.press("+<c-s>")
	r := d.model().cmdRect()
	d.click(r.X+3, r.Y+1)
	if m := d.model(); m.ed.overlay != editOverlayCommand || !m.ed.cmd.saveAs {
		t.Fatalf("a click inside closed the prompt:\n%s", d.screen())
	}
	target := filepath.Join(t.TempDir(), "web.yaml")
	d.press(target + "<enter>")
	d.run()
	if d.model().ed.ws.Path() != target {
		t.Errorf("save as after a click: path %q", d.model().ed.ws.Path())
	}
}

// TEST-S3-006: a recorded kubectl get piped in, edited, saved as and printed.
func TestProgramEditsStdin(t *testing.T) {
	ws, err := edit.ReadWorkspace(bytes.NewReader(readEdit(t, "deployment-get.yaml")))
	if err != nil {
		t.Fatal(err)
	}
	tm := program(t, Config{File: ws, Resource: "spec.replicas", Order: schema.OrderFile, Print: true})
	teatest.WaitFor(t, tm.Output(), containsText("kind: Deployment"), teatest.WithDuration(5*time.Second))

	tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	tm.Send(tea.KeyPressMsg{Code: tea.KeyBackspace})
	tm.Type("2")
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	tm.Type("+")
	tm.Send(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	teatest.WaitFor(t, tm.Output(), containsText("save as: "), teatest.WithDuration(5*time.Second))
	target := filepath.Join(t.TempDir(), "web.yaml")
	tm.Type(target)
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	teatest.WaitFor(t, tm.Output(), containsText("saved "), teatest.WithDuration(5*time.Second))
	tm.Type("q")
	tm.WaitFinished(t, teatest.WithFinalTimeout(5*time.Second))

	m, ok := tm.FinalModel(t).(Model)
	if !ok || m.Err() != nil {
		t.Fatalf("final model %T err %v", tm.FinalModel(t), m.Err())
	}
	want := readEdit(t, "deployment-get.stdin.e2e.golden.yaml")
	if m.Result() != string(want) {
		t.Errorf("printed text differs from the golden:\n%s", m.Result())
	}
	if got, err := os.ReadFile(target); err != nil || !bytes.Equal(got, want) { //nolint:gosec // temporary file
		t.Errorf("saved file differs from the golden (%v):\n%s", err, got)
	}
}
