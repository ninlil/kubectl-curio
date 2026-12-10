package edit

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/ninlil/kubectl-curio/internal/schema"
	"github.com/ninlil/kubectl-curio/internal/validate"
)

// Mark is the problem marker of a row.
type Mark int

// The marks, in increasing order of severity. Info problems give none.
const (
	MarkNone Mark = iota
	MarkWarning
	MarkError
)

func markOf(s validate.Severity) Mark {
	switch s {
	case validate.SeverityError:
		return MarkError
	case validate.SeverityWarning:
		return MarkWarning
	}
	return MarkNone
}

// pathKey joins path segments with a byte that cannot be in a key typed in
// YAML, since map keys can contain dots.
func pathKey(p []string) string { return strings.Join(p, "\x1f") }

// markIndex holds the worst mark of each path and of everything below it.
type markIndex struct {
	own, inside map[string]Mark
}

// touch records a change of the document.
func (e *Editor) touch() { e.rev++ }

// Problems are the problems of the whole object (validate.CheckObject),
// computed once per change of the document.
func (e *Editor) Problems() []validate.Problem {
	if e.checked != e.rev {
		e.checked = e.rev
		e.recomputes++
		e.problems = e.relaxed(validate.CheckObject(e.schema, e.rootField, e.root))
		e.marks = markIndex{own: make(map[string]Mark), inside: make(map[string]Mark)}
		for _, p := range e.problems {
			m := markOf(p.Severity)
			if m == MarkNone {
				continue
			}
			k := pathKey(p.Path)
			e.marks.own[k] = max(e.marks.own[k], m)
			for i := range len(p.Path) {
				pk := pathKey(p.Path[:i])
				e.marks.inside[pk] = max(e.marks.inside[pk], m)
			}
		}
	}
	return e.problems
}

// Counts are the numbers of problems by severity.
func (e *Editor) Counts() validate.Counts { return validate.Count(e.Problems()) }

// mark sets the Mark of each row: its own problems, and for a collapsed
// row also those inside it.
func (e *Editor) mark(rows []Row) {
	e.Problems()
	for i := range rows {
		k := pathKey(rows[i].Path)
		m := e.marks.own[k]
		if rows[i].Expandable && !rows[i].Expanded {
			m = max(m, e.marks.inside[k])
		}
		rows[i].Mark, rows[i].OwnMark = m, m
		if rows[i].Expandable && !rows[i].Expanded {
			rows[i].OwnMark = e.marks.own[k]
		}
	}
}

// markSkipped rolls the worst problem of each field the unset filter left
// out up to its parent row, which is visible and open, so a required field
// that is not shown still shows in the tree. Only Mark changes: OwnMark
// tints the row, and the parent has no problem of its own.
func (e *Editor) markSkipped(rows []Row, skipped []Path) {
	if len(skipped) == 0 {
		return
	}
	at := make(map[string]int, len(rows))
	for i, r := range rows {
		at[pathKey(r.Path)] = i
	}
	for _, p := range skipped {
		k := pathKey(p)
		worst := max(e.marks.own[k], e.marks.inside[k])
		if i, ok := at[pathKey(p[:len(p)-1])]; ok {
			rows[i].Mark = max(rows[i].Mark, worst)
		}
	}
}

// fullOrder caches the row positions of a walk with every set container
// expanded: the order of problems in the list and for NextProblem.
type fullOrder struct {
	valid      bool
	rev        int
	order      schema.Order
	showHidden bool
	index      map[string]int // pathKey of a row to its position
}

func (e *Editor) fullIndex() map[string]int {
	f := e.full
	if f.valid && f.rev == e.rev && f.order == e.order && f.showHidden == e.showHidden {
		return f.index
	}
	// The order of problems does not depend on the unset filter: a problem on
	// a field that is not shown keeps its place.
	var rows []Row
	hide := e.hideUnset
	e.hideUnset, e.forceAll = false, true
	e.walk(&rows, e.rootField, e.root, nil, 1, false)
	e.hideUnset, e.forceAll = hide, false
	index := map[string]int{"": 0}
	for i, r := range rows {
		index[pathKey(r.Path)] = i + 1
	}
	e.full = fullOrder{valid: true, rev: e.rev, order: e.order, showHidden: e.showHidden, index: index}
	return index
}

// position is the place of p in the full tree: of its row, else of its
// closest ancestor that is a row.
func (e *Editor) position(p []string) int {
	index := e.fullIndex()
	for l := len(p); l >= 0; l-- {
		if i, ok := index[pathKey(p[:l])]; ok {
			return i
		}
	}
	return 0
}

// ProblemItem is one entry of the problems list.
type ProblemItem struct {
	Path     Path
	Severity validate.Severity
	Message  string
	Rule     string
	Line     int
}

// ProblemList lists the errors and warnings in the order of the full tree
// (every set object expanded, current field order), then the infos.
func (s *Session) ProblemList() []ProblemItem {
	ps := s.ed.Problems()
	type ranked struct {
		item ProblemItem
		pos  int
		info bool
	}
	rs := make([]ranked, 0, len(ps))
	for _, p := range ps {
		rs = append(rs, ranked{
			item: ProblemItem{Path: Path(p.Path), Severity: p.Severity, Message: p.Message, Rule: p.Rule, Line: p.Line},
			pos:  s.ed.position(p.Path),
			info: p.Severity == validate.SeverityInfo,
		})
	}
	sort.SliceStable(rs, func(i, j int) bool {
		a, b := rs[i], rs[j]
		switch {
		case a.info != b.info:
			return b.info
		case a.info:
			return false
		case a.pos != b.pos:
			return a.pos < b.pos
		}
		return a.item.Severity > b.item.Severity
	})
	out := make([]ProblemItem, len(rs))
	for i, r := range rs {
		out[i] = r.item
	}
	return out
}

// NextProblem selects the next (d > 0) or previous error or warning after
// the selected row in the order of ProblemList, wrapping around with a
// notice. It reports false when there is none.
func (s *Session) NextProblem(d int) bool {
	var items []ProblemItem
	for _, it := range s.ProblemList() {
		if it.Severity != validate.SeverityInfo {
			items = append(items, it)
		}
	}
	if len(items) == 0 {
		return false
	}
	cur := s.ed.position(s.Row().Path)
	next, notice := -1, ""
	if d >= 0 {
		for i, it := range items {
			if s.ed.position(it.Path) > cur {
				next = i
				break
			}
		}
		if next < 0 {
			next, notice = 0, "from the top"
		}
	} else {
		for i := len(items) - 1; i >= 0; i-- {
			if s.ed.position(items[i].Path) < cur {
				next = i
				break
			}
		}
		if next < 0 {
			next, notice = len(items)-1, "from the bottom"
		}
	}
	s.goToProblem(items[next].Path, notice)
	return true
}

// goToProblem selects the row of a problem. When the row is hidden because
// the field is unset it turns the unset filter off first, and says so;
// a problem without a row of its own selects the closest field and says so.
func (s *Session) goToProblem(p Path, wrap string) {
	reveal := s.ed.hideUnset && s.ed.unsetOnPath(p)
	if reveal {
		s.ed.SetHideUnset(false)
	}
	s.Select(p)
	var notes []string
	if wrap != "" {
		notes = append(notes, wrap)
	}
	if reveal {
		notes = append(notes, "showing unset fields to navigate to problem")
	}
	if !slices.Equal(s.Row().Path, p) {
		notes = append(notes, "no row for this problem; showing the nearest field")
	}
	s.notice = strings.Join(notes, "; ")
}

// GoToProblem selects the row of item i of ProblemList, expanding its
// ancestors.
func (s *Session) GoToProblem(i int) error {
	items := s.ProblemList()
	if i < 0 || i >= len(items) {
		return fmt.Errorf("no problem %d", i)
	}
	s.goToProblem(items[i].Path, "")
	return nil
}

// RowProblems are the problems of the selected row itself.
func (s *Session) RowProblems() []validate.Problem {
	k := pathKey(s.Row().Path)
	var out []validate.Problem
	for _, p := range s.ed.Problems() {
		if pathKey(p.Path) == k {
			out = append(out, p)
		}
	}
	return out
}

// DetailFacts are the editor's detail lines of the selected row: the
// field's facts and curated hints, then one line per problem of the row,
// and for a collapsed row what is inside it.
func (s *Session) DetailFacts() []string {
	r := s.Row()
	var out []string
	if r.Kind != RowEntry && r.Kind != RowUnknown {
		out = append(out, r.Field.Facts()...)
		if h := validate.Hint(r.Field); h != "" {
			out = append(out, "kubernetes: "+h)
		}
		if h := validate.EntryHint(r.Field); h != "" && r.Kind == RowMap {
			out = append(out, "kubernetes: "+h)
		}
	}
	for _, p := range s.RowProblems() {
		out = append(out, p.Severity.String()+": "+p.Message)
	}
	if r.Expandable && !r.Expanded {
		if in := s.inside(r.Path); in != "" {
			out = append(out, "inside: "+in)
		}
	}
	return out
}

// inside counts the errors and warnings below p, as "2 errors, 1 warning".
func (s *Session) inside(p Path) string {
	var errs, warns int
	for _, pr := range s.ed.Problems() {
		if len(pr.Path) <= len(p) || !slices.Equal(pr.Path[:len(p)], p) {
			continue
		}
		switch pr.Severity {
		case validate.SeverityError:
			errs++
		case validate.SeverityWarning:
			warns++
		}
	}
	var parts []string
	if errs > 0 {
		parts = append(parts, plural(errs, "error", "errors"))
	}
	if warns > 0 {
		parts = append(parts, plural(warns, "warning", "warnings"))
	}
	return strings.Join(parts, ", ")
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

// CanInsertDefault reports that the selected row is an unset value with an
// effective default.
func (s *Session) CanInsertDefault() bool {
	r := s.Row()
	return r.Editable && !r.Set && r.Default != ""
}

// InsertDefault sets the selected unset value to its effective default,
// validated and undone like a commit.
func (s *Session) InsertDefault() bool {
	if !s.CanInsertDefault() {
		return false
	}
	s.active = false
	return s.Commit(s.Row().Default) == nil
}

// warnNotice makes the first warning of the selected value the notice,
// unless there is one.
func (s *Session) warnNotice() {
	if s.notice != "" {
		return
	}
	for _, p := range s.RowProblems() {
		if p.Severity == validate.SeverityWarning {
			s.notice = "warning: " + p.Message
			return
		}
	}
}

// CheckInput is the error a commit of text in the selected row would give.
func (s *Session) CheckInput(text string) error {
	if s.entry.stage == StageKey {
		return s.CheckKey(text)
	}
	r := s.Row()
	if err := validate.CheckValueIn(s.ed.Context(r.Path), r.Field, text); err != nil {
		return err
	}
	return s.ed.entryValueErr(r.Path, text)
}
