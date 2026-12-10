package schema

import (
	"fmt"
	"sort"
	"strings"
)

// PathError reports why a field path could not be followed (US-003).
type PathError struct {
	Root      string   // kind of the resource the path starts at
	Path      []string // the path as given
	Valid     []string // the longest prefix that exists
	Segment   string   // the segment that failed
	Available []string // fields available at the failure point
	Reason    PathReason
	Type      string // type of the last valid field, for scalars
}

// PathReason is the kind of failure of a PathError.
type PathReason int

// The reasons a path fails.
const (
	NoSuchField PathReason = iota
	NotAnObject            // the last valid field has no fields of its own
	Recursive              // the last valid field is a recursive type shown as a cycle marker
)

func (e *PathError) Error() string {
	where := e.Root
	if len(e.Valid) > 0 {
		where = strings.Join(e.Valid, ".")
	}
	switch e.Reason {
	case NotAnObject:
		return fmt.Sprintf("%s (%s) has no fields, so %q cannot be opened", where, e.Type, e.Segment)
	case Recursive:
		return fmt.Sprintf("%s is a recursive type that is already expanded above, so %q cannot be opened by path",
			where, e.Segment)
	}
	return fmt.Sprintf("field %q not found in %s; available: %s", e.Segment, where, strings.Join(e.Available, ", "))
}

// Walk follows a field path from root and returns the field of each segment
// in order; the last one is the target, and an empty path returns nothing
// (the target is root itself). Names match exactly first, then ignoring case.
// Arrays and maps of objects are walked through without an index or key, like
// `kubectl explain` does.
func (d *Document) Walk(root Field, path []string) ([]Field, error) {
	chain := make([]Field, 0, len(path))
	cur := root
	for i, seg := range path {
		fail := func(reason PathReason, avail []string) error {
			return &PathError{
				Root: root.Name, Path: path, Valid: path[:i], Segment: seg,
				Available: avail, Reason: reason, Type: cur.Type,
			}
		}
		if cur.Cycle {
			return nil, fail(Recursive, nil)
		}
		kids := d.Children(cur)
		if len(kids) == 0 {
			return nil, fail(NotAnObject, nil)
		}
		next, ok := pick(kids, seg)
		if !ok {
			names := make([]string, len(kids))
			for j, k := range kids {
				names[j] = k.Name
			}
			sort.Strings(names)
			return nil, fail(NoSuchField, names)
		}
		chain = append(chain, next)
		cur = next
	}
	return chain, nil
}

func pick(fields []Field, name string) (Field, bool) {
	for _, f := range fields {
		if f.Name == name {
			return f, true
		}
	}
	for _, f := range fields {
		if strings.EqualFold(f.Name, name) {
			return f, true
		}
	}
	return Field{}, false
}
