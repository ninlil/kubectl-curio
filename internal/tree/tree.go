// Package tree is the UI-free model of the schema tree: which rows are
// visible, which nodes are expanded and where the cursor is.
package tree

import (
	"strings"

	"github.com/ninlil/kubectl-curio/internal/schema"
)

// MaxExpandAll bounds how many nodes ExpandAll opens, so that a huge CRD can
// not freeze the UI.
const MaxExpandAll = 2000

// Row is one visible line of the tree.
type Row struct {
	Field    schema.Field
	Path     []string // field names from the root, empty for the root
	Depth    int
	Expanded bool
}

// Expandable reports whether the row has children that could be shown.
func (r Row) Expandable() bool { return r.Field.Expandable() }

// Tree holds the expansion state of one resource's schema.
type Tree struct {
	doc      *schema.Document
	root     schema.Field
	expanded map[string]bool
	kids     map[string][]schema.Field
	rows     []Row
	cursor   int
	order    schema.Order
	search   finder
}

// New creates a tree with the root's fields visible and the cursor on the
// root. OrderFile means OrderConventional, as there is no file to follow.
func New(doc *schema.Document, root schema.Field, order schema.Order) *Tree {
	t := &Tree{
		doc:      doc,
		root:     root,
		expanded: make(map[string]bool),
		kids:     make(map[string][]schema.Field),
		order:    browseOrder(order),
	}
	t.rebuild()
	return t
}

func browseOrder(o schema.Order) schema.Order {
	if o == schema.OrderFile {
		return schema.OrderConventional
	}
	return o
}

// Order is the field order of the rows.
func (t *Tree) Order() schema.Order { return t.order }

// SetOrder changes the field order, keeping the expanded nodes and the
// selected path.
func (t *Tree) SetOrder(o schema.Order) {
	o = browseOrder(o)
	if o == t.order {
		return
	}
	sel := t.Selected().Path
	t.order = o
	t.kids = make(map[string][]schema.Field)
	t.search.walked = false
	t.Find(t.search.query)
	t.rebuild()
	t.reselect(sel)
}

func key(path []string) string { return strings.Join(path, "\x1f") }

// children resolves the children of the field at path once.
func (t *Tree) children(path []string, f schema.Field) []schema.Field {
	k := key(path)
	if c, ok := t.kids[k]; ok {
		return c
	}
	c := t.doc.ChildrenIn(f, t.order)
	t.kids[k] = c
	return c
}

func (t *Tree) rebuild() {
	t.rows = t.rows[:0]
	t.add(t.root, nil, 0)
	t.cursor = max(0, min(t.cursor, len(t.rows)-1))
}

func (t *Tree) add(f schema.Field, path []string, depth int) {
	open := f.Expandable() && (depth == 0 || t.expanded[key(path)])
	t.rows = append(t.rows, Row{Field: f, Path: path, Depth: depth, Expanded: open})
	if !open {
		return
	}
	for _, c := range t.children(path, f) {
		t.add(c, append(path[:len(path):len(path)], c.Name), depth+1)
	}
}

// Rows are the visible rows, root first. The slice is reused after changes.
func (t *Tree) Rows() []Row { return t.rows }

// Cursor is the index of the selected row.
func (t *Tree) Cursor() int { return t.cursor }

// Selected is the row under the cursor.
func (t *Tree) Selected() Row { return t.rows[t.cursor] }

// MoveTo selects row i, clamped to the visible rows.
func (t *Tree) MoveTo(i int) { t.cursor = max(0, min(i, len(t.rows)-1)) }

// Move changes the selection by d rows.
func (t *Tree) Move(d int) { t.MoveTo(t.cursor + d) }

// reselect restores the cursor to the row with the given path after the
// visible rows changed.
func (t *Tree) reselect(path []string) {
	k := key(path)
	for i, r := range t.rows {
		if key(r.Path) == k {
			t.cursor = i
			return
		}
	}
}

// Expand opens the selected node. It reports whether anything changed.
func (t *Tree) Expand() bool {
	r := t.Selected()
	if !r.Expandable() || r.Expanded {
		return false
	}
	t.expanded[key(r.Path)] = true
	t.rebuild()
	t.reselect(r.Path)
	return true
}

// Collapse closes the selected node, or selects its parent when it is
// already closed or has no children.
func (t *Tree) Collapse() {
	r := t.Selected()
	if r.Expanded && r.Depth > 0 {
		delete(t.expanded, key(r.Path))
		t.rebuild()
		t.reselect(r.Path)
		return
	}
	t.Parent()
}

// Toggle opens a closed node and closes an open one.
func (t *Tree) Toggle() {
	if t.Selected().Expanded {
		t.Collapse()
	} else {
		t.Expand()
	}
}

// Parent selects the parent of the selected row; the root has none.
func (t *Tree) Parent() {
	depth := t.Selected().Depth
	for i := t.cursor - 1; i >= 0; i-- {
		if t.rows[i].Depth < depth {
			t.cursor = i
			return
		}
	}
}

// ExpandAll opens the selected node and everything below it, up to
// MaxExpandAll nodes. Recursive types stay closed because their cycle marker
// is not expandable. It reports whether the limit cut the expansion short.
func (t *Tree) ExpandAll() (truncated bool) {
	r := t.Selected()
	budget := MaxExpandAll
	var open func(f schema.Field, path []string)
	open = func(f schema.Field, path []string) {
		if !f.Expandable() || budget <= 0 {
			if f.Expandable() {
				truncated = true
			}
			return
		}
		budget--
		t.expanded[key(path)] = true
		for _, c := range t.children(path, f) {
			open(c, append(path[:len(path):len(path)], c.Name))
		}
	}
	open(r.Field, r.Path)
	t.rebuild()
	t.reselect(r.Path)
	return truncated
}

// OpenAt selects the field at path, with its ancestors and the field itself
// expanded. An empty path selects the root. A failing path leaves the tree
// unchanged and returns the schema.PathError.
func (t *Tree) OpenAt(path []string) error {
	chain, err := t.doc.Walk(t.root, path)
	if err != nil {
		return err
	}
	for i := range chain {
		t.expanded[key(namesOf(chain[:i+1]))] = true
	}
	t.rebuild()
	if len(chain) > 0 {
		t.reselect(namesOf(chain))
	} else {
		t.cursor = 0
	}
	return nil
}

// namesOf returns the field names of chain; Walk may match names ignoring
// case, so the tree keys come from the fields and not from the input.
func namesOf(chain []schema.Field) []string {
	out := make([]string, len(chain))
	for i, f := range chain {
		out[i] = f.Name
	}
	return out
}
