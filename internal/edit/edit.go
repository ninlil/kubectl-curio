// Package edit is the UI-free editing core: the edited YAML document, the
// flattened row tree, and the Session state machine that UIs drive.
package edit

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/ninlil/kubectl-curio/internal/schema"
	"github.com/ninlil/kubectl-curio/internal/term"
	"github.com/ninlil/kubectl-curio/internal/validate"
)

// Path addresses a value in the edited document: object keys, and "[i]" for
// array elements. The empty path is the document root.
type Path []string

// Key returns the path of a child field.
func (p Path) Key(k string) Path { return append(append(Path(nil), p...), k) }

// Index returns the path of an array element.
func (p Path) Index(i int) Path { return append(append(Path(nil), p...), fmt.Sprintf("[%d]", i)) }

func (p Path) String() string { return strings.Join(p, ".") }

// Display shows a path for people: spec.containers[0].name; the object
// itself is "(object)".
func (p Path) Display() string {
	if len(p) == 0 {
		return "(object)"
	}
	return strings.ReplaceAll(p.String(), ".[", "[")
}

func isIndex(seg string) (int, bool) {
	if len(seg) < 3 || seg[0] != '[' || seg[len(seg)-1] != ']' {
		return 0, false
	}
	i, err := strconv.Atoi(seg[1 : len(seg)-1])
	return i, err == nil
}

// ScalarKind is the editable kind of a value; ScalarOther is read-only.
type ScalarKind int

// The kinds of scalar the editor can change.
const (
	ScalarOther ScalarKind = iota
	ScalarString
	ScalarInteger
	ScalarIntOrString
	ScalarBoolean
	ScalarNumber
)

// KindOf classifies the value type of a field (the element type for arrays).
func KindOf(f schema.Field) ScalarKind {
	switch {
	case f.Format == validate.IntOrString, f.ScalarComponent == validate.QuantityComponent:
		return ScalarIntOrString
	case f.Base == "integer":
		return ScalarInteger
	case f.Base == "number":
		return ScalarNumber
	case f.Base == "boolean":
		return ScalarBoolean
	case f.Base == "string":
		return ScalarString
	}
	return ScalarOther
}

// textKind reports a kind edited as typed text.
func textKind(k ScalarKind) bool {
	return k == ScalarString || k == ScalarInteger || k == ScalarNumber || k == ScalarIntOrString
}

// RowKind is how a row is shown and which operations it supports.
type RowKind int

// The kinds of row in the flattened editor tree.
const (
	RowObject  RowKind = iota // object field, expandable
	RowArray                  // array field; elements are RowElement
	RowElement                // array element: scalar (editable) or object
	RowScalar                 // scalar field
	RowMap                    // map field; entries are RowEntry
	RowEntry                  // map entry: key and value
	RowUnknown                // key the schema does not have, read-only
)

// Row is one visible line of the flattened editor tree.
type Row struct {
	Path       Path
	Depth      int
	Name       string
	Type       string
	Kind       RowKind
	Value      string // scalar text, empty when unset
	Set        bool   // present in the document
	Editable   bool   // scalar value or element the user can change
	Expandable bool
	Expanded   bool
	Required   bool
	Count      int // elements or entries
	Field      schema.Field
	Access     schema.Access
	Hidden     bool   // hidden by default or deprecated: drawn dimmed
	Locked     bool   // status or system field, or below one: read-only
	Label      string // drawn instead of Name: "[0] nginx" for object elements
	Lines      int    // lines of a multi-line string; Value is its first line
	Modified   bool   // differs from the document as last loaded or saved
	// Mark is the worst problem of the row, and for a collapsed row the
	// worst inside it too; OwnMark counts the row's own problems only.
	Mark, OwnMark Mark
	// Default is the effective default of an unset scalar, "" when none.
	Default string
	// Decoded is the summary of a base64 value, DecodedFull its text for
	// the details pane; both are empty unless the decoded view is on.
	Decoded, DecodedFull string
}

// Role says what a piece of a row is, so each UI can map it to its own
// theme: syntax-aware coloring without the UIs knowing about the schema.
type Role int

// The roles a row is built from.
const (
	RoleGlyph       Role = iota // indent and expand/collapse indicator
	RoleKey                     // field name
	RolePunct                   // ": "
	RoleString                  // string value
	RoleNumber                  // integer or number value
	RoleOther                   // other scalar values, e.g. booleans
	RolePlaceholder             // "(unset)"
	RoleType                    // type name shown as a hint
	RoleNote                    // count, line count or other hint that is not a datatype
	RoleDecoded                 // the decoded text of a base64 value
	RoleCount                   // number of roles
)

// Span is a piece of row text with its role.
type Span struct {
	Text  string
	Role  Role
	Match bool // a hit of the find (MarkMatches)
}

// Spans splits the row into styled pieces. With live set, the value is left
// out because the UI draws a text input there.
func (r Row) Spans(g term.Glyphs, live bool) []Span {
	glyph := " "
	if r.Expandable {
		glyph = g.Collapsed
		if r.Expanded {
			glyph = g.Expanded
		}
	}
	name := r.Name
	if r.Label != "" {
		name = r.Label
	}
	if r.Required {
		name += "*"
	}
	spans := []Span{
		{Text: strings.Repeat("  ", r.Depth) + glyph + " ", Role: RoleGlyph},
		{Text: name, Role: RoleKey},
		{Text: ": ", Role: RolePunct},
	}
	if live {
		return spans
	}
	spans = append(spans, r.valueSpans()...)
	if r.Decoded != "" {
		spans = append(spans, Span{Text: "  " + g.Decoded + " " + r.Decoded, Role: RoleDecoded})
	}
	return spans
}

// Prefix is the text before the value: indent, indicator glyph, name.
func (r Row) Prefix(g term.Glyphs) string {
	var b strings.Builder
	for _, s := range r.Spans(g, true) {
		b.WriteString(s.Text)
	}
	return b.String()
}

// ValueRole is the role of the row's value, also used to style the text input.
func (r Row) ValueRole() Role {
	switch k := KindOf(r.Field); {
	case r.Kind == RowEntry && k == ScalarOther:
		return RoleString
	case k == ScalarInteger, k == ScalarIntOrString && isNumber(r.Value), r.Field.Base == "number":
		return RoleNumber
	case k == ScalarString, k == ScalarIntOrString:
		return RoleString
	}
	return RoleOther
}

func isNumber(s string) bool {
	_, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	return err == nil
}

func (r Row) valueSpans() []Span {
	placeholder := "(unset)"
	if r.Default != "" {
		placeholder = "(unset, default " + r.Default + ")"
	}
	unset := []Span{{Text: placeholder, Role: RolePlaceholder}, {Text: "  " + r.Type, Role: RoleType}}
	switch {
	case r.Kind == RowUnknown:
		return []Span{{Text: r.Value, Role: RoleOther}, {Text: "  unknown field", Role: RoleNote}}
	case r.Lines > 1:
		return []Span{{Text: r.Value, Role: r.ValueRole()}, {Text: fmt.Sprintf(" (+%d lines)", r.Lines-1), Role: RoleNote}}
	case r.Kind == RowEntry, (r.Kind == RowScalar || r.Editable) && r.Set:
		return []Span{{Text: r.Value, Role: r.ValueRole()}}
	case r.Kind == RowScalar:
		return unset
	case r.Kind == RowArray || r.Kind == RowMap:
		if r.Count > 0 {
			return []Span{{Text: r.Type + " ", Role: RoleType}, {Text: fmt.Sprintf("(%d)", r.Count), Role: RoleNote}}
		}
		return unset
	}
	return []Span{{Text: r.Type, Role: RoleType}}
}

// WithoutTypes drops the datatype spans of a row; counts, line counts and
// other notes stay. A trailing ": " is trimmed to ":" when nothing follows
// it. Use it on displayed rows only, never on the spans of a live input row.
func WithoutTypes(spans []Span) []Span {
	out := make([]Span, 0, len(spans))
	for _, s := range spans {
		if s.Role != RoleType {
			out = append(out, s)
		}
	}
	if n := len(out); n > 0 && out[n-1].Role == RolePunct {
		out[n-1].Text = strings.TrimRight(out[n-1].Text, " ")
	}
	return out
}

// Summary is the value text for a row that is not being edited; dim reports
// that it is a placeholder or type rather than data.
func (r Row) Summary() (text string, dim bool) {
	var b strings.Builder
	spans := r.valueSpans()
	for _, s := range spans {
		b.WriteString(s.Text)
	}
	return b.String(), spans[0].Role == RolePlaceholder || spans[0].Role == RoleType
}

// Editor holds the edited YAML document and the expansion state of the tree.
type Editor struct {
	schema     *schema.Document
	rootField  schema.Field
	doc        yaml.Node
	root       *yaml.Node
	expanded   map[string]bool
	order      schema.Order
	showHidden bool
	hideUnset  bool // fields the document does not have are no rows
	indent     int
	base       *yaml.Node // document at load or the last save

	rev        int // changes with every change of the document
	checked    int // rev of problems and marks
	problems   []validate.Problem
	marks      markIndex
	recomputes int // number of checks, for tests

	forceAll bool    // walk with every set container expanded
	skipped  *[]Path // set while Rows walks: fields the unset filter left out
	full     fullOrder
	relax    bool // curated Kubernetes rules are warnings (--relax)
	decode   bool // rows show the decoded text of base64 values
}

// SetRelax reports the curated Kubernetes rules as warnings (--relax).
func (e *Editor) SetRelax(v bool) {
	if v != e.relax {
		e.relax = v
		e.touch()
	}
}

// relaxed applies --relax to problems.
func (e *Editor) relaxed(ps []validate.Problem) []validate.Problem {
	if e.relax {
		return validate.Relax(ps)
	}
	return ps
}

// NewEditor parses obj and binds it to the resource matching its apiVersion
// and kind.
func NewEditor(doc *schema.Document, obj []byte) (*Editor, error) {
	var n yaml.Node
	if err := yaml.Unmarshal(obj, &n); err != nil {
		return nil, fmt.Errorf("parsing object: %w", err)
	}
	return newEditorNode(doc, &n)
}

// newEditorNode binds the parsed document n, which the editor then owns.
func newEditorNode(doc *schema.Document, n *yaml.Node) (*Editor, error) {
	e := &Editor{schema: doc, expanded: make(map[string]bool), order: schema.OrderFile, indent: 2, doc: *n, checked: -1}
	if e.doc.Kind != yaml.DocumentNode || len(e.doc.Content) != 1 || e.doc.Content[0].Kind != yaml.MappingNode {
		return nil, errors.New("object must be a YAML mapping")
	}
	e.root = e.doc.Content[0]
	apiVersion, kind := scalarAt(e.root, "apiVersion"), scalarAt(e.root, "kind")
	group, version := SplitAPIVersion(apiVersion)
	root, ok := doc.Lookup(group, version, kind)
	if !ok {
		return nil, fmt.Errorf("no resource %s %s in the schema", apiVersion, kind)
	}
	e.rootField = root
	return e, nil
}

// SplitAPIVersion splits "apps/v1" into "apps" and "v1"; the core group of
// "v1" is "".
func SplitAPIVersion(apiVersion string) (group, version string) {
	if i := strings.LastIndex(apiVersion, "/"); i >= 0 {
		return apiVersion[:i], apiVersion[i+1:]
	}
	return "", apiVersion
}

func scalarAt(n *yaml.Node, key string) string {
	if v := mapGet(n, key); v != nil && v.Kind == yaml.ScalarNode {
		return v.Value
	}
	return ""
}

// SetIndent sets the mapping indentation used to encode the document.
func (e *Editor) SetIndent(n int) {
	if n > 0 {
		e.indent = n
	}
}

// SetShowHidden shows or hides the hidden fields (status, system and unset
// deprecated fields).
func (e *Editor) SetShowHidden(v bool) { e.showHidden = v }

// ShowHidden reports whether hidden fields are shown.
func (e *Editor) ShowHidden() bool { return e.showHidden }

// SetHideUnset hides the schema fields the document has no key for. Like
// SetShowHidden it is a view setting: it never changes the document.
func (e *Editor) SetHideUnset(v bool) { e.hideUnset = v }

// HideUnset reports whether unset fields are hidden.
func (e *Editor) HideUnset() bool { return e.hideUnset }

// unsetOnPath reports that some prefix of p has no node in the document, so
// the unset filter hides the row of p.
func (e *Editor) unsetOnPath(p Path) bool {
	for i := 1; i <= len(p); i++ {
		if e.node(p[:i]) == nil {
			return true
		}
	}
	return false
}

// HiddenCount is the number of hidden fields present in the document; a
// hidden object counts once.
func (e *Editor) HiddenCount() int {
	count := 0
	var walk func(f schema.Field, n *yaml.Node)
	walk = func(f schema.Field, n *yaml.Node) {
		if n == nil || n.Kind != yaml.MappingNode || f.Map {
			return
		}
		for _, c := range e.schema.Children(f) {
			cn := mapGet(n, c.Name)
			switch {
			case cn == nil:
			case c.Access.Hidden():
				count++
			case c.Array && c.Base == "object" && cn.Kind == yaml.SequenceNode:
				for i, item := range cn.Content {
					walk(elementField(c, i), item)
				}
			case !c.Array:
				walk(c, cn)
			}
		}
	}
	walk(e.rootField, e.root)
	return count
}

// Order is the field order of the rows.
func (e *Editor) Order() schema.Order { return e.order }

// SetOrder changes the field order of the rows and of new keys.
func (e *Editor) SetOrder(o schema.Order) { e.order = o }

// children returns the schema fields of f in the current order. In file order
// the fields set in n come first, in the order of its keys, then the unset
// fields in conventional order.
func (e *Editor) children(f schema.Field, n *yaml.Node) []schema.Field {
	if e.order != schema.OrderFile {
		return e.schema.ChildrenIn(f, e.order)
	}
	kids := e.schema.ChildrenIn(f, schema.OrderConventional)
	if n == nil || n.Kind != yaml.MappingNode {
		return kids
	}
	out := make([]schema.Field, 0, len(kids))
	set := make(map[string]bool, len(n.Content)/2)
	for i := 0; i+1 < len(n.Content); i += 2 {
		k := n.Content[i].Value
		if j := slices.IndexFunc(kids, func(c schema.Field) bool { return c.Name == k }); j >= 0 && !set[k] {
			set[k] = true
			out = append(out, kids[j])
		}
	}
	for _, c := range kids {
		if !set[c.Name] {
			out = append(out, c)
		}
	}
	return out
}

// Kind returns the kind of the edited object.
func (e *Editor) Kind() string { return e.rootField.Name }

// YAML renders the current document, with its comments.
func (e *Editor) YAML() string {
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(e.indent)
	if err := enc.Encode(&e.doc); err != nil {
		return "# error: " + err.Error() + "\n"
	}
	_ = enc.Close()
	return b.String()
}

// ExpandSet expands every object, array and map present in the document.
func (e *Editor) ExpandSet() { e.expandBelow(e.rootField, e.root, nil) }

// expandBelow expands f at p and every object, array and map set below it.
func (e *Editor) expandBelow(f schema.Field, n *yaml.Node, p Path) {
	if n == nil {
		return
	}
	e.expanded[p.String()] = true
	if f.Array && n.Kind == yaml.SequenceNode {
		if f.Base == "object" {
			for i, item := range n.Content {
				e.expandBelow(elementField(f, i), item, p.Index(i))
			}
		}
		return
	}
	if f.Map {
		return
	}
	var walk func(f schema.Field, n *yaml.Node, p Path)
	walk = func(f schema.Field, n *yaml.Node, p Path) {
		for _, c := range e.children(f, n) {
			cn := mapGet(n, c.Name)
			if cn == nil {
				continue
			}
			cp := p.Key(c.Name)
			switch {
			case c.Map && cn.Kind == yaml.MappingNode:
				e.expanded[cp.String()] = true
			case c.Array && cn.Kind == yaml.SequenceNode:
				e.expanded[cp.String()] = true
				if c.Base == "object" {
					for i, item := range cn.Content {
						ep := cp.Index(i)
						e.expanded[ep.String()] = true
						walk(elementField(c, i), item, ep)
					}
				}
			case c.Expandable() && cn.Kind == yaml.MappingNode:
				e.expanded[cp.String()] = true
				walk(c, cn, cp)
			}
		}
	}
	walk(f, n, p)
}

// MarkSaved makes the current document the base of the Modified markers.
func (e *Editor) MarkSaved() { e.base = e.snapshot() }

// snapshot returns a deep copy of the document node.
func (e *Editor) snapshot() *yaml.Node { return copyNode(&e.doc) }

// restore replaces the document with a copy of n.
func (e *Editor) restore(n *yaml.Node) {
	e.touch()
	e.doc = *copyNode(n)
	e.root = e.doc.Content[0]
}

// expandTo expands every ancestor of p.
func (e *Editor) expandTo(p Path) {
	for i := 1; i < len(p); i++ {
		e.expanded[p[:i].String()] = true
	}
}

// isExpanded reports whether the node at p is shown open; in a full walk
// every set container is.
func (e *Editor) isExpanded(p Path, set bool) bool {
	return e.expanded[p.String()] || e.forceAll && set
}

// SetExpanded expands or collapses the node at p.
func (e *Editor) SetExpanded(p Path, v bool) { e.expanded[p.String()] = v }

func elementField(arr schema.Field, i int) schema.Field { return arr.Element(i) }

// Rows flattens the schema/document tree into the visible rows.
func (e *Editor) Rows() []Row {
	rows := []Row{{
		Name: e.rootField.Name, Type: e.rootField.Type, Kind: RowObject, Set: true,
		Expandable: true, Expanded: true, Field: e.rootField,
	}}
	var skipped []Path
	if e.hideUnset {
		e.skipped = &skipped
	}
	e.walk(&rows, e.rootField, e.root, nil, 1, false)
	e.skipped = nil
	if e.base != nil {
		for i := range rows {
			rows[i].Modified = !nodesEqual(e.baseNode(rows[i].Path), e.node(rows[i].Path))
		}
	}
	if e.decode {
		e.markDecoded(rows)
	}
	e.mark(rows)
	e.markSkipped(rows, skipped)
	return rows
}

// baseNode returns the value at p in the document as last loaded or saved.
func (e *Editor) baseNode(p Path) *yaml.Node {
	if e.base == nil || len(e.base.Content) == 0 {
		return nil
	}
	return nodeAt(e.base.Content[0], p)
}

// hiddenField reports a field that is not a row unless hidden fields are
// shown: status and system fields, and unset deprecated fields.
func hiddenField(c schema.Field, set bool) bool {
	return c.Access.Hidden() || (c.Access == schema.AccessDeprecated && !set)
}

// walk adds the rows of the children of f. Rows below a hidden field are
// locked: shown read-only.
func (e *Editor) walk(rows *[]Row, f schema.Field, n *yaml.Node, path Path, depth int, locked bool) {
	for _, it := range e.items(f, n) {
		if it.unknown != "" {
			if !locked {
				*rows = append(*rows, unknownRow(mapGet(n, it.unknown), path.Key(it.unknown), it.unknown, depth))
			}
			continue
		}
		c := it.field
		cn := mapGet(n, c.Name)
		hidden := hiddenField(c, cn != nil)
		if hidden && !e.showHidden {
			continue
		}
		p := path.Key(c.Name)
		if e.hideUnset && cn == nil {
			if e.skipped != nil {
				*e.skipped = append(*e.skipped, p)
			}
			continue
		}
		lock := locked || hidden
		r := Row{
			Path: p, Depth: depth, Name: c.Name, Type: c.Type, Set: cn != nil,
			Required: c.Required, Field: c, Access: c.Access,
			Hidden: locked || hidden || c.Access == schema.AccessDeprecated, Locked: lock,
		}
		switch {
		case c.Array:
			r.Kind = RowArray
			if cn != nil {
				r.Count = len(cn.Content)
			}
			r.Expandable = r.Count > 0
			r.Expanded = e.isExpanded(p, r.Set) && r.Expandable
			*rows = append(*rows, r)
			if r.Expanded {
				e.elementRows(rows, c, cn, p, depth+1, lock)
			}
		case c.Map:
			r.Kind = RowMap
			if cn != nil {
				r.Count = len(cn.Content) / 2
			}
			r.Expandable = r.Count > 0
			r.Expanded = e.isExpanded(p, r.Set) && r.Expandable
			*rows = append(*rows, r)
			if r.Expanded {
				e.entryRows(rows, c, cn, p, depth+1, lock, r.Hidden)
			}
		case c.Expandable():
			r.Kind = RowObject
			r.Expandable = true
			r.Expanded = e.isExpanded(p, r.Set)
			*rows = append(*rows, r)
			if r.Expanded {
				e.walk(rows, c, cn, p, depth+1, lock)
			}
		default:
			r.Kind = RowScalar
			r.Editable = KindOf(c) != ScalarOther && !lock && c.Access != schema.AccessFixed
			if cn != nil {
				r.setValue(cn)
			} else {
				r.Default, _ = c.EffectiveDefault()
			}
			*rows = append(*rows, r)
		}
	}
}

// item is a child of an object: a schema field or a key the schema does
// not have.
type item struct {
	field   schema.Field
	unknown string
}

// items returns the children of f in the current order, with the keys of n
// the schema does not have: in file order at their place, else after the
// fields. Free-form objects have no unknown keys.
func (e *Editor) items(f schema.Field, n *yaml.Node) []item {
	kids := e.children(f, n)
	out := make([]item, 0, len(kids))
	if n == nil || n.Kind != yaml.MappingNode || f.FreeForm || f.Map {
		for _, c := range kids {
			out = append(out, item{field: c})
		}
		return out
	}
	byName := make(map[string]schema.Field, len(kids))
	for _, c := range kids {
		byName[c.Name] = c
	}
	done := make(map[string]bool, len(n.Content)/2)
	var unknown []item
	for i := 0; i+1 < len(n.Content); i += 2 {
		k := n.Content[i].Value
		if done[k] || n.Content[i].ShortTag() == "!!merge" {
			continue
		}
		done[k] = true
		c, known := byName[k]
		switch {
		case !known:
			unknown = append(unknown, item{unknown: k})
			if e.order == schema.OrderFile {
				out = append(out, unknown[len(unknown)-1])
			}
		case e.order == schema.OrderFile:
			out = append(out, item{field: c})
		}
	}
	for _, c := range kids {
		if e.order != schema.OrderFile || !done[c.Name] {
			out = append(out, item{field: c})
		}
	}
	if e.order != schema.OrderFile {
		out = append(out, unknown...)
	}
	return out
}

// unknownRow is the read-only row of a key the schema does not have.
func unknownRow(v *yaml.Node, p Path, key string, depth int) Row {
	text := ""
	switch {
	case v == nil:
	case v.Kind == yaml.MappingNode:
		text = "{…}"
	case v.Kind == yaml.SequenceNode:
		text = fmt.Sprintf("[%d]", len(v.Content))
	default:
		text = scalarText(v)
	}
	return Row{
		Path: p, Depth: depth, Name: key, Type: "unknown", Kind: RowUnknown, Set: true, Value: text,
		Field: schema.Field{Name: key},
	}
}

// entryRows adds the rows of the entries of the map field f.
func (e *Editor) entryRows(rows *[]Row, f schema.Field, n *yaml.Node, p Path, depth int, locked, hidden bool) {
	vf, ok := e.schema.MapValue(f)
	if !ok {
		vf = schema.Field{Type: "entry"}
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		key, v := n.Content[i].Value, n.Content[i+1]
		ef := vf
		ef.Name = key
		r := Row{
			Path: p.Key(key), Depth: depth, Name: key, Type: ef.Type, Kind: RowEntry, Set: true,
			Field: ef, Access: f.Access, Hidden: hidden, Locked: locked,
			Editable: ok && KindOf(ef) != ScalarOther && v.Kind == yaml.ScalarNode && !locked,
		}
		r.setValue(v)
		*rows = append(*rows, r)
	}
}

func (e *Editor) elementRows(rows *[]Row, arr schema.Field, an *yaml.Node, p Path, depth int, locked bool) {
	for i, item := range an.Content {
		ef := elementField(arr, i)
		ep := p.Index(i)
		r := Row{
			Path: ep, Depth: depth, Name: ef.Name, Type: ef.Type, Kind: RowElement,
			Set: true, Field: ef, Access: ef.Access, Hidden: locked, Locked: locked,
		}
		if arr.Base == "object" {
			r.Label = ElementLabel(arr, item, i)
			r.Expandable = ef.Expandable()
			r.Expanded = e.isExpanded(ep, true) && r.Expandable
			*rows = append(*rows, r)
			if r.Expanded {
				e.walk(rows, ef, item, ep, depth+1, locked)
			}
			continue
		}
		r.Editable = KindOf(ef) != ScalarOther && !locked
		r.setValue(item)
		*rows = append(*rows, r)
	}
}

// setValue sets the value text of the row from n: the first line and the
// line count of a multi-line string.
func (r *Row) setValue(n *yaml.Node) {
	r.Value = scalarText(n)
	if n.Kind == yaml.ScalarNode && strings.Contains(n.Value, "\n") {
		r.Value, r.Lines = firstLine(n.Value), lineCount(n.Value)
	}
}

func scalarText(n *yaml.Node) string {
	switch n.Kind {
	case yaml.ScalarNode:
		return n.Value
	case yaml.MappingNode:
		return "{…}"
	case yaml.SequenceNode:
		return "[…]"
	}
	return ""
}

func mapGet(n *yaml.Node, key string) *yaml.Node {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}

func (e *Editor) node(p Path) *yaml.Node { return nodeAt(e.root, p) }

func nodeAt(n *yaml.Node, p Path) *yaml.Node {
	for _, seg := range p {
		if n == nil {
			return nil
		}
		if i, ok := isIndex(seg); ok {
			if n.Kind != yaml.SequenceNode || i >= len(n.Content) {
				return nil
			}
			n = n.Content[i]
			continue
		}
		n = mapGet(n, seg)
	}
	return n
}

// child returns the mapping value for key, creating the entry with a node of
// the given kind when missing. pf is the schema field of n, if known.
func (e *Editor) child(n *yaml.Node, pf schema.Field, known bool, key string, kind yaml.Kind) *yaml.Node {
	if c := mapGet(n, key); c != nil {
		if isNull(c) {
			// "key:" with no value: it becomes the container, keeping comments
			c.Kind, c.Tag, c.Value, c.Style = kind, containerTag(kind), "", 0
		}
		return c
	}
	c := &yaml.Node{Kind: kind, Tag: containerTag(kind)}
	e.insertKey(n, pf, known, key, c)
	return c
}

func containerTag(kind yaml.Kind) string {
	switch kind {
	case yaml.MappingNode:
		return "!!map"
	case yaml.SequenceNode:
		return "!!seq"
	}
	return ""
}

// isNull reports a null scalar: an empty value, "~" or "null".
func isNull(n *yaml.Node) bool { return n.Kind == yaml.ScalarNode && n.ShortTag() == "!!null" }

// setValue changes the scalar node cur to the value of n, keeping its
// comments and anchor, and its quoting when the type stays the same.
func setValue(cur, n *yaml.Node) {
	style := n.Style
	if cur.Kind == yaml.ScalarNode && cur.ShortTag() == n.Tag && n.Style == 0 {
		style = cur.Style &^ (yaml.TaggedStyle | yaml.FlowStyle)
		if n.Tag == "!!str" && (style == yaml.LiteralStyle || style == yaml.FoldedStyle) && !strings.Contains(n.Value, "\n") {
			style = 0
		}
	}
	if n.Tag == "!!str" && strings.Contains(n.Value, "\n") && style != yaml.FoldedStyle {
		style = yaml.LiteralStyle
	}
	cur.Kind, cur.Tag, cur.Value, cur.Style = yaml.ScalarNode, n.Tag, n.Value, style
	cur.Content, cur.Alias = nil, nil
}

// fieldNamed returns the schema field of the child key of an object field.
// Map entries are not schema fields.
func (e *Editor) fieldNamed(parent schema.Field, key string) (schema.Field, bool) {
	if parent.Map {
		return schema.Field{}, false
	}
	for _, c := range e.schema.Children(parent) {
		if c.Name == key {
			return c, true
		}
	}
	return schema.Field{}, false
}

// insertKey adds the pair key: val to the mapping n. In conventional and
// alpha order it goes before the first existing key that ranks after it; in
// file order, or without schema, it is appended. Existing keys never move.
func (e *Editor) insertKey(n *yaml.Node, pf schema.Field, known bool, key string, val *yaml.Node) {
	pair := []*yaml.Node{{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, val}
	if e.order == schema.OrderFile || !known || pf.Map {
		n.Content = append(n.Content, pair...)
		return
	}
	fieldOf := func(k string) schema.Field {
		if f, ok := e.fieldNamed(pf, k); ok {
			return f
		}
		return schema.Field{Name: k}
	}
	nf := fieldOf(key)
	for i := 0; i+1 < len(n.Content); i += 2 {
		if schema.FieldLess(pf, nf, fieldOf(n.Content[i].Value), e.order) {
			n.Content = slices.Insert(n.Content, i, pair...)
			return
		}
	}
	n.Content = append(n.Content, pair...)
}

// ensure walks to the container at p, creating missing objects. It also
// returns the schema field of the container, when the path follows the
// schema.
func (e *Editor) ensure(p Path) (*yaml.Node, schema.Field, bool, error) {
	n, f, known := e.root, e.rootField, true
	for _, seg := range p {
		if i, ok := isIndex(seg); ok {
			if n.Kind != yaml.SequenceNode || i >= len(n.Content) {
				return nil, schema.Field{}, false, fmt.Errorf("no element %s", seg)
			}
			n = n.Content[i]
			known = known && f.Array
			if known {
				f = elementField(f, i)
			}
			continue
		}
		if n.Kind != yaml.MappingNode {
			return nil, schema.Field{}, false, fmt.Errorf("%s is not an object", seg)
		}
		n = e.child(n, f, known, seg, yaml.MappingNode)
		if known {
			f, known = e.fieldNamed(f, seg)
		}
	}
	return n, f, known, nil
}

// Context is where the value at p is, for the rules that depend on it.
func (e *Editor) Context(p Path) validate.Context {
	return validate.Context{RootKind: e.rootField.Name, RootGroup: e.rootField.Group(), Path: append([]string(nil), p...), Relax: e.relax}
}

// scalar validates text for the field at its place and builds its node.
func scalar(c validate.Context, kind ScalarKind, f schema.Field, text string) (*yaml.Node, error) {
	if kind == ScalarOther {
		return nil, errors.New("this value type is read-only")
	}
	if err := validate.CheckValueIn(c, f, text); err != nil {
		return nil, err
	}
	n := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: text}
	asInt := func() bool {
		v, err := validate.ParseInt(f, text)
		if err != nil {
			return false
		}
		n.Tag, n.Value = "!!int", strconv.FormatInt(v, 10)
		return true
	}
	switch kind {
	case ScalarInteger, ScalarIntOrString:
		asInt()
	case ScalarNumber:
		if !asInt() {
			v, _ := validate.ParseNumber(text)
			n.Tag, n.Value = "!!float", strconv.FormatFloat(v, 'g', -1, 64)
		}
	case ScalarBoolean:
		n.Tag = "!!bool"
	}
	return n, nil
}

// SetScalar validates text for the field's kind and stores it at p, creating
// missing parent objects.
func (e *Editor) SetScalar(p Path, f schema.Field, text string) error {
	n, err := scalar(e.Context(p), KindOf(f), f, text)
	if err != nil {
		return err
	}
	if err := e.entryValueErr(p, text); err != nil {
		return err
	}
	if len(p) == 0 {
		return errors.New("cannot set the root")
	}
	defer e.touch()
	parent, pf, known, err := e.ensure(p[:len(p)-1])
	if err != nil {
		return err
	}
	last := p[len(p)-1]
	if i, ok := isIndex(last); ok {
		if parent.Kind != yaml.SequenceNode || i >= len(parent.Content) {
			return fmt.Errorf("no element %s", last)
		}
		setValue(parent.Content[i], n)
		return nil
	}
	if parent.Kind != yaml.MappingNode {
		return fmt.Errorf("%s is not an object in the file", p[:len(p)-1])
	}
	if cur := mapGet(parent, last); cur != nil {
		setValue(cur, n)
		return nil
	}
	e.insertKey(parent, pf, known, last, n)
	return nil
}

// AppendElement adds an empty element to the array at p, creating the array
// when missing, and returns the new element's path.
func (e *Editor) AppendElement(p Path, elem schema.Field) (Path, error) {
	kind := KindOf(elem)
	if kind == ScalarOther || len(p) == 0 {
		return nil, errors.New("only integer and string arrays can grow")
	}
	defer e.touch()
	parent, pf, known, err := e.ensure(p[:len(p)-1])
	if err != nil {
		return nil, err
	}
	if parent.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("%s is not an object in the file", p[:len(p)-1])
	}
	arr := e.child(parent, pf, known, p[len(p)-1], yaml.SequenceNode)
	if arr.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("%s is not a list in the file", p)
	}
	placeholder := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str"}
	if kind == ScalarInteger || kind == ScalarNumber {
		placeholder.Tag, placeholder.Value = "!!int", "0"
	}
	arr.Content = append(arr.Content, placeholder)
	e.expanded[p.String()] = true
	return p.Index(len(arr.Content) - 1), nil
}

// Normalize reorders the keys of every schema object in the document to
// conventional order, including objects in arrays. Comments move with their
// keys. Map entries keep their order; keys without schema rank by name.
func (e *Editor) Normalize() { e.normalizeOrder(schema.OrderConventional) }

func (e *Editor) normalizeOrder(order schema.Order) {
	e.touch()
	e.normalize(e.rootField, e.root, order)
}

func (e *Editor) normalize(f schema.Field, n *yaml.Node, order schema.Order) {
	if n == nil || n.Kind != yaml.MappingNode || !f.Expandable() || f.Map {
		return
	}
	known := make(map[string]schema.Field)
	for _, c := range e.schema.Children(f) {
		known[c.Name] = c
	}
	fields := make([]schema.Field, 0, len(n.Content)/2)
	pairs := make(map[string][]*yaml.Node, len(n.Content)/2)
	for i := 0; i+1 < len(n.Content); i += 2 {
		k := n.Content[i].Value
		c, ok := known[k]
		if !ok {
			c = schema.Field{Name: k}
		}
		fields = append(fields, c)
		pairs[k] = n.Content[i : i+2]
	}
	if len(pairs) != len(fields) {
		return // duplicate keys: leave the mapping as it is
	}
	schema.SortFields(f, fields, order)
	content := make([]*yaml.Node, 0, len(n.Content))
	for _, c := range fields {
		content = append(content, pairs[c.Name]...)
	}
	n.Content = content

	for _, c := range fields {
		v := pairs[c.Name][1]
		switch {
		case c.Array && c.Base == "object" && v.Kind == yaml.SequenceNode:
			for i, item := range v.Content {
				e.normalize(elementField(c, i), item, order)
			}
		case !c.Array:
			e.normalize(c, v, order)
		}
	}
}

// Remove deletes the value at p, then any map, object or array it leaves
// empty, up to but not including an array element: an element emptied of
// its last field stays as {}.
func (e *Editor) Remove(p Path) {
	if len(p) == 0 {
		return
	}
	e.touch()
	parent := e.node(p[:len(p)-1])
	if parent == nil {
		return
	}
	last := p[len(p)-1]
	if i, ok := isIndex(last); ok {
		if parent.Kind == yaml.SequenceNode && i < len(parent.Content) {
			e.dropExpanded(p)
			parent.Content = append(parent.Content[:i], parent.Content[i+1:]...)
		}
	} else if parent.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(parent.Content); i += 2 {
			if parent.Content[i].Value == last {
				parent.Content = append(parent.Content[:i], parent.Content[i+2:]...)
				break
			}
		}
	}
	if _, element := elementIndex(p[:len(p)-1]); len(parent.Content) == 0 && len(p) > 1 && !element {
		e.Remove(p[:len(p)-1])
	}
}
