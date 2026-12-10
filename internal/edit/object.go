package edit

import (
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/ninlil/kubectl-curio/internal/schema"
	"github.com/ninlil/kubectl-curio/internal/validate"
)

// Object is one document of a file that holds a Kubernetes object.
type Object struct {
	file   *File
	index  int        // chunk of the file
	node   *yaml.Node // parsed document, as loaded
	indent int        // mapping indent detected in the raw text
	ed     *Editor
	sess   *Session
	relax  bool     // see Workspace.SetRelax
	reason string   // why the object cannot be opened, "" while it can
	list   *listDoc // the List document the object is an item of, nil for a document
	item   int      // position among the items of list
	raw    string   // the object's own text as loaded or saved, when hasRaw
	hasRaw bool

	jr *journal // the workspace's undo journal, see Workspace.adopt
}

// ObjState is how far an object is on its way to being editable.
type ObjState int

// The object states.
const (
	StateUnbound ObjState = iota // waiting for its schema
	StateBound                   // has a Session
	StateInvalid                 // cannot be opened; Reason says why
)

// reasonNotObject is the reason of a document that is no Kubernetes object.
const reasonNotObject = "not an object"

// BindError says why an object cannot be bound to a schema.
type BindError struct {
	APIVersion, Kind, Reason string
}

func (e *BindError) Error() string { return e.Reason }

func newObject(f *File, index int, node *yaml.Node) *Object {
	return classify(&Object{file: f, index: index, node: node, indent: detectIndent(f.Body(index)), raw: f.Body(index), hasRaw: true})
}

func classify(o *Object) *Object {
	// a mapping with one of the two keys stays a candidate: Bind says which is missing
	if r := o.root(); r == nil || r.Kind != yaml.MappingNode || mapGet(r, "apiVersion") == nil && mapGet(r, "kind") == nil {
		o.reason = reasonNotObject
	}
	return o
}

// State is the object's state: unbound until Bind succeeds, invalid when
// it cannot be bound or is no object.
func (o *Object) State() ObjState {
	switch {
	case o.reason != "":
		return StateInvalid
	case o.sess != nil:
		return StateBound
	}
	return StateUnbound
}

// Reason says why a StateInvalid object cannot be opened.
func (o *Object) Reason() string { return o.reason }

// SetInvalid marks the object as not openable, for example when the
// schema of its apiVersion cannot be loaded. A bound object is kept.
func (o *Object) SetInvalid(reason string) {
	if o.sess == nil {
		o.reason = reason
	}
}

// Namespace is the object's metadata.namespace, "" when missing.
func (o *Object) Namespace() string { return scalarAt(mapGet(o.root(), "metadata"), "namespace") }

// Identity is "Kind name", "Kind" when the object has no name, and the
// reason when the document has no kind.
func (o *Object) Identity() string {
	kind := o.Kind()
	switch name := o.Name(); {
	case kind == "":
		if o.reason != "" {
			return o.reason
		}
		return "?"
	case name == "":
		return kind
	default:
		return kind + " " + name
	}
}

// Counts are the problem counts of a bound object, zero otherwise.
func (o *Object) Counts() validate.Counts {
	if o.sess == nil {
		return validate.Counts{}
	}
	return o.sess.Counts()
}

func (o *Object) root() *yaml.Node {
	if o.ed != nil && len(o.ed.doc.Content) == 1 {
		return o.ed.doc.Content[0] // the object as it is now: a name can change
	}
	if o.node.Kind == yaml.DocumentNode && len(o.node.Content) == 1 {
		return o.node.Content[0]
	}
	return nil
}

// APIVersion is the object's apiVersion, "" when missing.
func (o *Object) APIVersion() string { return scalarAt(o.root(), "apiVersion") }

// Kind is the object's kind, "" when missing.
func (o *Object) Kind() string { return scalarAt(o.root(), "kind") }

// Name is the object's metadata.name, "" when missing.
func (o *Object) Name() string { return scalarAt(mapGet(o.root(), "metadata"), "name") }

// Bound reports that the object has a schema and a Session.
func (o *Object) Bound() bool { return o.sess != nil }

// Session is the editing session of a bound object, nil before Bind.
func (o *Object) Session() *Session { return o.sess }

// Indent is the mapping indentation the object is saved with.
func (o *Object) Indent() int { return o.indent }

// Bind binds the object to its resource in doc by apiVersion and kind and
// starts its Session.
func (o *Object) Bind(doc *schema.Document) error {
	av, kind := o.APIVersion(), o.Kind()
	fail := func(reason string) error {
		o.reason = reason
		return &BindError{APIVersion: av, Kind: kind, Reason: reason}
	}
	root := o.root()
	switch {
	case root == nil || root.Kind != yaml.MappingNode:
		return fail("the document is not a mapping")
	case av == "":
		return fail("the object has no apiVersion")
	case kind == "":
		return fail("the object has no kind")
	case kind == "List":
		return fail("a List needs apiVersion v1 and an items sequence")
	case strings.HasSuffix(kind, "List") && mapGet(root, "items") != nil:
		return fail("typed lists such as " + kind + " are not supported; use kubectl get -o yaml, which writes a List")
	}
	ed, err := newEditorNode(doc, copyNode(o.node))
	if err != nil {
		return fail("the schema of " + av + " has no kind " + kind)
	}
	ed.SetIndent(o.indent)
	ed.SetRelax(o.relax)
	o.ed, o.sess, o.reason = ed, NewSession(ed), ""
	if o.jr != nil {
		o.sess.onChange = func(merged bool) { o.jr.change(o, merged) }
	}
	return nil
}

// bindChecked binds the object to doc, or reports that doc could not be
// loaded (loadErr) as the reason it cannot be bound. A BindError is
// returned for every failure, so the object is StateInvalid.
func (o *Object) bindChecked(doc *schema.Document, loadErr error) error {
	if loadErr != nil {
		reason := "schema for " + o.APIVersion() + " could not be loaded: " + loadErr.Error()
		o.reason = reason
		return &BindError{APIVersion: o.APIVersion(), Kind: o.Kind(), Reason: reason}
	}
	return o.Bind(doc)
}

// Dirty reports changes since the object was loaded or saved.
func (o *Object) Dirty() bool { return o.sess != nil && o.sess.Dirty() }

// patchedText is the raw text of a changed object with its changed scalars
// replaced in place, with the file's line endings. It reports false when
// the object has to be encoded instead (RUL-003).
func (o *Object) patchedText() (string, bool) {
	if !o.Dirty() || !o.hasRaw || o.list != nil {
		return "", false
	}
	return patchDocument(o.raw, o.node, &o.ed.doc)
}

// Text is the object as it would be saved: its raw text when unchanged,
// the raw text with the changed values replaced when only values changed,
// else the encoded object. Line endings are \n.
func (o *Object) Text() string {
	switch {
	case o.Dirty():
		if t, ok := o.patchedText(); ok {
			return strings.ReplaceAll(t, "\r\n", "\n")
		}
		return o.ed.YAML()
	case o.hasRaw:
		return strings.ReplaceAll(o.raw, "\r\n", "\n")
	}
	return encodeNode(o.node, o.indent)
}

// TextBase is the text the changed lines of Text are counted against: the
// object's own text when Text patches it, else the encoded document at
// load or the last save.
func (o *Object) TextBase() string {
	if _, ok := o.patchedText(); ok {
		return strings.ReplaceAll(o.raw, "\r\n", "\n")
	}
	if o.sess == nil {
		return ""
	}
	return o.sess.BaseYAML()
}

// keyLine matches a block mapping key line and captures its indentation.
var keyLine = regexp.MustCompile(`^( *)[^\s#\-][^:]*:(\s|$)`)

// detectIndent returns the smallest positive indentation of a mapping key
// line in raw, else 2.
func detectIndent(raw string) int {
	best := 0
	for _, l := range strings.Split(raw, "\n") {
		m := keyLine.FindStringSubmatch(l)
		if m == nil || len(m[1]) == 0 {
			continue
		}
		if n := len(m[1]); best == 0 || n < best {
			best = n
		}
	}
	if best == 0 {
		return 2
	}
	return best
}

// baseLine is the number of file lines before the document the object's
// own line numbers count from.
func (o *Object) baseLine() int { return o.file.lineOf(o.index) }

// FirstLine is the file line the object starts on: the first line of its
// document, or the line of its item in a List.
func (o *Object) FirstLine() int {
	if r := o.root(); o.list != nil && r != nil && r.Line > 0 {
		return o.baseLine() + r.Line
	}
	return o.baseLine() + 1
}
