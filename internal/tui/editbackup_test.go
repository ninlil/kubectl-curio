package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readFileText(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path) //nolint:gosec // temporary file
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TEST-E5-014
func TestBackupIsMadeOnceAndSaysSo(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml", backup: true})
	path := d.model().ed.ws.Path()
	orig := readFileText(t, path)
	editGoTo(t, d, "spec.replicas")
	d.press("+<c-s>")
	d.run()
	if got := readFileText(t, path+"~"); got != orig {
		t.Error("the backup is not the file as opened")
	}
	if want := "saved " + path + ", backup " + path + "~"; !strings.Contains(d.screen(), "saved") || d.model().ed.status != want {
		t.Errorf("status %q, want %q", d.model().ed.status, want)
	}
	d.press("+<c-s>")
	d.run()
	if got := readFileText(t, path+"~"); got != orig {
		t.Error("the second save changed the backup")
	}
	if strings.Contains(d.model().ed.status, "backup") {
		t.Errorf("the second save claims a backup: %q", d.model().ed.status)
	}
}

func TestNoBackupWithoutTheFlag(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml"})
	path := d.model().ed.ws.Path()
	editGoTo(t, d, "spec.replicas")
	d.press("+<c-s>")
	d.run()
	if _, err := os.Stat(path + "~"); !os.IsNotExist(err) {
		t.Errorf("a backup was made: %v", err)
	}
}

func TestBackupOnTheOverwritePath(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml", backup: true})
	path := d.model().ed.ws.Path()
	editGoTo(t, d, "spec.replicas")
	d.press("+")
	if err := os.WriteFile(path, []byte("# changed elsewhere\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	d.press("<c-s>")
	d.run()
	if d.model().ed.overlay != editOverlayConfirm {
		t.Fatalf("no question about the changed file:\n%s", d.screen())
	}
	d.press("o")
	d.run()
	if got := readFileText(t, path+"~"); got != "# changed elsewhere\n" {
		t.Errorf("the backup is not what was on disk: %q", got)
	}
}

func TestFailingBackupShowsTheErrorAndKeepsTheFile(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes into read-only directories")
	}
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml", backup: true})
	path := d.model().ed.ws.Path()
	orig := readFileText(t, path)
	dir := filepath.Dir(path)
	if err := os.Chmod(dir, 0o500); err != nil { //nolint:gosec // temporary directory
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) }) //nolint:gosec // temporary directory
	editGoTo(t, d, "spec.replicas")
	d.press("+<c-s>")
	d.run()
	if !d.model().ed.statusErr || !strings.HasPrefix(d.model().ed.status, "backup "+path+"~: ") {
		t.Errorf("status %q err %v", d.model().ed.status, d.model().ed.statusErr)
	}
	if readFileText(t, path) != orig {
		t.Error("the file changed although the backup failed")
	}
	if !d.model().ed.ws.Dirty() {
		t.Error("the changes are gone after a failed save")
	}
}
