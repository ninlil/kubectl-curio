package validate

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/ninlil/kubectl-curio/internal/schema"
)

func plural(n int64, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

// list checks the array keywords and list semantics of the list n.
func (w *walker) list(f schema.Field, n *yaml.Node, path []string, line int) {
	c, count := f.Limits, int64(len(n.Content))
	if c.MinItems != nil && count < *c.MinItems {
		w.add(path, line, SeverityError, "min-items", "must have at least %s", plural(*c.MinItems, "item", "items"))
	}
	if c.MaxItems != nil && count > *c.MaxItems {
		w.add(path, line, SeverityError, "max-items", "must have at most %s", plural(*c.MaxItems, "item", "items"))
	}
	if c.UniqueItems {
		w.duplicates(n, path, SeverityError, "unique-items", func(item *yaml.Node) (string, string, bool) {
			return canonical(item), "", true
		})
	}
	// the API server rejects duplicates in custom resources; for built-in
	// types only the curated lists are certain, whatever their list type
	sev := SeverityError
	if BuiltinGroup(w.ctx.RootGroup) {
		sev = SeverityWarning
	}
	switch keys := certainUnique[ruleKey{f.Owner, f.Name}].Keys; {
	case keys != nil:
		w.duplicates(n, path, SeverityError, "list-map", func(item *yaml.Node) (string, string, bool) {
			return mapKey(item, keys)
		})
	case f.ListType == "set":
		w.duplicates(n, path, sev, "list-set", func(item *yaml.Node) (string, string, bool) {
			return canonical(item), "", true
		})
	case f.ListType == "map" && len(f.ListKeys) > 0:
		w.duplicates(n, path, sev, "list-map", func(item *yaml.Node) (string, string, bool) {
			return mapKey(item, f.ListKeys)
		})
	}
}

// duplicates reports every element whose key equals an earlier element's,
// at the later element's path. key returns the comparison key, a text for
// the message and false for elements without a key.
func (w *walker) duplicates(n *yaml.Node, path []string, sev Severity, rule string, key func(*yaml.Node) (string, string, bool)) {
	first := make(map[string]int)
	for i, item := range n.Content {
		k, text, ok := key(deref(item))
		if !ok {
			continue
		}
		j, dup := first[k]
		if !dup {
			first[k] = i
			continue
		}
		msg := fmt.Sprintf("duplicate of [%d]", j)
		if text != "" {
			msg += ": " + text
		}
		w.add(with(path, fmt.Sprintf("[%d]", i)), item.Line, sev, rule, "%s", msg)
	}
}

// mapKey returns the tuple of the list-map keys of an element, as a
// comparison key and as text such as `name "web"`; false when the element
// sets none of them.
func mapKey(item *yaml.Node, keys []string) (string, string, bool) {
	if item == nil || item.Kind != yaml.MappingNode {
		return "", "", false
	}
	own, merged := pairs(item)
	vals := make(map[string]*yaml.Node)
	for _, p := range append(own, merged...) {
		if _, seen := vals[p.key.Value]; !seen {
			vals[p.key.Value] = deref(p.val)
		}
	}
	var cmp, text []string
	has := false
	for _, k := range keys {
		v := vals[k]
		s := ""
		if v != nil && !isNull(v) {
			s, has = canonical(v), true
			text = append(text, fmt.Sprintf("%s %q", k, v.Value))
		}
		cmp = append(cmp, s)
	}
	return strings.Join(cmp, "\x00"), strings.Join(text, ", "), has
}

// canonical renders a value so that equal values give equal text, whatever
// their key order, quoting or aliases.
func canonical(n *yaml.Node) string {
	n = deref(n)
	switch {
	case n == nil:
		return "~"
	case n.Kind == yaml.ScalarNode:
		return n.ShortTag() + ":" + n.Value
	case n.Kind == yaml.SequenceNode:
		parts := make([]string, len(n.Content))
		for i, c := range n.Content {
			parts[i] = canonical(c)
		}
		return "[" + strings.Join(parts, ",") + "]"
	case n.Kind == yaml.MappingNode:
		own, merged := pairs(n)
		parts := make([]string, 0, len(own)+len(merged))
		for _, p := range append(own, merged...) {
			parts = append(parts, fmt.Sprintf("%q=%s", p.key.Value, canonical(p.val)))
		}
		sort.Strings(parts)
		return "{" + strings.Join(parts, ",") + "}"
	}
	return ""
}

// properties checks minProperties and maxProperties of an object or map.
func (w *walker) properties(f schema.Field, count int, path []string, line int) {
	c, n := f.Limits, int64(count)
	if c.MinProperties != nil && n < *c.MinProperties {
		w.add(path, line, SeverityError, "min-properties", "must have at least %s", plural(*c.MinProperties, "key", "keys"))
	}
	if c.MaxProperties != nil && n > *c.MaxProperties {
		w.add(path, line, SeverityError, "max-properties", "must have at most %s", plural(*c.MaxProperties, "key", "keys"))
	}
}

// set reports a present value that is not null.
func set(present map[string]*yaml.Node, name string) bool {
	v := deref(present[name])
	return v != nil && !isNull(v)
}

// unions checks the x-kubernetes-unions of an object; all findings are
// warnings because the API server checks unions in code, if at all. The
// discriminator values are compared only when the discriminator's enum
// has them: built-in types name them inconsistently (SeccompProfile says
// "LocalhostProfile" for the value "Localhost").
func (w *walker) unions(f schema.Field, kids map[string]schema.Field, present map[string]*yaml.Node, lines map[string]int, path []string, line int) {
	for _, u := range f.Unions() {
		members := make([]string, 0, len(u.Members))
		for m := range u.Members {
			members = append(members, m)
		}
		sort.Strings(members)
		var setMembers []string
		for _, m := range members {
			if set(present, m) {
				setMembers = append(setMembers, m)
			}
		}
		if len(setMembers) > 1 {
			w.add(path, line, SeverityWarning, "union", "only one of %s may be set", strings.Join(setMembers, ", "))
		}
		if !reliable(u, kids[u.Discriminator]) {
			continue
		}
		disc := ""
		if v := deref(present[u.Discriminator]); v != nil && v.Kind == yaml.ScalarNode && !isNull(v) {
			disc = v.Value
		}
		for _, m := range members {
			want := u.Members[m]
			switch isSet := set(present, m); {
			case isSet && disc != want:
				w.add(with(path, m), lines[m], SeverityWarning, "union", "%s is set, so %s should be %q", m, u.Discriminator, want)
			case !isSet && disc == want:
				w.add(with(path, u.Discriminator), lines[u.Discriminator], SeverityWarning, "union", "%s %q needs %s to be set", u.Discriminator, disc, m)
			}
		}
	}
}

// reliable reports a union whose member values are all values of the
// discriminator's enum.
func reliable(u schema.Union, disc schema.Field) bool {
	if u.Discriminator == "" || len(disc.Enum) == 0 {
		return false
	}
	for _, v := range u.Members {
		if !slices.Contains(disc.Enum, v) {
			return false
		}
	}
	return true
}
