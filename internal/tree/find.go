package tree

import (
	"maps"
	"slices"
	"strings"

	"github.com/ninlil/kubectl-curio/internal/schema"
)

// node is a field of the whole schema, in display order.
type node struct {
	path  []string
	field schema.Field
}

// finder is the find of a Tree. The walk of the whole schema is cached
// until the order changes.
type finder struct {
	walked    bool
	nodes     []node
	pos       map[string]int // tree-order position of each node by key
	truncated bool

	query   string // lower case
	matches [][]string
	names   int // the first names matches are name matches
}

// walk lists every field below the root in display order, opening at most
// MaxExpandAll nodes like ExpandAll. The root itself is not listed.
func (t *Tree) walk() {
	f := &t.search
	if f.walked {
		return
	}
	f.walked, f.nodes, f.pos, f.truncated = true, nil, make(map[string]int), false
	budget := MaxExpandAll
	var visit func(fl schema.Field, path []string)
	visit = func(fl schema.Field, path []string) {
		if !fl.Expandable() {
			return
		}
		if budget <= 0 {
			f.truncated = true
			return
		}
		budget--
		for _, c := range t.children(path, fl) {
			p := slices.Concat(path, []string{c.Name})
			f.pos[key(p)] = len(f.nodes)
			f.nodes = append(f.nodes, node{path: p, field: c})
			visit(c, p)
		}
	}
	visit(t.root, nil)
}

// Find sets the query and returns the number of matches. A field matches
// by its name or, after all name matches, by its description, case
// insensitive and in display order; closed rows are searched too. An empty
// q clears the find.
func (t *Tree) Find(q string) int {
	q = strings.ToLower(q)
	f := &t.search
	f.query, f.matches, f.names = q, nil, 0
	if q == "" {
		return 0
	}
	t.walk()
	var descs [][]string
	for _, n := range f.nodes {
		switch {
		case strings.Contains(strings.ToLower(n.field.Name), q):
			f.matches = append(f.matches, n.path)
		case strings.Contains(strings.ToLower(n.field.Description), q):
			descs = append(descs, n.path)
		}
	}
	f.names = len(f.matches)
	f.matches = append(f.matches, descs...)
	return len(f.matches)
}

// FindQuery is the query of the find in lower case, "" when none.
func (t *Tree) FindQuery() string { return t.search.query }

// FindCount is the number of matches.
func (t *Tree) FindCount() int { return len(t.search.matches) }

// FindTruncated reports that the find stopped at MaxExpandAll nodes.
func (t *Tree) FindTruncated() bool { return t.search.query != "" && t.search.truncated }

// FindIndex is the 1-based number of the selected row among the matches,
// 0 when it is no match.
func (t *Tree) FindIndex() int {
	k := key(t.Selected().Path)
	for i, p := range t.search.matches {
		if key(p) == k {
			return i + 1
		}
	}
	return 0
}

// FindNext selects the next match (d > 0) or the previous one (d < 0),
// opening its ancestors, and reports whether there was one and whether it
// went around the end. From a match it steps through the matches, name
// matches first; from another row it goes to the nearest name match after
// (or before) the row in display order, or to the nearest description match
// when no name matches. With d == 0 the row itself counts.
func (t *Tree) FindNext(d int) (ok, wrapped bool) {
	ms := t.search.matches
	if len(ms) == 0 {
		return false, false
	}
	if i := t.FindIndex() - 1; i >= 0 && d != 0 {
		j := i + sign(d)
		wrapped = j < 0 || j >= len(ms)
		t.Reveal(ms[(j+len(ms))%len(ms)])
		return true, wrapped
	}
	group := ms[:t.search.names]
	if len(group) == 0 {
		group = ms
	}
	p, wrapped := t.nearest(group, d)
	t.Reveal(p)
	return true, wrapped
}

// nearest is the path in group (in display order) after the selected row,
// or before it for d < 0, wrapping around the end.
func (t *Tree) nearest(group [][]string, d int) (p []string, wrapped bool) {
	here := -1
	if r := t.Selected(); len(r.Path) > 0 {
		here = t.search.pos[key(r.Path)]
	}
	if d >= 0 {
		for _, g := range group {
			if q := t.search.pos[key(g)]; q > here || d == 0 && q == here {
				return g, false
			}
		}
		return group[0], true
	}
	for i := len(group) - 1; i >= 0; i-- {
		if t.search.pos[key(group[i])] < here {
			return group[i], false
		}
	}
	return group[len(group)-1], true
}

func sign(d int) int {
	if d < 0 {
		return -1
	}
	return 1
}

// Reveal selects the field at path, opening its ancestors but not the
// field itself.
func (t *Tree) Reveal(path []string) {
	for i := 1; i < len(path); i++ {
		t.expanded[key(path[:i])] = true
	}
	t.rebuild()
	t.reselect(path)
}

// View is the cursor and the expansion state, to go back to after a find
// is cancelled.
type View struct {
	cursor   []string
	expanded map[string]bool
}

// SaveView captures the cursor and the expansion state.
func (t *Tree) SaveView() View {
	return View{cursor: t.Selected().Path, expanded: maps.Clone(t.expanded)}
}

// RestoreView goes back to a view from SaveView.
func (t *Tree) RestoreView(v View) {
	if v.expanded == nil {
		return
	}
	t.expanded = maps.Clone(v.expanded)
	t.rebuild()
	t.reselect(v.cursor)
}

// Piece is a part of a text; Match is set on the parts that match a find.
type Piece struct {
	Text  string
	Match bool
}

// SplitMatches cuts text at the case-insensitive matches of q. Text whose
// lower case form has another length is returned whole.
func SplitMatches(text, q string) []Piece {
	q = strings.ToLower(q)
	lower := strings.ToLower(text)
	if q == "" || len(lower) != len(text) {
		return []Piece{{Text: text}}
	}
	var out []Piece
	for {
		i := strings.Index(lower, q)
		if i < 0 {
			break
		}
		if i > 0 {
			out = append(out, Piece{Text: text[:i]})
		}
		out = append(out, Piece{Text: text[i : i+len(q)], Match: true})
		text, lower = text[i+len(q):], lower[i+len(q):]
	}
	if text != "" || len(out) == 0 {
		out = append(out, Piece{Text: text})
	}
	return out
}

// MarkMatches splits the name spans so the pieces that match q have Match
// set; other spans are left alone.
func MarkMatches(spans []Span, q string) []Span {
	if q == "" {
		return spans
	}
	out := make([]Span, 0, len(spans))
	for _, s := range spans {
		if s.Role != RoleName {
			out = append(out, s)
			continue
		}
		for _, p := range SplitMatches(s.Text, q) {
			out = append(out, Span{Text: p.Text, Role: s.Role, Match: p.Match})
		}
	}
	return out
}
