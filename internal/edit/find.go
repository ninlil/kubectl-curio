package edit

import (
	"maps"
	"strings"

	"github.com/ninlil/kubectl-curio/internal/schema"
)

// AllRows are the rows with every set object, array and map expanded:
// unset containers stay closed, and hidden fields are rows only while they
// are shown.
func (e *Editor) AllRows() []Row {
	rows := []Row{{
		Name: e.rootField.Name, Type: e.rootField.Type, Kind: RowObject, Set: true,
		Expandable: true, Expanded: true, Field: e.rootField,
	}}
	e.forceAll = true
	e.walk(&rows, e.rootField, e.root, nil, 1, false)
	e.forceAll = false
	return rows
}

// findState is the find of a Session, cached per change.
type findState struct {
	query      string
	version    int
	rev        int
	order      schema.Order
	showHidden bool
	hideUnset  bool
	matches    []Path
}

// matches reports a row whose name, label or value contains q (lower
// case).
func (r Row) matches(q string) bool {
	return strings.Contains(strings.ToLower(r.Name), q) ||
		strings.Contains(strings.ToLower(r.Label), q) ||
		strings.Contains(strings.ToLower(r.Value), q)
}

// Find sets the query of the find and returns the number of matches: rows
// of AllRows whose key name, element label or value contains q, case
// insensitive, in display order. An empty q clears the find.
func (s *Session) Find(q string) int {
	q = strings.ToLower(q)
	f := &s.find
	if q == f.query && f.version == s.Version() && f.rev == s.ed.rev && f.order == s.ed.order && f.showHidden == s.ed.showHidden && f.hideUnset == s.ed.hideUnset && q != "" {
		return len(f.matches)
	}
	*f = findState{query: q, version: s.Version(), rev: s.ed.rev, order: s.ed.order, showHidden: s.ed.showHidden, hideUnset: s.ed.hideUnset}
	if q == "" {
		return 0
	}
	for _, r := range s.ed.AllRows() {
		if len(r.Path) > 0 && r.matches(q) {
			f.matches = append(f.matches, r.Path)
		}
	}
	return len(f.matches)
}

// FindQuery is the query of the find, "" when none.
func (s *Session) FindQuery() string { return s.find.query }

// FindCount is the number of matches of the find, recomputed after a change.
func (s *Session) FindCount() int { return s.Find(s.find.query) }

// FindIndex is the 1-based number of the selected row among the matches,
// 0 when it is no match.
func (s *Session) FindIndex() int {
	s.FindCount()
	here := s.Row().Path.String()
	for i, p := range s.find.matches {
		if p.String() == here {
			return i + 1
		}
	}
	return 0
}

// FindNext returns the next match after the row at from (d > 0), or the
// previous one, in the order of AllRows; wrapped reports that it went
// around the end. With d == 0 the row at from itself counts.
func (s *Session) FindNext(d int, from Path) (p Path, ok, wrapped bool) {
	if s.FindCount() == 0 {
		return nil, false, false
	}
	ms := s.find.matches
	pos := s.ed.position(from)
	switch {
	case d >= 0:
		for _, m := range ms {
			if mp := s.ed.position(m); mp > pos || d == 0 && mp == pos {
				return m, true, false
			}
		}
		return ms[0], true, true
	default:
		for i := len(ms) - 1; i >= 0; i-- {
			if s.ed.position(ms[i]) < pos {
				return ms[i], true, false
			}
		}
		return ms[len(ms)-1], true, true
	}
}

// View is the cursor and expansion state, to go back to after a find is
// cancelled.
type View struct {
	cursor   Path
	expanded map[string]bool
}

// SaveView captures the cursor and the expansion state.
func (s *Session) SaveView() View {
	return View{cursor: s.Row().Path, expanded: maps.Clone(s.ed.expanded)}
}

// RestoreView goes back to a view from SaveView.
func (s *Session) RestoreView(v View) {
	if v.expanded == nil {
		return
	}
	s.ed.expanded = maps.Clone(v.expanded)
	s.selectPath(v.cursor)
}

// MarkMatches splits spans so the pieces that contain q (case
// insensitive) have Match set. A match does not cross two spans.
func MarkMatches(spans []Span, q string) []Span {
	if q == "" {
		return spans
	}
	q = strings.ToLower(q)
	out := make([]Span, 0, len(spans))
	for _, sp := range spans {
		if sp.Role == RoleGlyph {
			out = append(out, sp)
			continue
		}
		text, lower := sp.Text, strings.ToLower(sp.Text)
		for {
			i := strings.Index(lower, q)
			if i < 0 || len(lower) != len(text) {
				break
			}
			if i > 0 {
				out = append(out, Span{Text: text[:i], Role: sp.Role})
			}
			out = append(out, Span{Text: text[i : i+len(q)], Role: sp.Role, Match: true})
			text, lower = text[i+len(q):], lower[i+len(q):]
		}
		if text != "" {
			out = append(out, Span{Text: text, Role: sp.Role})
		}
	}
	return out
}
