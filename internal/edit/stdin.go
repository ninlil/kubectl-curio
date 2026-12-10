package edit

import (
	"bytes"
	"errors"
	"fmt"
	"io"
)

// StdinName is how a workspace read from stdin is shown: in the header, in
// messages and in --check lines.
const StdinName = "<stdin>"

// MaxInput is the most ReadWorkspace reads.
const MaxInput = 32 << 20

// The errors of reading and saving a workspace that has no file.
var (
	ErrEmptyInput          = errors.New("nothing to read on stdin; did the command before the pipe fail?")
	ErrInputTooLarge       = errors.New("stdin is larger than 32 MiB")
	ErrNoFile              = errors.New(StdinName + " has no file; use :w FILE")
	ErrNoFileReload  error = noFileReload{}
)

// noFileReload is the reload error: it says why and is also an ErrNoFile.
type noFileReload struct{}

func (noFileReload) Error() string {
	return StdinName + " cannot be read again; save it with :w FILE first"
}
func (noFileReload) Is(target error) bool { return target == ErrNoFile }

// ReadWorkspace reads the objects of r to the end, as a workspace that has
// no file: plain save and reload are refused (ErrNoFile) until a save as
// gives it one.
func ReadWorkspace(r io.Reader) (*Workspace, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxInput+1))
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", StdinName, err)
	}
	if len(data) > MaxInput {
		return nil, ErrInputTooLarge
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, ErrEmptyInput
	}
	w, err := ParseWorkspace(StdinName, data)
	if err != nil {
		return nil, err
	}
	w.file.Path = ""
	w.file.noFile = true
	return w, nil
}

// Stdin reports a workspace that was read from stdin and has no file yet.
func (w *Workspace) Stdin() bool { return w.file.noFile }

// SourceName is what the user sees for the workspace: StdinName for stdin,
// else the path.
func (w *Workspace) SourceName() string {
	if w.file.noFile {
		return StdinName
	}
	return w.file.Path
}
