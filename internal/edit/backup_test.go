package edit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TEST-E5-003
func TestBackupKeepsTheFirstBytes(t *testing.T) {
	path := copyFixture(t, "comments.yaml", 0o640)
	orig := readSaved(t, path)
	w := openBound(t, path, schemaFixture)
	s := w.Current().Session()

	commitAt(t, s, "spec.replicas", "4")
	job, err := w.PrepareSave(SaveOptions{Backup: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := job.Write(); err != nil {
		t.Fatal(err)
	}
	if job.BackupPath() != path+"~" {
		t.Errorf("BackupPath = %q", job.BackupPath())
	}
	w.FinishSave(job)
	if got := readSaved(t, path+"~"); got != orig {
		t.Errorf("backup differs from the original:\n%s", got)
	}
	if st, err := os.Stat(path + "~"); err != nil || st.Mode().Perm() != 0o640 {
		t.Errorf("backup mode: %v %v", st, err)
	}

	commitAt(t, s, "spec.replicas", "6")
	job, err = w.PrepareSave(SaveOptions{Backup: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := job.Write(); err != nil {
		t.Fatal(err)
	}
	if job.BackupPath() != "" {
		t.Errorf("a second save made a backup: %q", job.BackupPath())
	}
	w.FinishSave(job)
	if got := readSaved(t, path+"~"); got != orig {
		t.Errorf("the second save changed the backup:\n%s", got)
	}
}

func TestNoBackupWithoutTheOption(t *testing.T) {
	path := copyFixture(t, "comments.yaml", 0o600)
	w := openBound(t, path, schemaFixture)
	commitAt(t, w.Current().Session(), "spec.replicas", "4")
	if err := w.Save(SaveOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + "~"); !os.IsNotExist(err) {
		t.Errorf("a backup was made: %v", err)
	}
}

func TestBackupOfAnExternalChange(t *testing.T) {
	path := copyFixture(t, "comments.yaml", 0o600)
	w := openBound(t, path, schemaFixture)
	commitAt(t, w.Current().Session(), "spec.replicas", "4")
	if err := os.WriteFile(path, []byte("# edited elsewhere\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := w.Save(SaveOptions{Overwrite: true, Backup: true}); err != nil {
		t.Fatal(err)
	}
	if got := readSaved(t, path+"~"); got != "# edited elsewhere\n" {
		t.Errorf("backup is not what was on disk:\n%s", got)
	}
}

func TestBackupNextToASymlinkTarget(t *testing.T) {
	path := copyFixture(t, "comments.yaml", 0o600)
	orig := readSaved(t, path)
	link := filepath.Join(t.TempDir(), "link.yaml")
	if err := os.Symlink(path, link); err != nil {
		t.Skip(err)
	}
	w := openBound(t, link, schemaFixture)
	commitAt(t, w.Current().Session(), "spec.replicas", "4")
	if err := w.Save(SaveOptions{Backup: true}); err != nil {
		t.Fatal(err)
	}
	if got := readSaved(t, path+"~"); got != orig {
		t.Errorf("no backup next to the target:\n%s", got)
	}
	if _, err := os.Lstat(link + "~"); !os.IsNotExist(err) {
		t.Errorf("a backup next to the link: %v", err)
	}
}

func TestBackupFailureKeepsTheFile(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes into read-only directories")
	}
	path := copyFixture(t, "comments.yaml", 0o600)
	orig := readSaved(t, path)
	w := openBound(t, path, schemaFixture)
	commitAt(t, w.Current().Session(), "spec.replicas", "4")
	dir := filepath.Dir(path)
	if err := os.Chmod(dir, 0o500); err != nil { //nolint:gosec // directory of the temporary test file
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) }) //nolint:gosec // temporary directory
	err := w.Save(SaveOptions{Backup: true})
	if err == nil || !strings.HasPrefix(err.Error(), "backup "+path+"~: ") {
		t.Fatalf("Save = %v", err)
	}
	if got := readSaved(t, path); got != orig {
		t.Errorf("the file changed:\n%s", got)
	}
}

func TestNewFileMakesNoBackup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new.yaml")
	w, err := NewSkeleton(path, loadSchema(t, coreSchema), "v1", "ConfigMap")
	if err != nil {
		t.Fatal(err)
	}
	commitAt(t, w.Current().Session(), "metadata.name", "web")
	if err := w.Save(SaveOptions{Backup: true}); err != nil {
		t.Fatal(err)
	}
	commitAt(t, w.Current().Session(), "metadata.name", "other")
	if err := w.Save(SaveOptions{Backup: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + "~"); !os.IsNotExist(err) {
		t.Errorf("a backup of our own output: %v", err)
	}
}

func TestBackupOfASaveAsOverAFile(t *testing.T) {
	path := copyFixture(t, "comments.yaml", 0o600)
	other := filepath.Join(t.TempDir(), "other.yaml")
	if err := os.WriteFile(other, []byte("# mine\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	w := openBound(t, path, schemaFixture)
	commitAt(t, w.Current().Session(), "spec.replicas", "4")
	job, err := w.PrepareSaveAs(other, SaveOptions{Overwrite: true, Backup: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := job.Write(); err != nil {
		t.Fatal(err)
	}
	w.FinishSave(job)
	if got := readSaved(t, other+"~"); got != "# mine\n" {
		t.Errorf("backup of the overwritten file:\n%s", got)
	}
	if _, err := os.Stat(path + "~"); !os.IsNotExist(err) {
		t.Errorf("a backup of the old path: %v", err)
	}
}
