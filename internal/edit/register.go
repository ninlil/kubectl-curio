package edit

import (
	"errors"
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/ninlil/kubectl-curio/internal/schema"
	"github.com/ninlil/kubectl-curio/internal/validate"
)

// Register is a copied value with its schema type, for paste.
type Register struct {
	Text      string // SubtreeYAML of the source
	Shape     Shape
	Type      string // display type of the source: Container, string, []Container
	Component string // schema component of an object, "" for scalars and free-form values
	Base      string
	Elem      bool   // copied from an array element
	Map       bool   // copied from a map field
	Source    string // path of the source, for messages
}

// Empty reports that nothing was copied.
func (r Register) Empty() bool { return r.Type == "" && r.Text == "" }

// ErrNothingCopied is returned by Paste with an empty register.
var ErrNothingCopied = errors.New("nothing copied yet")

// Copy builds a register from the selected row.
func (s *Session) Copy() (Register, error) {
	r := s.Row()
	text, err := s.ed.SubtreeYAML(r.Path)
	if err != nil {
		return Register{}, err
	}
	n := s.ed.node(r.Path)
	reg := Register{
		Text: text, Shape: nodeShape(n), Type: r.Type, Base: r.Field.Base,
		Elem: r.Kind == RowElement, Map: r.Kind == RowMap, Source: r.Path.Display(),
	}
	if reg.Shape != ShapeScalar {
		reg.Component = r.Field.Component
	}
	if reg.Type == "" {
		reg.Type = shapeOf(r.Field).String()
	}
	return reg, nil
}

// pasteKind is what a paste does with the target row.
type pasteKind int

const (
	pasteReplace pasteKind = iota // replace or create the target value
	pasteInsert                   // insert a new element next to the target element
	pasteAppend                   // append to (or put first in) the target array
)

// Paste puts the register r at the selected row: it replaces a field,
// inserts after an element (before with before set) or appends to an array
// (puts it first). The copy must fit the target's type; a failed paste
// changes nothing. It is one undo step and selects the pasted row.
func (s *Session) Paste(r Register, before bool) error {
	t := s.Row()
	s.drop()
	if r.Empty() {
		s.notice = ErrNothingCopied.Error()
		return ErrNothingCopied
	}
	if err := s.writable(t); err != nil {
		return err
	}
	at, err := s.paste(r, t, before)
	if err != nil {
		s.ed.restore(s.hist.Current())
		s.err = err.Error()
		s.selectPath(t.Path)
		return err
	}
	s.selectPath(at)
	s.changedAt(at, "")
	s.warnNotice()
	return nil
}

// mismatch is the error of a copy that does not fit the target type.
func mismatch(r Register, target string) error {
	return fmt.Errorf("the copy is a %s, not a %s", r.Type, target)
}

func (s *Session) paste(r Register, t Row, before bool) (Path, error) {
	kind, arrPath, elem, err := s.pastePlan(r, t)
	if err != nil {
		return nil, err
	}
	if kind == pasteReplace {
		if r.Map {
			if err := s.checkMapPaste(t, r.Text); err != nil {
				return nil, err
			}
		}
		if err := s.ed.SetSubtree(t.Path, t.Field, r.Text); err != nil {
			return nil, err
		}
		return t.Path, nil
	}
	n, err := s.pasteNode(r, elem, arrPath)
	if err != nil {
		return nil, err
	}
	after := -1
	switch {
	case kind == pasteInsert:
		i, _ := elementIndex(t.Path)
		after = i
		if before {
			after = i - 1
		}
	case !before:
		if a := s.ed.node(arrPath); a != nil {
			after = len(a.Content) - 1
		}
	}
	return s.ed.insertNode(arrPath, after, n)
}

// pastePlan decides what pasting r on t does; for inserts it returns the
// array path and the element field.
func (s *Session) pastePlan(r Register, t Row) (pasteKind, Path, schema.Field, error) {
	switch t.Kind {
	case RowElement:
		arrPath := t.Path[:len(t.Path)-1]
		if fits(r, t.Field, true) {
			return pasteInsert, arrPath, t.Field, nil
		}
		return 0, nil, schema.Field{}, mismatch(r, t.Type)
	case RowArray:
		elem := t.Field.Element(0)
		switch {
		case r.Shape == ShapeSequence && r.Type == t.Type && r.Component == t.Field.Component:
			return pasteReplace, nil, schema.Field{}, nil
		case r.Shape != ShapeSequence && fits(r, elem, true):
			return pasteAppend, t.Path, elem, nil
		case r.Shape == ShapeSequence:
			return 0, nil, schema.Field{}, mismatch(r, t.Type)
		}
		return 0, nil, schema.Field{}, mismatch(r, elem.Type)
	case RowMap:
		if r.Map && r.Type == t.Type {
			return pasteReplace, nil, schema.Field{}, nil
		}
	case RowScalar, RowEntry:
		if shapeOf(t.Field) == ShapeScalar && r.Shape == ShapeScalar || shapeOf(t.Field) != ShapeScalar && fits(r, t.Field, false) {
			return pasteReplace, nil, schema.Field{}, nil
		}
	case RowObject:
		if fits(r, t.Field, false) {
			return pasteReplace, nil, schema.Field{}, nil
		}
	}
	return 0, nil, schema.Field{}, mismatch(r, t.Type)
}

// fits reports that the register can be the value of f: a scalar for a
// scalar, an object of the same component (both free-form counts too).
func fits(r Register, f schema.Field, elem bool) bool {
	want := shapeOf(f)
	switch {
	case r.Map || r.Shape == ShapeSequence:
		return false
	case want == ShapeScalar:
		return r.Shape == ShapeScalar
	case want == ShapeAny:
		return true
	case r.Shape != ShapeMapping || f.Map:
		return false
	case r.Component == "" && f.Component == "":
		return f.FreeForm || elem && f.Base == "object"
	}
	return r.Component == f.Component
}

// pasteNode builds the node of a new element from the register, checked
// like a commit for scalars.
func (s *Session) pasteNode(r Register, elem schema.Field, arrPath Path) (*yaml.Node, error) {
	if shapeOf(elem) == ShapeScalar {
		return scalar(s.ed.Context(arrPath.Index(0)), KindOf(elem), elem, r.Text)
	}
	n, err := parseSubtree(elem, elem.Name, r.Text)
	if err != nil {
		return nil, err
	}
	if n == nil {
		return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}, nil
	}
	return n, nil
}

// checkMapPaste checks every key and value of a map copy against the place
// of the target map; the first error aborts the paste.
func (s *Session) checkMapPaste(t Row, text string) error {
	var m yaml.Node
	if err := yaml.Unmarshal([]byte(text), &m); err != nil || len(m.Content) == 0 {
		return nil
	}
	vf, _ := s.ed.schema.MapValue(t.Field)
	n := m.Content[0]
	for i := 0; i+1 < len(n.Content); i += 2 {
		key, v := n.Content[i].Value, n.Content[i+1]
		if err := validate.CheckKey(s.ed.Context(t.Path), t.Field, key); err != nil {
			return err
		}
		if v.Kind != yaml.ScalarNode {
			continue
		}
		p := t.Path.Key(key)
		if err := validate.CheckValueIn(s.ed.Context(p), vf, v.Value); err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		for _, pr := range s.ed.relaxed(validate.CheckEntry(t.Field, key, v.Value)) {
			if strings.HasSuffix(pr.Rule, "-value") && pr.Severity == validate.SeverityError {
				return errors.New(pr.Message)
			}
		}
	}
	return nil
}
