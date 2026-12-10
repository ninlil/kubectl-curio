package tui

import (
	"errors"
	"os"
	"os/exec"
	"runtime"

	tea "charm.land/bubbletea/v2"

	"github.com/ninlil/kubectl-curio/internal/edit"
	"github.com/ninlil/kubectl-curio/internal/schema"
)

// Replaced by tests (PAT-002): the environment, the editor lookup, and the
// command that runs the editor while the program is suspended.
var (
	editorEnv = os.Getenv
	lookPath  = exec.LookPath
	runEditor = func(argv []string, path string) tea.Cmd {
		return tea.ExecProcess(editorCommand(argv, path), func(err error) tea.Msg { return externalDoneMsg{path: path, err: err} })
	}
)

// editorCommand runs the editor argv on the file path, without a shell.
func editorCommand(argv []string, path string) *exec.Cmd {
	return exec.Command(argv[0], append(argv[1:], path)...) //nolint:gosec // the user's own editor
}

// externalDoneMsg is the end of an external editor run.
type externalDoneMsg struct {
	path string
	err  error
}

// extEdit is the row being edited in the external editor.
type extEdit struct {
	row    edit.Path
	orig   string // the text the file started with
	scalar bool   // a string value: plain text, not YAML
}

// extFailed is text from the editor that could not be set, offered again
// by e on the same row.
type extFailed struct {
	row  edit.Path
	text string
}

// external edits the selected row in $EDITOR: strings as plain text,
// objects, lists and maps as YAML (RUL-007).
func (m Model) external() (tea.Model, tea.Cmd) {
	s := m.ed.s
	r := s.Row()
	failed := m.ed.extFailed
	m.ed.extFailed = nil
	scalar := r.Kind == edit.RowScalar || r.Kind == edit.RowEntry && r.Field.Base != "object" || r.Kind == edit.RowElement && !r.Expandable
	switch {
	case len(r.Path) == 0 || r.Locked || r.Access == schema.AccessFixed || r.Kind == edit.RowUnknown:
		m.ed.status, m.ed.statusErr = r.Name+" is read-only", true
		return m, nil
	case scalar && (edit.KindOf(r.Field) != edit.ScalarString || len(r.Field.Enum) > 0):
		m.ed.status, m.ed.statusErr = "e edits strings and subtrees; use enter for numbers", true
		return m, nil
	}
	text := ""
	if r.Set {
		t, err := s.SubtreeYAML()
		if err != nil {
			m.ed.status, m.ed.statusErr = err.Error(), true
			return m, nil
		}
		text = t
	}
	orig := text
	if failed != nil && failed.row.String() == r.Path.String() {
		text = failed.text
	}
	argv, err := edit.ExternalEditor(editorEnv, lookPath, runtime.GOOS)
	if err != nil {
		m.ed.status, m.ed.statusErr = err.Error(), true
		return m, nil
	}
	f, err := os.CreateTemp("", "curio-*"+edit.TempSuffix(r.Name, scalar))
	if err != nil {
		m.ed.status, m.ed.statusErr = "editor: "+err.Error(), true
		return m, nil
	}
	path := f.Name()
	_, werr := f.WriteString(text)
	cerr := f.Close()
	if err := errors.Join(werr, cerr); err != nil {
		_ = os.Remove(path)
		m.ed.status, m.ed.statusErr = "editor: "+err.Error(), true
		return m, nil
	}
	m.ed.ext = &extEdit{row: r.Path, orig: orig, scalar: scalar}
	return m, runEditor(argv, path)
}

// onExternalDone reads the edited file, removes it in every case, and sets
// the row's value from it.
func (m Model) onExternalDone(msg externalDoneMsg) (tea.Model, tea.Cmd) {
	data, rerr := os.ReadFile(msg.path)
	_ = os.Remove(msg.path)
	ext := m.ed.ext
	m.ed.ext = nil
	if m.state != stateEdit || ext == nil {
		return m, tea.RequestWindowSize
	}
	s := m.ed.s
	s.Select(ext.row)
	switch {
	case msg.err != nil:
		m.ed.status, m.ed.statusErr = "editor failed: "+msg.err.Error(), true
	case rerr != nil:
		m.ed.status, m.ed.statusErr = "editor: "+rerr.Error(), true
	default:
		text := string(data)
		if ext.scalar {
			text = edit.EditedText(ext.orig, text)
		}
		switch {
		case text == ext.orig:
			m.ed.status = "no change"
		case s.SetSubtree(text) != nil:
			m.ed.extFailed = &extFailed{row: ext.row, text: string(data)}
			m.ed.status, m.ed.statusErr = s.Err()+"; press e to fix it", true
			s.Select(ext.row) // the status line shows the message with the hint
		}
	}
	m.syncEdit()
	m.syncEditDetail(true)
	return m, tea.RequestWindowSize
}
