package clip

import (
	"fmt"
	"sort"
	"strings"

	"github.com/ninlil/kubectl-curio/internal/schema"
)

// Section is one entry of the copy overlay: the key that copies it, what it
// is called and the plain text it copies.
type Section struct{ Key, Label, Text string }

// FieldSections lists the parts of a field that can be copied, in overlay
// order; the first one is what yy copies. path is the field path, or the
// qualified resource name for the root. Sections without text are left out.
func FieldSections(f schema.Field, path []string) []Section {
	detail := f.Detail()
	summary, _, _ := strings.Cut(detail, "\n")
	all := []Section{
		{"p", "field path", strings.Join(path, ".")},
		{"d", "description", f.Description},
		{"s", "summary", summary},
		{"t", "defining type", f.Component},
		{"x", "extensions", extensions(f.Extensions)},
		{"a", "everything", detail},
	}
	out := make([]Section, 0, len(all))
	for _, s := range all {
		if s.Text = joinTrimmed(strings.Split(s.Text, "\n")); s.Text != "" {
			out = append(out, s)
		}
	}
	return out
}

// extensions lists the extensions as "key: value" lines in key order, as
// Field.Detail does.
func extensions(ext map[string]string) string {
	keys := make([]string, 0, len(ext))
	for k := range ext {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	lines := make([]string, len(keys))
	for i, k := range keys {
		lines[i] = fmt.Sprintf("%s: %s", k, ext[k])
	}
	return strings.Join(lines, "\n")
}
