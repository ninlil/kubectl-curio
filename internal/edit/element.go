package edit

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/ninlil/kubectl-curio/internal/schema"
)

// array returns the sequence node at arrPath, creating it (and missing
// parents) when create is set.
func (e *Editor) array(arrPath Path, create bool) (*yaml.Node, error) {
	if len(arrPath) == 0 {
		return nil, errors.New("the object is not a list")
	}
	if !create {
		n := e.node(arrPath)
		if n == nil || n.Kind != yaml.SequenceNode {
			return nil, fmt.Errorf("%s is not a list in the file", arrPath.Display())
		}
		return n, nil
	}
	parent, pf, known, err := e.ensure(arrPath[:len(arrPath)-1])
	if err != nil {
		return nil, err
	}
	if parent.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("%s is not an object in the file", arrPath[:len(arrPath)-1].Display())
	}
	arr := e.child(parent, pf, known, arrPath[len(arrPath)-1], yaml.SequenceNode)
	if arr.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("%s is not a list in the file", arrPath.Display())
	}
	return arr, nil
}

// InsertElement inserts an empty object at after+1 of the array at arrPath
// (after -1 inserts it first), creating the array when unset, and returns
// the new element's path. The element is expanded.
func (e *Editor) InsertElement(arrPath Path, arr schema.Field, after int) (Path, error) {
	if !arr.Array || arr.Base != "object" {
		return nil, fmt.Errorf("%s is not a list of objects", arr.Name)
	}
	return e.insertNode(arrPath, after, &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"})
}

// insertNode inserts n at after+1 of the array at arrPath, creating it.
func (e *Editor) insertNode(arrPath Path, after int, n *yaml.Node) (Path, error) {
	a, err := e.array(arrPath, true)
	if err != nil {
		return nil, err
	}
	at := max(0, min(after+1, len(a.Content)))
	e.touch()
	e.shiftExpanded(arrPath, at, 1)
	a.Content = append(a.Content[:at], append([]*yaml.Node{n}, a.Content[at:]...)...)
	np := arrPath.Index(at)
	e.expanded[arrPath.String()] = true
	e.expanded[np.String()] = true
	return np, nil
}

// DuplicateElement inserts a deep copy of the element at p after it. A
// string first list key gets "-copy", "-copy2", ... until it is unique.
func (e *Editor) DuplicateElement(p Path, arr schema.Field) (Path, error) {
	i, ok := elementIndex(p)
	if !ok {
		return nil, errors.New("only list elements can be duplicated")
	}
	arrPath := p[:len(p)-1]
	a, err := e.array(arrPath, false)
	if err != nil {
		return nil, err
	}
	if i >= len(a.Content) {
		return nil, fmt.Errorf("no element %d", i)
	}
	cp := copyNode(a.Content[i])
	if len(arr.ListKeys) > 0 {
		uniqueKey(a, cp, arr.ListKeys[0])
	}
	np, err := e.insertNode(arrPath, i, cp)
	if err != nil {
		return nil, err
	}
	e.copyExpanded(p, np)
	return np, nil
}

// uniqueKey suffixes the string key of el so no element of a has it.
func uniqueKey(a, el *yaml.Node, key string) {
	v := mapGet(el, key)
	if v == nil || v.Kind != yaml.ScalarNode || v.ShortTag() != "!!str" {
		return
	}
	taken := make(map[string]bool, len(a.Content))
	for _, it := range a.Content {
		if kv := mapGet(it, key); kv != nil && kv.Kind == yaml.ScalarNode {
			taken[kv.Value] = true
		}
	}
	base := v.Value
	for n := 1; ; n++ {
		cand := base + "-copy"
		if n > 1 {
			cand += strconv.Itoa(n)
		}
		if !taken[cand] {
			v.Value = cand
			return
		}
	}
}

// MoveElement swaps the element at p with its neighbour d (-1 or 1) and
// returns its new path; false when it is already at that end.
func (e *Editor) MoveElement(p Path, d int) (Path, bool) {
	i, ok := elementIndex(p)
	if !ok {
		return p, false
	}
	arrPath := p[:len(p)-1]
	a := e.node(arrPath)
	j := i + d
	if a == nil || a.Kind != yaml.SequenceNode || i >= len(a.Content) || j < 0 || j >= len(a.Content) {
		return p, false
	}
	e.touch()
	a.Content[i], a.Content[j] = a.Content[j], a.Content[i]
	np := arrPath.Index(j)
	e.swapExpanded(p, np)
	return np, true
}

func elementIndex(p Path) (int, bool) {
	if len(p) == 0 {
		return 0, false
	}
	return isIndex(p[len(p)-1])
}

// subtreeKey reports whether the expansion key k is at or below prefix.
func subtreeKey(k, prefix string) (rest string, ok bool) {
	if k == prefix {
		return "", true
	}
	if strings.HasPrefix(k, prefix+".") {
		return k[len(prefix):], true
	}
	return "", false
}

// shiftExpanded moves the expansion state of the elements from index from
// on of the array at arrPath by delta.
func (e *Editor) shiftExpanded(arrPath Path, from, delta int) {
	prefix := arrPath.String() + "."
	moved := make(map[string]bool)
	for k, v := range e.expanded {
		rest, ok := strings.CutPrefix(k, prefix)
		if !ok {
			continue
		}
		seg, tail, _ := strings.Cut(rest, ".")
		i, idx := isIndex(seg)
		if !idx || i < from {
			continue
		}
		delete(e.expanded, k)
		if i+delta < 0 {
			continue
		}
		nk := arrPath.Index(i + delta).String()
		if tail != "" {
			nk += "." + tail
		}
		moved[nk] = v
	}
	for k, v := range moved {
		e.expanded[k] = v
	}
}

// swapExpanded swaps the expansion state of the subtrees at a and b.
func (e *Editor) swapExpanded(a, b Path) {
	as, bs := a.String(), b.String()
	moved := make(map[string]bool)
	for k, v := range e.expanded {
		if rest, ok := subtreeKey(k, as); ok {
			moved[bs+rest] = v
			delete(e.expanded, k)
		} else if rest, ok := subtreeKey(k, bs); ok {
			moved[as+rest] = v
			delete(e.expanded, k)
		}
	}
	for k, v := range moved {
		e.expanded[k] = v
	}
}

// dropExpanded forgets the expansion state of the element at p and moves
// that of the elements after it up by one.
func (e *Editor) dropExpanded(p Path) {
	i, ok := elementIndex(p)
	if !ok {
		return
	}
	ps := p.String()
	for k := range e.expanded {
		if _, in := subtreeKey(k, ps); in {
			delete(e.expanded, k)
		}
	}
	e.shiftExpanded(p[:len(p)-1], i+1, -1)
}

// copyExpanded gives the subtree at to the expansion state of from.
func (e *Editor) copyExpanded(from, to Path) {
	fs, ts := from.String(), to.String()
	add := make(map[string]bool)
	for k, v := range e.expanded {
		if rest, ok := subtreeKey(k, fs); ok {
			add[ts+rest] = v
		}
	}
	for k, v := range add {
		e.expanded[k] = v
	}
}

// ElementLabel is the label of element i of the array arr: "[i]" and the
// values of its list keys joined with "/", else its name, if any.
func ElementLabel(arr schema.Field, item *yaml.Node, i int) string {
	label := "[" + strconv.Itoa(i) + "]"
	keys := arr.ListKeys
	if len(keys) == 0 {
		keys = []string{"name"}
	}
	var vals []string
	for _, k := range keys {
		if v := mapGet(item, k); v != nil && v.Kind == yaml.ScalarNode && v.Value != "" {
			vals = append(vals, v.Value)
		}
	}
	if len(vals) == 0 {
		return label
	}
	return label + " " + strings.Join(vals, "/")
}

// objectArrayOf returns the array of objects at or above the row r, and
// the index to insert after.
func (s *Session) objectArrayOf(r Row) (Path, schema.Field, int, bool) {
	switch {
	case r.Kind == RowArray && r.Field.Base == "object":
		return r.Path, r.Field, r.Count - 1, true
	case r.Kind == RowElement && r.Field.Base == "object":
		arrPath := r.Path[:len(r.Path)-1]
		arr, ok := s.ed.fieldAt(arrPath)
		i, _ := elementIndex(r.Path)
		return arrPath, arr, i, ok
	}
	return nil, schema.Field{}, 0, false
}

// addElement inserts an empty object into the array at or above r and
// selects its first required field, else its first field. It reports
// whether that row takes typed text; the row is then active.
func (s *Session) addElement(arrPath Path, arr schema.Field, after int, locked bool) bool {
	if locked {
		s.err = arr.Name + " is read-only"
		return false
	}
	np, err := s.ed.InsertElement(arrPath, arr, after)
	if err != nil {
		s.err = err.Error()
		return false
	}
	s.clearMessages()
	s.ed.expandTo(np)
	s.refresh(np.String())
	s.freshElem = np
	return s.focusNew(np)
}

// focusNew selects the first required child row of the element at p, else
// its first child row, and activates it when it takes typed text.
func (s *Session) focusNew(p Path) bool {
	ps := p.String()
	first, req := -1, -1
	for i, r := range s.rows {
		if len(r.Path) != len(p)+1 || r.Path[:len(p)].String() != ps {
			continue
		}
		if first < 0 {
			first = i
		}
		if r.Required && req < 0 {
			req = i
		}
	}
	at := req
	if at < 0 {
		at = first
	}
	if at < 0 {
		return false
	}
	s.cursor = at
	if !s.CanEdit() {
		return false
	}
	if !s.Row().Set {
		s.active = true
	}
	return true
}

// Duplicate inserts a copy of the selected element after it and selects
// the copy.
func (s *Session) Duplicate() bool {
	r := s.Row()
	s.drop()
	if r.Kind != RowElement {
		s.err = "only list elements can be duplicated"
		return false
	}
	if r.Locked {
		s.err = r.Name + " is read-only"
		return false
	}
	arr, _ := s.ed.fieldAt(r.Path[:len(r.Path)-1])
	np, err := s.ed.DuplicateElement(r.Path, arr)
	if err != nil {
		s.err = err.Error()
		return false
	}
	s.selectPath(np)
	s.changedAt(np, "")
	return true
}

// MoveElement swaps the selected element with the one above (d < 0) or
// below; the cursor and the expansion state follow it.
func (s *Session) MoveElement(d int) bool {
	r := s.Row()
	s.drop()
	if r.Kind != RowElement {
		s.err = "only list elements can move"
		return false
	}
	if r.Locked {
		s.err = r.Name + " is read-only"
		return false
	}
	step := 1
	if d < 0 {
		step = -1
	}
	np, ok := s.ed.MoveElement(r.Path, step)
	if !ok {
		s.notice = "already last"
		if step < 0 {
			s.notice = "already first"
		}
		return false
	}
	s.selectPath(np)
	s.changedAt(r.Path, "") // undo selects the element back at its old place
	return true
}

// keepFresh records an added element the user moved away from: it stays,
// as one undo step.
func (s *Session) keepFresh() {
	if s.freshElem != nil {
		p := s.freshElem
		s.freshElem = nil
		s.changedAt(p, "")
	}
}

// dropFresh removes an added element nothing was filled into.
func (s *Session) dropFresh() bool {
	if s.freshElem == nil {
		return false
	}
	p := s.freshElem
	s.freshElem = nil
	s.ed.dropExpanded(p)
	s.ed.restore(s.hist.Current())
	arrPath := p[:len(p)-1]
	s.active, s.fresh = false, false
	s.selectPath(arrPath)
	return true
}
