package validate

import (
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/ninlil/kubectl-curio/internal/schema"
)

// aliasDepth limits how many aliases are followed to reach a value.
const aliasDepth = 32

// CheckObject returns every problem of the object n (the document's root
// mapping) against root, sorted by Sort. Hidden fields (status, system and
// unset deprecated fields) and their subtrees are not checked.
func CheckObject(doc *schema.Document, root schema.Field, n *yaml.Node) []Problem {
	w := &walker{doc: doc, ctx: Context{RootKind: root.Name, RootGroup: root.Group()}}
	if n = deref(n); n != nil {
		w.visit(root, n, nil, n.Line)
		w.rootMetadata(root, n)
	}
	if w.cel > 0 {
		msg := fmt.Sprintf("%d CEL rules are not checked", w.cel)
		if w.cel == 1 {
			msg = "1 CEL rule is not checked"
		}
		w.add(nil, 0, SeverityInfo, "cel", "%s", msg)
	}
	Sort(w.out)
	return w.out
}

type walker struct {
	doc *schema.Document
	ctx Context
	out []Problem
	cel int // CEL rules of the values visited
}

func (w *walker) add(path []string, line int, sev Severity, rule, format string, args ...any) {
	w.out = append(w.out, Problem{
		Path: append([]string(nil), path...), Severity: sev, Rule: rule, Line: line,
		Message: fmt.Sprintf(format, args...),
	})
}

// BuiltinGroup reports an API group served by Kubernetes itself: the core
// group, groups without a dot, and k8s.io groups.
func BuiltinGroup(g string) bool {
	return g == "" || !strings.Contains(g, ".") || g == "k8s.io" || strings.HasSuffix(g, ".k8s.io")
}

// deref follows aliases; nil when they nest too deep.
func deref(n *yaml.Node) *yaml.Node {
	for range aliasDepth {
		if n == nil || n.Kind != yaml.AliasNode {
			return n
		}
		n = n.Alias
	}
	return nil
}

func isNull(n *yaml.Node) bool { return n.Kind == yaml.ScalarNode && n.ShortTag() == "!!null" }

func with(path []string, seg string) []string {
	return append(append(make([]string, 0, len(path)+1), path...), seg)
}

// visit checks the value n of field f at path; line is the line of its key
// or list item, where the value is used (the alias, not the anchor).
func (w *walker) visit(f schema.Field, n *yaml.Node, path []string, line int) {
	if n = deref(n); n == nil || isNull(n) {
		return
	}
	w.cel += len(f.Limits.CEL)
	switch {
	case f.Array:
		if !w.shape(f, n, yaml.SequenceNode, path, line) {
			return
		}
		for i, item := range n.Content {
			w.visit(f.Element(i), item, with(path, fmt.Sprintf("[%d]", i)), item.Line)
		}
		w.list(f, n, path, line)
	case f.Map:
		if !w.shape(f, n, yaml.MappingNode, path, line) {
			return
		}
		w.mapping(f, n, path, line)
	case f.Base == "object":
		if !w.shape(f, n, yaml.MappingNode, path, line) || f.Cycle {
			return
		}
		w.object(f, n, path, line)
	case f.Base == "string" || f.Base == "integer" || f.Base == "number" || f.Base == "boolean":
		if !w.shape(f, n, yaml.ScalarNode, path, line) || !w.tag(f, n, path, line) {
			return
		}
		c := w.ctx
		c.Path = path
		for _, p := range CheckIn(c, f, n.Value) {
			p.Path, p.Line = append([]string(nil), path...), line
			w.out = append(w.out, p)
		}
	}
}

// shape reports whether n has the node kind f needs, adding a problem when
// it has not.
func (w *walker) shape(f schema.Field, n *yaml.Node, want yaml.Kind, path []string, line int) bool {
	if n.Kind == want {
		return true
	}
	w.add(path, line, SeverityError, "type", "expected %s, found %s", expected(f), found(n))
	return false
}

func expected(f schema.Field) string {
	switch {
	case f.Array:
		return "a list"
	case f.Map, f.Base == "object":
		return "a mapping"
	case f.Format == IntOrString:
		return "an integer or a string"
	case f.Base == "integer":
		return "an integer"
	}
	return "a " + f.Base
}

func found(n *yaml.Node) string {
	switch n.Kind {
	case yaml.MappingNode:
		return "a mapping"
	case yaml.SequenceNode:
		return "a list"
	}
	var what string
	switch n.ShortTag() {
	case "!!int":
		what = "an integer"
	case "!!float":
		what = "a number"
	case "!!bool":
		what = "a boolean"
	case "!!timestamp":
		what = "a timestamp"
	default:
		what = "a string"
	}
	return fmt.Sprintf("%s %q", what, n.Value)
}

// tag checks the YAML type of a scalar: kubectl and the API server reject a
// quoted "3" for an integer and an unquoted 3 or true for a string.
func (w *walker) tag(f schema.Field, n *yaml.Node, path []string, line int) bool {
	t := n.ShortTag()
	ok := false
	switch {
	case f.Format == IntOrString:
		ok = t == "!!int" || t == "!!str"
	case f.Base == "integer":
		ok = t == "!!int"
	case f.Base == "number":
		ok = t == "!!int" || t == "!!float"
	case f.Base == "boolean":
		_, _, yaml11 := ParseBool(n.Value)
		ok = t == "!!bool" || t == "!!str" && yaml11 && n.Style == 0
	case f.ScalarComponent == QuantityComponent:
		ok = t == "!!str" || t == "!!int" || t == "!!float"
	default:
		ok = t == "!!str" || t == "!!timestamp" || t == "!!binary"
	}
	if !ok {
		msg := "expected %s, found %s"
		if t == "!!str" {
			msg += "; write it without quotes"
		} else if f.Base == "string" {
			msg += "; quote it"
		}
		w.add(path, line, SeverityError, "type", msg, expected(f), found(n))
	}
	return ok
}

// pair is a key and its value in a mapping.
type pair struct{ key, val *yaml.Node }

// pairs returns the keys of mapping n, and separately the pairs merged in
// with "<<" that n does not set itself.
func pairs(n *yaml.Node) (own, merged []pair) {
	set := make(map[string]bool)
	var merges []*yaml.Node
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if k.Value == "<<" && k.ShortTag() == "!!merge" {
			merges = append(merges, v)
			continue
		}
		own = append(own, pair{k, v})
		set[k.Value] = true
	}
	for _, m := range merges {
		for _, src := range mergeSources(m) {
			o, more := pairs(src)
			for _, p := range append(o, more...) {
				if !set[p.key.Value] {
					set[p.key.Value] = true
					merged = append(merged, p)
				}
			}
		}
	}
	return own, merged
}

// mergeSources are the mappings of a "<<" value: one mapping or a list.
func mergeSources(v *yaml.Node) []*yaml.Node {
	v = deref(v)
	switch {
	case v == nil:
		return nil
	case v.Kind == yaml.MappingNode:
		return []*yaml.Node{v}
	case v.Kind == yaml.SequenceNode:
		var out []*yaml.Node
		for _, item := range v.Content {
			if m := deref(item); m != nil && m.Kind == yaml.MappingNode {
				out = append(out, m)
			}
		}
		return out
	}
	return nil
}

// uniqueKeys reports duplicate keys and returns the pairs that count: the
// first of each key, then the merged ones.
func (w *walker) uniqueKeys(n *yaml.Node, path []string) []pair {
	own, merged := pairs(n)
	first := make(map[string]int, len(own))
	out := make([]pair, 0, len(own)+len(merged))
	for _, p := range own {
		if l, dup := first[p.key.Value]; dup {
			w.add(with(path, p.key.Value), p.key.Line, SeverityError, "duplicate-key",
				"duplicate key %q (first on line %d)", p.key.Value, l)
			continue
		}
		first[p.key.Value] = p.key.Line
		out = append(out, p)
	}
	return append(out, merged...)
}

// mapping checks a map field: keys, and every value against the map's value
// field.
func (w *walker) mapping(f schema.Field, n *yaml.Node, path []string, line int) {
	ps := w.uniqueKeys(n, path)
	w.properties(f, len(ps), path, line)
	v, ok := w.doc.MapValue(f)
	for _, p := range ps {
		w.entry(f, p, path)
		if ok {
			w.visit(v, p.val, with(path, p.key.Value), p.key.Line)
		}
	}
}

// object checks an object field: duplicate, unknown and missing keys, then
// each known child.
func (w *walker) object(f schema.Field, n *yaml.Node, path []string, line int) {
	ps := w.uniqueKeys(n, path)
	kids := w.doc.Children(f)
	byName := make(map[string]schema.Field, len(kids))
	for _, c := range kids {
		byName[c.Name] = c
	}
	present := make(map[string]*yaml.Node, len(ps))
	lines := make(map[string]int, len(ps))
	for _, p := range ps {
		present[p.key.Value], lines[p.key.Value] = p.val, p.key.Line
	}
	free := f.FreeForm || len(kids) == 0
	for _, p := range ps {
		c, known := byName[p.key.Value]
		switch {
		case !known && !free:
			w.unknown(kids, present, p, path)
		case known && c.Access.Hidden():
		case known:
			if c.Deprecation != "" && set(present, c.Name) {
				w.add(with(path, c.Name), p.key.Line, SeverityWarning, "deprecated", "deprecated: %s", deprecationText(c.Deprecation))
			}
			w.visit(c, p.val, with(path, c.Name), p.key.Line)
		}
	}
	for _, c := range kids {
		if !c.Required || c.Access.Hidden() {
			continue
		}
		if v := deref(present[c.Name]); v != nil && !isNull(v) {
			continue
		}
		if c.HasDefault && (c.Default != "" || !BuiltinGroup(w.ctx.RootGroup)) {
			continue // the API server fills it in
		}
		w.add(with(path, c.Name), line, SeverityError, "required", "required field %q is missing", c.Name)
	}
	w.properties(f, len(ps), path, line)
	w.objectRules(f, byName, present, lines, path, line)
}

// deprecationText is the advice of a "Deprecated: ..." sentence.
func deprecationText(s string) string {
	for _, p := range []string{"Deprecated:", "Deprecated."} {
		if rest, ok := strings.CutPrefix(s, p); ok && strings.TrimSpace(rest) != "" {
			return strings.TrimSpace(rest)
		}
	}
	return "this field is deprecated"
}

// unknown reports a key the schema of the object does not have, with the
// closest visible field that is not set yet as a suggestion.
func (w *walker) unknown(kids []schema.Field, present map[string]*yaml.Node, p pair, path []string) {
	var names []string
	for _, c := range kids {
		if _, set := present[c.Name]; !set && !c.Access.Hidden() && c.Access != schema.AccessDeprecated {
			names = append(names, c.Name)
		}
	}
	msg := fmt.Sprintf("unknown field %q", p.key.Value)
	if s, ok := Suggest(p.key.Value, names); ok {
		msg += fmt.Sprintf("; did you mean %q?", s)
	}
	w.add(with(path, p.key.Value), p.key.Line, SeverityError, "unknown-field", "%s", msg)
}

// rootMetadata gives an object without metadata the warning of rootName.
func (w *walker) rootMetadata(root schema.Field, n *yaml.Node) {
	if n.Kind != yaml.MappingNode || !w.hasChild(root, "metadata") {
		return
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == "metadata" {
			return
		}
	}
	w.add([]string{"metadata", "name"}, n.Line, SeverityWarning, "k8s/object-name", "the object has no name; kubectl apply needs metadata.name")
}

func (w *walker) hasChild(f schema.Field, name string) bool {
	for _, c := range w.doc.Children(f) {
		if c.Name == name {
			return true
		}
	}
	return false
}
