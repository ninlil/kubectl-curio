package edit

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
)

// ErrChangedOnDisk refuses to save over a file that changed since it was
// read; save again with SaveOptions.Overwrite, or reload.
var ErrChangedOnDisk = errors.New("the file changed on disk")

// SavePlan is what the user is asked before saving (RUL-008).
type SavePlan struct {
	Errors        int  // value problems with error severity
	ChangedOnDisk bool // the file differs from the bytes read, or is gone
}

// ErrorCount is the number of errors in the file: the value problems with
// error severity of every object, and one for each object that cannot be
// opened.
func (w *Workspace) ErrorCount() int {
	n := 0
	for _, o := range w.objects {
		n += o.errorCount()
	}
	return n
}

// ErrorSummary says where the errors of the file are, for the question
// before saving: "2 errors" in a file with one object; in a file with
// several, "3 errors in Service web", "3 errors in 2 objects" or, for one
// object that cannot be opened, "1 error: Gadget x cannot be opened".
func (w *Workspace) ErrorSummary() string {
	total, objects := 0, 0
	var first *Object
	for _, o := range w.objects {
		n := o.errorCount()
		if n == 0 {
			continue
		}
		if first == nil {
			first = o
		}
		total += n
		objects++
	}
	switch {
	case total == 0:
		return ""
	case len(w.objects) == 1:
		return plural(total, "error", "errors")
	case total == 1 && first.State() == StateInvalid:
		return "1 error: " + first.Identity() + " cannot be opened"
	case objects == 1:
		return plural(total, "error", "errors") + " in " + first.Identity()
	}
	return plural(total, "error", "errors") + " in " + plural(objects, "object", "objects")
}

// errorCount is the number of errors of the object: its problems with
// error severity, or one when it cannot be opened.
func (o *Object) errorCount() int {
	if o.State() == StateInvalid {
		return 1
	}
	n := 0
	if o.sess != nil {
		n = o.sess.Counts().Errors
	}
	return n
}

// PlanSave collects the facts that decide which confirmation saving needs.
func (w *Workspace) PlanSave() (SavePlan, error) {
	p := SavePlan{Errors: w.ErrorCount()}
	changed, err := w.DiskCheck().Changed()
	p.ChangedOnDisk = changed
	return p, err
}

// DiskCheck compares the file on disk with the bytes read. It holds copies,
// so Changed can run outside the goroutine that edits the workspace.
type DiskCheck struct {
	path   string
	loaded []byte
	isNew  bool // the file is not expected to exist
	none   bool // there is no file (stdin): nothing to compare
}

// DiskCheck captures what Changed compares.
func (w *Workspace) DiskCheck() DiskCheck {
	if w.file.noFile {
		return DiskCheck{none: true}
	}
	return DiskCheck{path: w.file.Path, loaded: w.file.loaded, isNew: w.file.isNew}
}

// DiskCheckAt captures the check of a save to another path: Changed then
// reports that the target exists.
func (w *Workspace) DiskCheckAt(path string) DiskCheck { return DiskCheck{path: path, isNew: true} }

// Path is the file the check looks at.
func (c DiskCheck) Path() string { return c.path }

// Changed reports that the file differs from the bytes read, or is gone.
// For a new file it reports that the file exists now.
func (c DiskCheck) Changed() (bool, error) {
	if c.none {
		return false, nil
	}
	if c.isNew {
		st, err := os.Stat(c.path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return false, nil
		case err != nil:
			return false, fmt.Errorf("reading %s: %w", c.path, err)
		case st.IsDir():
			return false, fmt.Errorf("%s is a directory", c.path)
		}
		return true, nil
	}
	data, err := os.ReadFile(c.path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return true, nil
	case err != nil:
		return false, fmt.Errorf("reading %s: %w", c.path, err)
	}
	return !bytes.Equal(data, c.loaded), nil
}

// isJSON reports a file whose first non-space byte opens a JSON value.
func (f *File) isJSON() bool {
	t := bytes.TrimLeft(bytes.TrimPrefix(f.loaded, utf8BOM), " \t\r\n")
	return len(t) > 0 && (t[0] == '{' || t[0] == '[')
}

// SaveOptions change how Save treats a file that changed on disk.
type SaveOptions struct {
	Overwrite bool
	Backup    bool // keep the file's previous bytes as FILE~, once per path and session
}

// Save writes the file atomically: unchanged documents as their raw bytes,
// changed ones re-encoded. The file mode is kept and a symlink is written
// through to its target.
func (w *Workspace) Save(opt SaveOptions) error {
	job, err := w.PrepareSave(opt)
	if err != nil {
		return err
	}
	if err := job.Write(); err != nil {
		return err
	}
	w.FinishSave(job)
	return nil
}

// SaveJob is a prepared save: Write only does file I/O, so it can run in
// another goroutine; FinishSave then updates the workspace.
type SaveJob struct {
	check     DiskCheck
	overwrite bool
	mode      fs.FileMode
	next      *File
	rendered  rendered
	data      []byte
	states    map[*Object]savedState // the documents written
	saveAs    bool                   // written to check.path, a new path
	backup    bool
	backedUp  map[string]bool // targets already written with a backup, a copy for Write
	target    string          // the file written, a symlink resolved
	made      string          // the backup file Write made, "" for none
}

// BackupPath is the backup file Write made, "" when there is none.
func (j *SaveJob) BackupPath() string { return j.made }

// PrepareSave renders the bytes to write. A workspace without a file
// refuses with ErrNoFile.
func (w *Workspace) PrepareSave(opt SaveOptions) (*SaveJob, error) {
	if w.file.noFile {
		return nil, ErrNoFile
	}
	return w.prepare(opt)
}

func (w *Workspace) prepare(opt SaveOptions) (*SaveJob, error) {
	if w.file.isJSON() {
		return nil, ErrJSON
	}
	for _, o := range w.objects {
		if o.Bound() {
			o.sess.keepFresh() // a new element is saved as a change
		}
	}
	r := w.render()
	next := r.file
	states := make(map[*Object]savedState)
	for _, o := range w.objects {
		if o.Bound() {
			states[o] = o.sess.savedState()
		}
	}
	return &SaveJob{
		check: w.DiskCheck(), overwrite: opt.Overwrite, mode: w.file.Mode, next: next, rendered: r,
		data: next.Bytes(), states: states, backup: opt.Backup, backedUp: maps.Clone(w.backedUp),
	}, nil
}

// PrepareSaveAs renders the bytes to write to path; FinishSave then makes
// path the workspace's file.
func (w *Workspace) PrepareSaveAs(path string, opt SaveOptions) (*SaveJob, error) {
	if strings.EqualFold(filepath.Ext(path), ".json") {
		return nil, ErrJSON
	}
	j, err := w.prepare(opt)
	if err != nil {
		return nil, err
	}
	j.next.Path = path
	j.check, j.saveAs = w.DiskCheckAt(path), true
	return j, nil
}

// Write refuses a file changed on disk unless overwriting, then writes the
// file atomically.
func (j *SaveJob) Write() error {
	if !j.overwrite {
		changed, err := j.check.Changed()
		if err != nil {
			return err
		}
		if changed {
			return ErrChangedOnDisk
		}
	}
	target := j.check.path
	if j.check.isNew {
		dir := filepath.Dir(target)
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			return fmt.Errorf("directory %s does not exist", dir)
		}
		if st, err := os.Stat(target); err == nil && st.IsDir() {
			return fmt.Errorf("%s is a directory", target)
		}
	}
	if resolved, err := filepath.EvalSymlinks(target); err == nil {
		target = resolved
	}
	j.target = target
	if j.backup && !j.backedUp[target] {
		if err := j.makeBackup(); err != nil {
			return err
		}
	}
	return writeAtomic(target, j.data, j.mode)
}

// makeBackup keeps the bytes on disk as target~ before they are replaced. A
// target that does not exist has nothing to keep.
func (j *SaveJob) makeBackup() error {
	st, err := os.Stat(j.target)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("backup %s~: %w", j.target, err)
	}
	data, err := os.ReadFile(j.target)
	if err != nil {
		return fmt.Errorf("backup %s~: %w", j.target, err)
	}
	if err := writeAtomic(j.target+"~", data, st.Mode().Perm()); err != nil {
		return fmt.Errorf("backup %s~: %w", j.target, errors.Unwrap(err))
	}
	j.made = j.target + "~"
	return nil
}

// FinishSave makes the written bytes the new state of the file: the base of
// the external-change check, Dirty and the Modified markers. Changes made
// while the job was written stay dirty.
func (w *Workspace) FinishSave(j *SaveJob) {
	w.file.chunks, w.file.loaded, w.file.isNew = j.next.chunks, j.data, false
	if j.saveAs {
		w.file.Path, w.file.noFile = j.check.path, false
	}
	w.finishSave(j.rendered)
	if j.backup && j.target != "" {
		if w.backedUp == nil {
			w.backedUp = make(map[string]bool)
		}
		w.backedUp[j.target] = true
	}
	for o, st := range j.states {
		o.sess.markSavedAs(st)
	}
}

func writeAtomic(path string, data []byte, mode fs.FileMode) (err error) {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return fmt.Errorf("saving %s: %w", path, err)
	}
	defer func() {
		if err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmp.Name())
		}
	}()
	if _, err = tmp.Write(data); err != nil {
		return fmt.Errorf("saving %s: %w", path, err)
	}
	if err = tmp.Sync(); err != nil {
		return fmt.Errorf("saving %s: %w", path, err)
	}
	if err = tmp.Chmod(mode); err != nil {
		return fmt.Errorf("saving %s: %w", path, err)
	}
	if err = tmp.Close(); err != nil {
		return fmt.Errorf("saving %s: %w", path, err)
	}
	if err = os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("saving %s: %w", path, err)
	}
	return nil
}

// Reload reads the file again and replaces the objects; the caller binds
// them again. On error the workspace is unchanged.
func (w *Workspace) Reload() error {
	if w.file.noFile {
		return ErrNoFileReload
	}
	fresh, err := Open(w.file.Path)
	if err != nil {
		return err
	}
	w.Replace(fresh)
	return nil
}

// SelectLike makes the object that old's current object became the current
// one: the same position when kind and name still match, else the first
// object with them, else the position clamped; an object that cannot be
// opened is replaced by the first one that can.
func (w *Workspace) SelectLike(old *Workspace) {
	w.cur = matchObject(old.objects, old.cur, w.objects)
	if w.objects[w.cur].State() == StateInvalid {
		w.cur = w.FirstOpenable()
	}
}

// Replace takes over the file and objects of fresh, a workspace opened from
// the same path.
// --relax stays as it was.
func (w *Workspace) Replace(fresh *Workspace) {
	relax, backedUp := w.relax, w.backedUp
	fresh.SelectLike(w)
	*w = *fresh
	w.backedUp = backedUp
	w.SetRelax(relax)
}

// QuitState says whether quitting needs a confirmation (RUL-009).
type QuitState int

// The quit states.
const (
	QuitClean   QuitState = iota // nothing to save
	QuitUnsaved                  // ask: save, discard or stay
)

// QuitState reports whether there are unsaved changes.
func (w *Workspace) QuitState() QuitState {
	if w.Dirty() {
		return QuitUnsaved
	}
	return QuitClean
}
