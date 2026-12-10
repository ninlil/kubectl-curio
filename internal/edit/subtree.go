package edit

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/ninlil/kubectl-curio/internal/schema"
)

// Shape is the YAML node kind a field takes.
type Shape int

// The shapes of a value.
const (
	ShapeScalar Shape = iota
	ShapeMapping
	ShapeSequence
	ShapeAny // free-form values without a type
)

func (s Shape) String() string {
	switch s {
	case ShapeMapping:
		return "a mapping"
	case ShapeSequence:
		return "a list"
	case ShapeAny:
		return "any value"
	}
	return "a text"
}

// shapeOf is the shape the value of f takes.
func shapeOf(f schema.Field) Shape {
	switch {
	case f.Array:
		return ShapeSequence
	case f.Map, f.Base == "object", f.Expandable():
		return ShapeMapping
	case f.Base == "" && KindOf(f) == ScalarOther:
		return ShapeAny
	}
	return ShapeScalar
}

func nodeShape(n *yaml.Node) Shape {
	switch n.Kind {
	case yaml.MappingNode:
		return ShapeMapping
	case yaml.SequenceNode:
		return ShapeSequence
	}
	return ShapeScalar
}

// SubtreeYAML is the value at p without its key: the plain text of a
// scalar, else YAML ending in a newline.
func (e *Editor) SubtreeYAML(p Path) (string, error) {
	n := e.node(p)
	name := "the object"
	if len(p) > 0 {
		name = p[len(p)-1]
	}
	if n == nil {
		return "", fmt.Errorf("nothing to copy: %s is not set", name)
	}
	if n.Kind == yaml.ScalarNode && n.ShortTag() != "!!null" {
		return n.Value, nil
	}
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(e.indent)
	if err := enc.Encode(n); err != nil {
		return "", fmt.Errorf("encoding %s: %w", name, err)
	}
	_ = enc.Close()
	return b.String(), nil
}

// parseSubtree parses text as the value of f: one YAML document whose
// shape fits the field. A nil node means null: unset the field.
func parseSubtree(f schema.Field, name, text string) (*yaml.Node, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		return nil, fmt.Errorf("invalid YAML: %s", strings.TrimPrefix(err.Error(), "yaml: "))
	}
	if doc.Kind == 0 || len(doc.Content) == 0 || isNull(doc.Content[0]) {
		return nil, nil
	}
	n := doc.Content[0]
	if want, got := shapeOf(f), nodeShape(n); want != ShapeAny && want != got {
		return nil, fmt.Errorf("%s expects %s, not %s", name, want, got)
	}
	n.HeadComment = strings.TrimSpace(n.HeadComment + "\n" + doc.HeadComment)
	return n, nil
}

// SetSubtree replaces the value at p with text: plain text for scalars
// (checked like a commit), else YAML of the field's shape. Problems deeper
// inside are left to Problems. An empty text or null unsets the field.
func (e *Editor) SetSubtree(p Path, f schema.Field, text string) error {
	if len(p) == 0 {
		return errors.New("cannot replace the object")
	}
	name := p[len(p)-1]
	if shapeOf(f) == ShapeScalar {
		if text == "" {
			e.Remove(p)
			return nil
		}
		return e.SetScalar(p, f, text)
	}
	n, err := parseSubtree(f, name, text)
	if err != nil {
		return err
	}
	if n == nil {
		if e.node(p) != nil {
			e.Remove(p)
		}
		return nil
	}
	return e.putNode(p, n)
}

// putNode stores n at p, creating missing parents; an existing node is
// changed in place and keeps its comments when n has none.
func (e *Editor) putNode(p Path, n *yaml.Node) error {
	if cur := e.node(p); cur != nil {
		e.touch()
		head, line, foot, anchor := cur.HeadComment, cur.LineComment, cur.FootComment, cur.Anchor
		*cur = *n
		if cur.HeadComment == "" {
			cur.HeadComment = head
		}
		if cur.LineComment == "" {
			cur.LineComment = line
		}
		if cur.FootComment == "" {
			cur.FootComment = foot
		}
		cur.Anchor = anchor
		return nil
	}
	parent, pf, known, err := e.ensure(p[:len(p)-1])
	if err != nil {
		return err
	}
	last := p[len(p)-1]
	if _, idx := isIndex(last); idx {
		return fmt.Errorf("no element %s", last)
	}
	if parent.Kind != yaml.MappingNode {
		return fmt.Errorf("%s is not an object in the file", p[:len(p)-1].Display())
	}
	e.touch()
	e.insertKey(parent, pf, known, last, n)
	return nil
}

// EditedText is the text from an external editor for a string scalar: when
// orig does not end in a newline, one trailing newline the editor added is
// removed.
func EditedText(orig, edited string) string {
	if strings.HasSuffix(orig, "\n") {
		return edited
	}
	if t, ok := strings.CutSuffix(edited, "\r\n"); ok {
		return t
	}
	return strings.TrimSuffix(edited, "\n")
}

// lineCount is the number of lines of a multi-line text, 1 for one line.
func lineCount(v string) int { return strings.Count(strings.TrimSuffix(v, "\n"), "\n") + 1 }

// firstLine is the first line of v.
func firstLine(v string) string {
	l, _, _ := strings.Cut(v, "\n")
	return l
}

// SubtreeYAML is the value of the selected row (Editor.SubtreeYAML).
func (s *Session) SubtreeYAML() (string, error) { return s.ed.SubtreeYAML(s.Row().Path) }

// SetSubtree replaces the value of the selected row with text, as one undo
// step. Fixed and locked rows are read-only.
func (s *Session) SetSubtree(text string) error {
	r := s.Row()
	s.drop()
	if err := s.writable(r); err != nil {
		return err
	}
	if err := s.ed.SetSubtree(r.Path, r.Field, text); err != nil {
		s.err = err.Error()
		return err
	}
	s.selectPath(r.Path)
	s.changedAt(r.Path, "")
	s.warnNotice()
	return nil
}

// writable reports an error for rows that cannot be changed.
func (s *Session) writable(r Row) error {
	if len(r.Path) == 0 || r.Locked || r.Access == schema.AccessFixed || r.Kind == RowUnknown {
		s.err = r.Name + " is read-only"
		return errors.New(s.err)
	}
	return nil
}
