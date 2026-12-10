package edit

import (
	"errors"
	"strconv"

	"go.yaml.in/yaml/v3"

	"github.com/ninlil/kubectl-curio/internal/validate"

	"github.com/ninlil/kubectl-curio/internal/schema"
)

// Session is the UI-free editing state machine shared by both editor
// prototypes: cursor, expansion, activation of unset fields, commit with
// validation, and structural changes to arrays. The UI owns the text widget
// and tells the session the widget's text when it needs it.
type Session struct {
	ed     *Editor
	rows   []Row
	cursor int
	active bool // cursor row is an unset field being filled in, or a fresh element
	fresh  bool // cursor row is an element added and not yet committed
	err    string
	notice string
	entry  entryState // two-step input of a map entry
	// freshElem is an object element just added and not yet in the history
	freshElem Path
	// onChange is told about every change, with whether it merged into
	// the previous step; the workspace's undo journal uses it.
	onChange func(merged bool)
	find     findState

	hist         *History
	baseline     string // encoded document at load or the last save
	dirtyVersion int
	dirty        bool
}

// NewSession starts at the root with every set object, array and map expanded.
func NewSession(ed *Editor) *Session {
	ed.ExpandSet()
	s := &Session{ed: ed, hist: newHistory(ed.snapshot(), historyLimit), dirtyVersion: -1}
	s.baseline = ed.YAML()
	ed.MarkSaved()
	s.refresh("")
	return s
}

// Rows returns the visible rows.
func (s *Session) Rows() []Row { return s.rows }

// Cursor is the index of the selected row.
func (s *Session) Cursor() int { return s.cursor }

// Row is the selected row.
func (s *Session) Row() Row { return s.rows[s.cursor] }

// Err is the last validation error, cleared by the next action.
func (s *Session) Err() string { return s.err }

// Notice is the last informational message, such as a step that reached a
// limit; cleared by the next action.
func (s *Session) Notice() string { return s.notice }

func (s *Session) clearMessages() { s.err, s.notice = "", "" }

// Active reports that the selected row is being filled in for the first time.
func (s *Session) Active() bool { return s.active }

// Kind is the edited object's kind.
func (s *Session) Kind() string { return s.ed.Kind() }

// Live reports that the selected row currently accepts typed text. Rows with
// an enum are never live; their value is picked from Choices.
func (s *Session) Live() bool {
	if s.entry.stage == StageKey {
		return true
	}
	r := s.Row()
	return r.Editable && r.Lines <= 1 && textKind(KindOf(r.Field)) && len(r.Field.Enum) == 0 && (r.Set || s.active)
}

// Choices are the allowed values of the selected row when it is picked from a
// list instead of typed, or nil.
func (s *Session) Choices() []string {
	if r := s.Row(); r.Editable {
		return r.Field.Enum
	}
	return nil
}

// Text is the committed text of the selected live row.
func (s *Session) Text() string {
	if s.entry.stage == StageKey {
		return s.entry.key
	}
	if s.active {
		return ""
	}
	return s.Row().Value
}

func (s *Session) textChanged(text string) bool { return text != s.Text() }

func (s *Session) refresh(keep string) {
	s.rows = s.ed.Rows()
	for i, r := range s.rows {
		if keep != "" && r.Path.String() == keep {
			s.cursor = i
			return
		}
	}
	s.cursor = max(0, min(s.cursor, len(s.rows)-1))
}

// selectAncestorOfField selects the closest ancestor row of a deleted
// schema-field row while the unset filter is on: the row is gone, so the
// selection must not slide to whatever moved into its place. Elements,
// entries and unknown keys keep the neighbor rule. Undo already falls back
// to the closest ancestor (selectPath) and a commit never unsets a field.
func (s *Session) selectAncestorOfField(r Row) bool {
	switch r.Kind {
	case RowObject, RowArray, RowMap, RowScalar:
	default:
		return false
	}
	for l := len(r.Path) - 1; l >= 0; l-- {
		want := r.Path[:l].String()
		for i, n := range s.rows {
			if n.Path.String() == want {
				s.cursor = i
				return true
			}
		}
	}
	return false
}

func (s *Session) here() string { return s.Row().Path.String() }

// Move changes the selection by d rows. Callers commit with Leave first.
func (s *Session) Move(d int) { s.MoveTo(s.cursor + d) }

// MoveTo selects row i.
func (s *Session) MoveTo(i int) {
	if s.entry.stage != StageNone {
		s.cancelEntry()
	}
	s.keepFresh()
	s.cursor = max(0, min(i, len(s.rows)-1))
	s.active, s.fresh = false, false
	s.clearMessages()
}

// Expand opens the selected object or array.
func (s *Session) Expand() {
	if r := s.Row(); r.Expandable && !r.Expanded {
		s.ed.SetExpanded(r.Path, true)
		s.refresh(s.here())
	}
}

// Collapse closes the selected node, or selects its parent when already closed.
func (s *Session) Collapse() {
	r := s.Row()
	if r.Expanded {
		s.ed.SetExpanded(r.Path, false)
		s.refresh(s.here())
		return
	}
	for i := s.cursor - 1; i >= 0; i-- {
		if s.rows[i].Depth < r.Depth {
			s.MoveTo(i)
			return
		}
	}
}

// Parent selects the parent row of the selected row.
func (s *Session) Parent() {
	d := s.Row().Depth
	for i := s.cursor - 1; i >= 0; i-- {
		if s.rows[i].Depth < d {
			s.MoveTo(i)
			return
		}
	}
}

// Toggle opens or closes the selected node.
func (s *Session) Toggle() {
	if s.Row().Expanded {
		s.Collapse()
	} else {
		s.Expand()
	}
}

// Activate starts filling in an unset field. An unset integer/string array
// gets its first element. It reports whether the row is now live, or, for a
// row with Choices, waiting for Choose or Cancel.
func (s *Session) Activate() bool {
	r := s.Row()
	switch {
	case r.Editable && !r.Set && !s.active && KindOf(r.Field) != ScalarBoolean:
		s.active = true
		s.clearMessages()
		return true
	case (r.Kind == RowArray || r.Kind == RowMap) && !r.Set:
		return s.Add()
	}
	return false
}

func (s *Session) arrayOf(r Row) (Path, schema.Field, bool) {
	switch {
	case r.Kind == RowArray && KindOf(r.Field) != ScalarOther:
		el := r.Field
		el.Array = false
		return r.Path, el, true
	case r.Kind == RowElement && r.Editable:
		return r.Path[:len(r.Path)-1], r.Field, true
	}
	return nil, schema.Field{}, false
}

// Add appends an element to the integer/string array at the cursor and
// starts editing it. On a list of objects or one of its elements it
// inserts an empty object (at the end, or after the element) and selects
// its first required field; it reports whether that field takes typed text
// and is active. On a map or one of its entries it starts the key step
// of a new entry (Stage).
func (s *Session) Add() bool {
	r := s.Row()
	if r.Kind == RowMap || r.Kind == RowEntry {
		return s.addEntry(r)
	}
	if arrPath, arr, after, ok := s.objectArrayOf(r); ok {
		s.drop()
		return s.addElement(arrPath, arr, after, r.Locked)
	}
	p, el, ok := s.arrayOf(s.Row())
	if !ok {
		return false
	}
	np, err := s.ed.AppendElement(p, el)
	if err != nil {
		s.err = err.Error()
		return false
	}
	s.refresh(np.String())
	s.active, s.fresh = true, true
	s.clearMessages()
	return true
}

// Delete removes the value of the selected row: an element, a scalar, or a
// whole array, object or map, or a map entry, also a hidden one shown with
// SetShowHidden. The root and fixed rows cannot be deleted. Parents left
// empty are removed too.
func (s *Session) Delete() bool {
	r := s.Row()
	if !r.Set || len(r.Path) == 0 || r.Access == schema.AccessFixed {
		return false
	}
	s.ed.Remove(r.Path)
	s.active, s.fresh = false, false
	s.clearMessages()
	s.refresh("")
	if s.ed.hideUnset {
		s.selectAncestorOfField(r)
	}
	s.changedAt(r.Path, "")
	return true
}

// Cancel drops an activation (removing a fresh element) and any error.
func (s *Session) Cancel() {
	if s.entry.stage != StageNone {
		s.cancelEntry()
		return
	}
	if s.dropFresh() {
		s.clearMessages()
		return
	}
	if s.fresh {
		s.ed.Remove(s.Row().Path)
		s.refresh("")
	}
	s.active, s.fresh = false, false
	s.clearMessages()
}

// Commit validates text and stores it in the selected row.
func (s *Session) Commit(text string) error {
	if s.entry.stage == StageKey {
		return s.CommitKey(text)
	}
	r := s.Row()
	if !r.Editable {
		s.err = "read-only value"
		return errors.New(s.err)
	}
	if k := KindOf(r.Field); s.active && s.entry.stage == StageNone && text == "" && (k == ScalarString || k == ScalarIntOrString) {
		s.Cancel()
		return nil
	}
	if err := s.ed.SetScalar(r.Path, r.Field, text); err != nil {
		s.err = err.Error()
		return err
	}
	key := "edit:" + r.Path.String()
	if s.fresh {
		key = ""
	}
	s.entry = entryState{}
	s.active, s.fresh = false, false
	s.clearMessages()
	s.refresh(r.Path.String())
	s.changed(key)
	s.warnNotice()
	return nil
}

// Choose stores one of the Choices in the selected row.
func (s *Session) Choose(v string) error {
	r := s.Row()
	if s.Choices() == nil {
		s.err = "no choices for this value"
		return errors.New(s.err)
	}
	if err := s.ed.SetScalar(r.Path, r.Field, v); err != nil {
		s.err = err.Error()
		return err
	}
	s.active, s.fresh = false, false
	s.clearMessages()
	s.refresh(r.Path.String())
	s.changed("edit:" + r.Path.String())
	s.warnNotice()
	return nil
}

// Leave commits pending text before the selection moves or the program
// exits; unchanged text just resolves an activation.
func (s *Session) Leave(text string) error {
	if s.entry.stage == StageKey {
		s.Cancel()
		return nil
	}
	if !s.Live() {
		return nil
	}
	if !s.textChanged(text) {
		switch {
		case s.active && s.freshElem != nil:
			s.active = false // the new element stays until the cursor leaves it
		case s.active:
			s.Cancel()
		}
		return nil
	}
	return s.Commit(text)
}

// Order is the field order of the rows.
func (s *Session) Order() schema.Order { return s.ed.Order() }

// CycleOrder switches file → conventional → alpha → file, keeping the
// selected path. Callers commit with Leave first.
func (s *Session) CycleOrder() {
	next := map[schema.Order]schema.Order{
		schema.OrderFile:         schema.OrderConventional,
		schema.OrderConventional: schema.OrderAlpha,
		schema.OrderAlpha:        schema.OrderFile,
	}
	s.reorder(func() { s.ed.SetOrder(next[s.ed.Order()]) })
}

// Normalize rewrites the document keys in conventional order, keeping the
// mode and the selected path. Callers commit with Leave first.
func (s *Session) Normalize() {
	s.reorder(s.ed.Normalize)
	s.changed("")
}

// NormalizeDisplayed rewrites keys using the current display order.
// File order leaves the document unchanged.
func (s *Session) NormalizeDisplayed() {
	if s.Order() == schema.OrderFile {
		return
	}
	s.reorder(func() { s.ed.normalizeOrder(s.Order()) })
	s.changed("")
}

func (s *Session) reorder(change func()) {
	if s.fresh || s.active {
		s.Cancel()
	}
	keep := s.here()
	change()
	s.clearMessages()
	s.refresh(keep)
}

// Finish discards an unfinished new element and returns the YAML.
func (s *Session) Finish() string {
	if s.fresh || s.active || s.freshElem != nil {
		s.Cancel()
	}
	return s.ed.YAML()
}

// YAML renders the document as committed so far.
func (s *Session) YAML() string { return s.ed.YAML() }

// CanEdit reports that the selected row takes typed text: a string, number,
// integer or int-or-string value without enum that is not read-only.
// Multi-line strings are edited with an external editor.
func (s *Session) CanEdit() bool {
	r := s.Row()
	return r.Editable && r.Lines <= 1 && textKind(KindOf(r.Field)) && len(r.Field.Enum) == 0
}

// steppable reports a row that is edited by text, an enum or a boolean.
func steppable(r Row) bool {
	k := KindOf(r.Field)
	return r.Editable && (textKind(k) || k == ScalarBoolean || len(r.Field.Enum) > 0)
}

// NextEditable selects the next (d > 0) or previous editable row, skipping
// fixed and read-only rows. It reports false at the end, without wrapping.
func (s *Session) NextEditable(d int) bool {
	step := 1
	if d < 0 {
		step = -1
	}
	for i := s.cursor + step; i >= 0 && i < len(s.rows); i += step {
		if steppable(s.rows[i]) {
			s.MoveTo(i)
			return true
		}
	}
	return false
}

// Step moves the selected value n steps (StepValue) and stores the result
// when it is valid. A step that reaches a limit sets Notice.
func (s *Session) Step(n int) bool {
	r := s.Row()
	s.clearMessages()
	if !steppable(r) {
		s.err = "read-only"
		if r.Editable {
			s.err = ErrNotSteppable.Error()
		}
		return false
	}
	cur := ""
	if r.Set {
		cur = r.Value
	}
	next, notice, err := StepValue(r.Field, cur, n)
	if err != nil {
		s.err = err.Error()
		return false
	}
	s.notice = notice
	if r.Set && next == cur {
		return false
	}
	return s.store(r, next)
}

// store validates and sets v in row r, keeping notices.
func (s *Session) store(r Row, v string) bool {
	if err := s.ed.SetScalar(r.Path, r.Field, v); err != nil {
		s.err = err.Error()
		return false
	}
	s.active, s.fresh = false, false
	s.refresh(r.Path.String())
	s.changed("edit:" + r.Path.String())
	s.warnNotice()
	return true
}

// SetBool sets the selected boolean row to v.
func (s *Session) SetBool(v bool) bool {
	r := s.Row()
	s.clearMessages()
	if !r.Editable || KindOf(r.Field) != ScalarBoolean {
		s.err = "not a boolean"
		return false
	}
	if r.Set && r.Value == strconv.FormatBool(v) {
		return false
	}
	return s.store(r, strconv.FormatBool(v))
}

// ToggleBool flips the selected boolean row; an unset one becomes the
// opposite of its default.
func (s *Session) ToggleBool() bool {
	r := s.Row()
	if !r.Editable || KindOf(r.Field) != ScalarBoolean {
		s.clearMessages()
		s.err = "not a boolean"
		if KindOf(r.Field) == ScalarBoolean {
			s.err = "read-only"
		}
		return false
	}
	if !r.Set || r.Value == "" {
		return s.SetBool(r.Field.Default != "true")
	}
	v, _, _ := validate.ParseBool(r.Value)
	return s.SetBool(!v)
}

// changed records a change made at the selected row.
func (s *Session) changed(key string) { s.changedAt(s.Row().Path, key) }

// changedAt records a change made at the row path cursor.
func (s *Session) changedAt(cursor Path, key string) {
	if s.freshElem != nil {
		key = "" // the step holds the new element: never merge it
	}
	s.freshElem = nil
	merged := s.hist.Push(s.ed.snapshot(), cursor, key)
	if s.onChange != nil {
		s.onChange(merged)
	}
}

// Undo restores the document before the last change and selects the row
// it was made at. It reports false when there is nothing to undo.
func (s *Session) Undo() bool {
	if s.freshElem != nil {
		s.Cancel()
		return true
	}
	s.drop()
	doc, cursor, ok := s.hist.Undo()
	if ok {
		s.restore(doc, cursor)
	}
	return ok
}

// Redo applies the last undone change again.
func (s *Session) Redo() bool {
	s.drop()
	doc, cursor, ok := s.hist.Redo()
	if ok {
		s.restore(doc, cursor)
	}
	return ok
}

// drop discards an unfinished element or activation and the messages.
func (s *Session) drop() {
	s.keepFresh()
	if s.fresh || s.active {
		s.Cancel()
	}
	s.clearMessages()
}

func (s *Session) restore(doc *yaml.Node, cursor Path) {
	s.ed.restore(doc)
	s.selectPath(cursor)
}

// selectPath expands to the row at path and selects it, or its closest
// ancestor that still exists.
func (s *Session) selectPath(path Path) {
	s.ed.expandTo(path)
	s.rows = s.ed.Rows()
	for l := len(path); l >= 0; l-- {
		want := path[:l].String()
		for i, r := range s.rows {
			if r.Path.String() == want {
				s.cursor = i
				return
			}
		}
	}
	s.cursor = max(0, min(s.cursor, len(s.rows)-1))
}

// Dirty reports that the document differs from the one loaded or last
// saved.
func (s *Session) Dirty() bool {
	if v := s.hist.Version(); v != s.dirtyVersion {
		s.dirtyVersion, s.dirty = v, s.ed.YAML() != s.baseline
	}
	return s.dirty
}

// MarkSaved makes the current document the baseline for Dirty and the
// Modified markers.
func (s *Session) MarkSaved() { s.markSavedAs(s.savedState()) }

// savedState is the document as it is now, for a save that finishes later.
type savedState struct {
	doc  *yaml.Node
	text string
}

func (s *Session) savedState() savedState { return savedState{doc: s.ed.snapshot(), text: s.ed.YAML()} }

// markSavedAs makes st the baseline: changes made after st was taken stay
// dirty.
func (s *Session) markSavedAs(st savedState) {
	s.baseline = st.text
	s.dirtyVersion = -1
	s.ed.base = st.doc
	s.selectPath(s.Row().Path)
}

// BaseYAML is the encoded document at load or the last save.
func (s *Session) BaseYAML() string { return s.baseline }

// GoTo selects the row of a field path such as spec.template.spec.containers.image,
// expanding its ancestors. Paths are checked against the schema like in the
// browse screen; an array of objects on the way continues at its first
// element when it has one, else the array row is selected.
func (s *Session) GoTo(path []string) error {
	if len(path) == 0 {
		return nil
	}
	chain, err := s.ed.schema.Walk(s.ed.rootField, path)
	if err != nil {
		return err
	}
	var p Path
	for i, f := range chain {
		p = p.Key(f.Name)
		if i == len(chain)-1 || !f.Array || f.Base != "object" {
			continue
		}
		n := s.ed.node(p)
		if n == nil || n.Kind != yaml.SequenceNode || len(n.Content) == 0 {
			break
		}
		p = p.Index(0)
	}
	if f := chain[len(chain)-1]; hiddenField(f, s.ed.node(p) != nil) {
		s.ed.SetShowHidden(true)
	}
	if s.ed.hideUnset && s.ed.unsetOnPath(p) {
		s.ed.SetHideUnset(false)
	}
	s.drop()
	s.selectPath(p)
	return nil
}

// SetShowHidden shows or hides the hidden fields, keeping the selection on
// the closest visible row.
func (s *Session) SetShowHidden(v bool) {
	s.drop()
	p := s.Row().Path
	s.ed.SetShowHidden(v)
	s.selectPath(p)
}

// ShowHidden reports whether hidden fields are shown.
func (s *Session) ShowHidden() bool { return s.ed.ShowHidden() }

// SetHideUnset hides or shows the fields the document does not have. A
// selected row that disappears moves the selection to its closest visible
// ancestor; showing the fields again does not bring the old selection back.
func (s *Session) SetHideUnset(v bool) {
	if v == s.ed.hideUnset {
		return
	}
	s.drop()
	p := s.Row().Path
	s.ed.SetHideUnset(v)
	s.selectPath(p)
}

// HideUnset reports whether unset fields are hidden.
func (s *Session) HideUnset() bool { return s.ed.HideUnset() }

// HiddenCount is the number of hidden fields set in the document.
func (s *Session) HiddenCount() int { return s.ed.HiddenCount() }

// Problems are the problems of the object, cached per change.
func (s *Session) Problems() []validate.Problem { return s.ed.Problems() }

// Counts are the numbers of problems by severity.
func (s *Session) Counts() validate.Counts { return s.ed.Counts() }

// Version changes with every change, undo and redo of the document.
func (s *Session) Version() int { return s.hist.Version() }

// SetOrder changes the field order, keeping the selected path.
func (s *Session) SetOrder(o schema.Order) { s.reorder(func() { s.ed.SetOrder(o) }) }

// Select selects the row at p, expanding its ancestors, or the closest
// ancestor that exists.
func (s *Session) Select(p Path) {
	s.drop()
	s.selectPath(p)
}

// ExpandBelow expands every object, array and map set below the selected row.
func (s *Session) ExpandBelow() {
	r := s.Row()
	s.ed.expandBelow(r.Field, s.ed.node(r.Path), r.Path)
	s.refresh(s.here())
}

// Editor is the edited document.
func (s *Session) Editor() *Editor { return s.ed }
