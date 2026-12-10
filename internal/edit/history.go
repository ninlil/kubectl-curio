package edit

import "go.yaml.in/yaml/v3"

// historyLimit is the number of states kept per object.
const historyLimit = 200

type histState struct {
	doc    *yaml.Node
	cursor Path   // the row the change was made at
	key    string // coalescing key, "" for changes that never coalesce
}

// History is the undo and redo stack of one document. States are deep
// copies and are never changed after Push.
type History struct {
	states  []histState
	pos     int
	limit   int
	version int
}

func newHistory(doc *yaml.Node, limit int) *History {
	return &History{states: []histState{{doc: doc}}, limit: max(limit, 2)}
}

// Push records a new state after the current one and drops the redo tail.
// A state with the same non-empty key as the current one replaces it, so
// repeated steps or commits on one row are one undo step; merged reports
// that.
func (h *History) Push(doc *yaml.Node, cursor Path, key string) (merged bool) {
	h.states = h.states[:h.pos+1]
	st := histState{doc: doc, cursor: cursor, key: key}
	if key != "" && h.pos > 0 && h.states[h.pos].key == key {
		h.states[h.pos] = st
		merged = true
	} else {
		h.states = append(h.states, st)
	}
	if len(h.states) > h.limit {
		h.states = h.states[len(h.states)-h.limit:]
	}
	h.pos = len(h.states) - 1
	h.version++
	return merged
}

// Undo steps back and returns the earlier document and the cursor of the
// undone change.
func (h *History) Undo() (*yaml.Node, Path, bool) {
	if h.pos == 0 {
		return nil, nil, false
	}
	cursor := h.states[h.pos].cursor
	h.pos--
	h.version++
	return h.states[h.pos].doc, cursor, true
}

// Redo steps forward again and returns the document and its cursor.
func (h *History) Redo() (*yaml.Node, Path, bool) {
	if h.pos == len(h.states)-1 {
		return nil, nil, false
	}
	h.pos++
	h.version++
	return h.states[h.pos].doc, h.states[h.pos].cursor, true
}

// Current is the document of the current state.
func (h *History) Current() *yaml.Node { return h.states[h.pos].doc }

// Version changes with every Push, Undo and Redo.
func (h *History) Version() int { return h.version }

// copyNode deep-copies a node tree, keeping aliases pointing at the copies
// of their anchors.
func copyNode(n *yaml.Node) *yaml.Node {
	seen := make(map[*yaml.Node]*yaml.Node)
	var cp func(n *yaml.Node) *yaml.Node
	cp = func(n *yaml.Node) *yaml.Node {
		if n == nil {
			return nil
		}
		if c, ok := seen[n]; ok {
			return c
		}
		c := *n
		seen[n] = &c
		if n.Content != nil {
			c.Content = make([]*yaml.Node, len(n.Content))
			for i, k := range n.Content {
				c.Content[i] = cp(k)
			}
		}
		c.Alias = cp(n.Alias)
		return &c
	}
	return cp(n)
}
