package edit

import (
	"slices"

	"go.yaml.in/yaml/v3"

	"github.com/ninlil/kubectl-curio/internal/schema"
)

// RevertAt puts the value at p back to what the document was when loaded or
// last saved: a changed value or subtree gets its base value, an added key
// or element is removed and a removed key is restored. It reports false when
// the value did not change.
func (e *Editor) RevertAt(p Path) bool {
	if len(p) == 0 {
		return false
	}
	base, cur := e.baseNode(p), e.node(p)
	if nodesEqual(base, cur) {
		return false
	}
	e.touch()
	last := p[len(p)-1]
	switch {
	case base == nil:
		e.dropAt(p)
	case cur != nil:
		*cur = *copyNode(base)
	default:
		parent, pf, known, err := e.ensure(p[:len(p)-1])
		if err != nil {
			return false
		}
		if _, isElem := isIndex(last); isElem {
			parent.Content = append(parent.Content, copyNode(base))
		} else {
			e.restoreKey(parent, pf, known, e.baseNode(p[:len(p)-1]), last, copyNode(base))
		}
	}
	return true
}

// restoreKey puts the key back after the nearest key before it in the base
// mapping that the mapping n still has, so a restored key keeps its place;
// without a base mapping it is inserted as a new key is.
func (e *Editor) restoreKey(n *yaml.Node, pf schema.Field, known bool, baseMap *yaml.Node, key string, val *yaml.Node) {
	if baseMap != nil && baseMap.Kind == yaml.MappingNode {
		at := -1
		for i := 0; i+1 < len(baseMap.Content); i += 2 {
			if baseMap.Content[i].Value == key {
				at = i
				break
			}
		}
		for i := at - 2; at >= 0 && i >= -2; i -= 2 {
			pos := 0
			if i >= 0 {
				pos = -1
				for j := 0; j+1 < len(n.Content); j += 2 {
					if n.Content[j].Value == baseMap.Content[i].Value {
						pos = j + 2
						break
					}
				}
			}
			if pos >= 0 {
				pair := []*yaml.Node{{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, val}
				n.Content = slices.Insert(n.Content, pos, pair...)
				return
			}
		}
	}
	e.insertKey(n, pf, known, key, val)
}

// dropAt removes the key or element at p, leaving the container as it is
// even when that is now empty.
func (e *Editor) dropAt(p Path) {
	parent := e.node(p[:len(p)-1])
	if parent == nil {
		return
	}
	last := p[len(p)-1]
	if i, ok := isIndex(last); ok {
		if parent.Kind == yaml.SequenceNode && i < len(parent.Content) {
			e.dropExpanded(p)
			parent.Content = slices.Delete(parent.Content, i, i+1)
		}
		return
	}
	dropKey(parent, last)
}

// Revert puts the selected row back to its value in the file as loaded or
// last saved, as one undo step (RUL-006). It reports false, with a notice
// that says why, when the row did not change or cannot be reverted.
func (s *Session) Revert() bool {
	if s.fresh || s.active || s.entry.stage != StageNone {
		s.Cancel()
	}
	r := s.Row()
	s.clearMessages()
	switch {
	case len(r.Path) == 0:
		s.notice = "select a field to revert"
		return false
	case !r.Modified:
		s.notice = "nothing to revert"
		return false
	case r.Locked:
		s.notice = "this row is read-only"
		return false
	}
	if !s.ed.RevertAt(r.Path) {
		s.notice = "nothing to revert"
		return false
	}
	s.selectPath(r.Path)
	s.changedAt(r.Path, "revert:"+r.Path.String())
	s.notice = "reverted"
	return true
}
