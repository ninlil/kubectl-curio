package schema

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
)

// Order selects how the children of an object are ordered.
type Order int

// The field order modes (REQ-015).
const (
	// OrderConventional puts fields in manifest order: apiVersion, kind,
	// metadata, schema hints, the rest alphabetically and root status last.
	OrderConventional Order = iota
	// OrderAlpha sorts fields by name, like kubectl explain.
	OrderAlpha
	// OrderFile keeps the key order of a loaded document (editor only).
	OrderFile
)

func (o Order) String() string {
	switch o {
	case OrderAlpha:
		return "alpha"
	case OrderFile:
		return "file"
	}
	return "conventional"
}

// ParseOrder parses a mode name; the empty string is OrderConventional.
func ParseOrder(s string) (Order, error) {
	switch s {
	case "", "conventional":
		return OrderConventional, nil
	case "alpha":
		return OrderAlpha, nil
	case "file":
		return OrderFile, nil
	}
	return OrderConventional, fmt.Errorf("unknown order %q (use conventional, alpha or file)", s)
}

// Extensions and components that drive the conventional order.
const (
	listMapKeysExtension   = "x-kubernetes-list-map-keys"
	patchMergeKeyExtension = "x-kubernetes-patch-merge-key"
	unionsExtension        = "x-kubernetes-unions"
	objectMetaComponent    = "io.k8s.apimachinery.pkg.apis.meta.v1.ObjectMeta"
)

// ObjectMetaComponent is the component name of ObjectMeta in a Field.
const ObjectMetaComponent = objectMetaComponent

// listKeys returns the keys of the elements of a keyed list: the list-map
// keys, else the patch merge key. Values that do not parse are ignored.
func listKeys(exts map[string]string) []string {
	var keys []string
	if json.Unmarshal([]byte(exts[listMapKeysExtension]), &keys) == nil && len(keys) > 0 {
		return keys
	}
	if k := exts[patchMergeKeyExtension]; k != "" {
		return []string{k}
	}
	return nil
}

// unionDiscriminators returns the discriminator fields of the unions of a type.
func unionDiscriminators(exts map[string]string) []string {
	var unions []struct{ Discriminator string }
	if json.Unmarshal([]byte(exts[unionsExtension]), &unions) != nil {
		return nil
	}
	var out []string
	for _, u := range unions {
		if u.Discriminator != "" {
			out = append(out, u.Discriminator)
		}
	}
	return out
}

// isRoot reports a type that is a resource (or list) root: it carries a
// group-version-kind.
func isRoot(exts map[string]string) bool {
	var list []struct{ Group, Version, Kind string }
	return json.Unmarshal([]byte(exts[kindExtension]), &list) == nil && len(list) > 0
}

// envelope and objectMetaFirst are the hard-coded parts of the conventional
// order: the root envelope (tier 1) and the leading ObjectMeta fields (N5).
var (
	envelope        = []string{"apiVersion", "kind", "metadata"}
	objectMetaFirst = []string{"name", "namespace", "labels", "annotations"}
)

// ranker ranks the children of one parent by (tier, position, name).
type ranker struct {
	root           bool
	keys           []string
	discriminators []string
	objectMeta     bool
}

func newRanker(parent Field) ranker {
	r := ranker{keys: listKeys(parent.Extensions), objectMeta: parent.Component == objectMetaComponent}
	if parent.target != nil {
		r.root = isRoot(parent.target.Extensions)
		r.discriminators = unionDiscriminators(parent.target.Extensions)
	}
	return r
}

func (r ranker) rank(child Field) (tier, pos int) {
	name := child.Name
	if i := slices.Index(envelope, name); r.root && i >= 0 {
		return 1, i
	}
	if i := slices.Index(r.keys, name); i >= 0 {
		return 2, i
	}
	if i := slices.Index(r.discriminators, name); i >= 0 {
		return 3, i
	}
	if name == "metadata" || (child.Component == objectMetaComponent && !child.Array && !child.Map) {
		return 4, 0
	}
	if i := slices.Index(objectMetaFirst, name); r.objectMeta && i >= 0 {
		return 4, 1 + i
	}
	if r.root && name == "status" {
		return 6, 0
	}
	return 5, 0
}

func (r ranker) less(a, b Field) bool {
	ta, pa := r.rank(a)
	tb, pb := r.rank(b)
	if ta != tb {
		return ta < tb
	}
	if pa != pb {
		return pa < pb
	}
	return a.Name < b.Name
}

// FieldLess reports whether child a sorts before child b of parent in mode o.
// OrderFile ranks like OrderConventional.
func FieldLess(parent, a, b Field, o Order) bool {
	if o == OrderAlpha {
		return a.Name < b.Name
	}
	return newRanker(parent).less(a, b)
}

// SortFields sorts the children of parent in mode o. OrderFile sorts like
// OrderConventional; the editor applies the file order itself.
func SortFields(parent Field, fields []Field, o Order) {
	if o == OrderAlpha {
		sort.SliceStable(fields, func(i, j int) bool { return fields[i].Name < fields[j].Name })
		return
	}
	r := newRanker(parent)
	sort.SliceStable(fields, func(i, j int) bool { return r.less(fields[i], fields[j]) })
}
