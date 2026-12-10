package edit

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/ninlil/kubectl-curio/internal/catalog"
	"github.com/ninlil/kubectl-curio/internal/validate"
)

// Workspace is an opened file and its objects.
type Workspace struct {
	file    *File
	objects []*Object // the payloads of the slots, in file order
	slots   []slot    // where objects[i] is written
	lists   []*listDoc
	saved   []*Object // objects as last loaded or saved, to tell structure changes
	jr      *journal
	cur     int
	relax   bool // curated Kubernetes rules are warnings (--relax)

	backedUp map[string]bool // targets that were written with --backup in this session
}

// SetRelax reports the curated Kubernetes rules of every object as
// warnings (--relax), also for objects bound later.
func (w *Workspace) SetRelax(v bool) {
	w.relax = v
	for _, o := range w.objects {
		o.relax = v
		if o.ed != nil {
			o.ed.SetRelax(v)
		}
	}
}

// Relax reports whether --relax is on.
func (w *Workspace) Relax() bool { return w.relax }

// CRDSources are the texts of the objects that are apiextensions.k8s.io/v1
// CustomResourceDefinitions, bound or not, for the schemas they define.
func (w *Workspace) CRDSources() []string {
	var out []string
	for _, o := range w.objects {
		if o.APIVersion() == "apiextensions.k8s.io/v1" && o.Kind() == "CustomResourceDefinition" {
			out = append(out, o.Text())
		}
	}
	return out
}

// Open reads the file at path, as the user gave it.
func Open(path string) (*Workspace, error) {
	data, err := os.ReadFile(path) //nolint:gosec // the file the user asked to edit
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	st, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	w, err := ParseWorkspace(path, data)
	if err != nil {
		return nil, err
	}
	w.file.Mode = st.Mode().Perm()
	return w, nil
}

// ParseWorkspace splits data into documents and finds its objects.
func ParseWorkspace(path string, data []byte) (*Workspace, error) {
	f, err := ParseFile(path, data)
	if err != nil {
		return nil, err
	}
	idx := f.Objects()
	if len(idx) == 0 {
		return nil, fmt.Errorf("%s has no objects", path)
	}
	w := &Workspace{file: f, jr: &journal{limit: historyLimit}}
	emptyList := false
	for _, i := range idx {
		var n yaml.Node
		if err := yaml.Unmarshal([]byte(f.Body(i)), &n); err != nil {
			return nil, newSyntaxError(path, shiftLines(err.Error(), f.lineOf(i)))
		}
		if l := newListDoc(f, i, &n); l != nil {
			items := l.objects()
			emptyList = emptyList || len(items) == 0
			w.objects = append(w.objects, items...)
			w.lists = append(w.lists, l)
			continue
		}
		w.objects = append(w.objects, newObject(f, i, &n))
	}
	if len(w.objects) == 0 && emptyList {
		return nil, fmt.Errorf("%s: the List has no items", path)
	}
	for _, o := range w.objects {
		w.slots = append(w.slots, slot{chunk: o.index, list: o.list, item: o.item})
		w.adopt(o)
	}
	w.place()
	w.saved = append([]*Object(nil), w.objects...)
	w.cur = w.FirstOpenable()
	return w, nil
}

var lineRef = regexp.MustCompile(`line (\d+)`)

// SyntaxError is a YAML document the parser rejects.
type SyntaxError struct {
	Path    string
	Line    int    // file line, 0 when the parser gave none
	Message string // the parser's message without the line
	text    string // the parser's message as it was
}

func (e *SyntaxError) Error() string { return e.Path + ": " + e.text }

var parserLine = regexp.MustCompile(`^yaml: line (\d+): (.*)$`)

func newSyntaxError(path, msg string) *SyntaxError {
	e := &SyntaxError{Path: path, Message: strings.TrimPrefix(msg, "yaml: "), text: msg}
	if m := parserLine.FindStringSubmatch(msg); m != nil {
		e.Line, _ = strconv.Atoi(m[1])
		e.Message = m[2]
	}
	return e
}

// shiftLines adds offset to the line numbers of a parser message, so they
// count from the start of the file.
func shiftLines(msg string, offset int) string {
	return lineRef.ReplaceAllStringFunc(msg, func(s string) string {
		n, _ := strconv.Atoi(strings.TrimPrefix(s, "line "))
		return "line " + strconv.Itoa(n+offset)
	})
}

// lineOf is the number of lines before the body of chunk i.
func (f *File) lineOf(i int) int {
	n := 0
	for j, c := range f.chunks {
		n += strings.Count(c.Sep, "\n")
		if j == i {
			return n
		}
		n += strings.Count(c.Body, "\n")
	}
	return n
}

// Path is the file path as the user gave it.
func (w *Workspace) Path() string { return w.file.Path }

// File is the split file.
func (w *Workspace) File() *File { return w.file }

// Objects are the objects of the file.
func (w *Workspace) Objects() []*Object { return w.objects }

// Current is the object being edited.
func (w *Workspace) Current() *Object { return w.objects[w.cur] }

// Len is the number of objects.
func (w *Workspace) Len() int { return len(w.objects) }

// Index is the position of the current object.
func (w *Workspace) Index() int { return w.cur }

// FirstOpenable is the position of the first object that is not
// StateInvalid, 0 when there is none.
func (w *Workspace) FirstOpenable() int {
	for i, o := range w.objects {
		if o.State() != StateInvalid {
			return i
		}
	}
	return 0
}

// SetCurrent makes object i the current one. An object that cannot be
// opened is refused with its reason.
func (w *Workspace) SetCurrent(i int) error {
	if i < 0 || i >= len(w.objects) {
		return fmt.Errorf("no object %d", i+1)
	}
	if o := w.objects[i]; o.State() == StateInvalid {
		return fmt.Errorf("%s cannot be opened: %s", o.Identity(), o.Reason())
	}
	w.cur = i
	return nil
}

// Next moves to the next openable object, without wrapping.
func (w *Workspace) Next() (moved bool) { return w.step(1) }

// Prev moves to the previous openable object, without wrapping.
func (w *Workspace) Prev() (moved bool) { return w.step(-1) }

func (w *Workspace) step(d int) bool {
	for i := w.cur + d; i >= 0 && i < len(w.objects); i += d {
		if w.objects[i].State() != StateInvalid {
			w.cur = i
			return true
		}
	}
	return false
}

// Find returns the openable object that best matches query, searching from
// the one after the current object and wrapping once: first "Kind name"
// and "Kind/name", then "namespace/name".
func (w *Workspace) Find(query string) (int, bool) {
	for tier := 0; tier < 2; tier++ {
		for k := 1; k <= len(w.objects); k++ {
			i := (w.cur + k) % len(w.objects)
			o := w.objects[i]
			if o.State() == StateInvalid {
				continue
			}
			cands := []string{o.Kind() + " " + o.Name(), o.Kind() + "/" + o.Name()}
			if tier == 1 {
				cands = []string{o.Namespace() + "/" + o.Name()}
			}
			if _, ok := catalog.MatchText(query, cands...); ok {
				return i, true
			}
		}
	}
	return 0, false
}

// matchObject is the position in fresh of the object that old[i] became
// after a reload: the same position when kind and name still match, else
// the first object with them, else i clamped to the objects there are.
func matchObject(old []*Object, i int, fresh []*Object) int {
	if len(fresh) == 0 {
		return 0
	}
	if i >= 0 && i < len(old) {
		same := func(o *Object) bool { return o.Kind() == old[i].Kind() && o.Name() == old[i].Name() }
		if i < len(fresh) && same(fresh[i]) {
			return i
		}
		for j, o := range fresh {
			if same(o) {
				return j
			}
		}
	}
	return min(max(i, 0), len(fresh)-1)
}

// New reports a file that does not exist on disk yet.
func (w *Workspace) New() bool { return w.file.isNew }

// Dirty reports unsaved changes in any object; a new file is dirty until
// it is saved.
func (w *Workspace) Dirty() bool {
	if w.file.isNew {
		return true
	}
	for _, o := range w.objects {
		if o.Dirty() {
			return true
		}
	}
	return !slices.Equal(w.objects, w.saved)
}

// ErrJSON refuses to save a JSON file.
var ErrJSON = errors.New("saving JSON files is not supported yet; use --print")

// Diagnostic is a problem of an object with its line in the file (0 when
// the problem has no line).
type Diagnostic struct {
	Object  int
	File    string
	Line    int
	Problem validate.Problem
}

// Diagnostics are the problems of the bound objects with file lines, by
// object and then as validate.Sort orders them.
func (w *Workspace) Diagnostics() []Diagnostic {
	var out []Diagnostic
	for i := range w.objects {
		out = append(out, w.objectDiagnostics(i)...)
	}
	return out
}

func (w *Workspace) objectDiagnostics(i int) []Diagnostic {
	o := w.objects[i]
	if !o.Bound() {
		return nil
	}
	ps := append([]validate.Problem(nil), o.sess.Problems()...)
	validate.Sort(ps)
	var out []Diagnostic
	for _, p := range ps {
		line := 0
		if p.Line > 0 {
			line = o.baseLine() + p.Line
		}
		out = append(out, Diagnostic{Object: i, File: w.SourceName(), Line: line, Problem: p})
	}
	return out
}
