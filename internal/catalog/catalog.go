// Package catalog turns discovery data into a searchable list of resources
// and resolves user input (names, qualifiers, --api-version) to one of them.
package catalog

import (
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/ninlil/kubectl-curio/internal/cluster"
)

// Entry is one resource in one group-version.
type Entry struct {
	Group      string // empty for the core group
	Version    string
	Name       string // plural, e.g. "deployments"
	Singular   string
	Kind       string
	ShortNames []string
	Namespaced bool
	Preferred  bool // the preferred version of its group
}

// GroupVersion formats the group and version as served: "apps/v1" or "v1".
func (e Entry) GroupVersion() string {
	if e.Group == "" {
		return e.Version
	}
	return e.Group + "/" + e.Version
}

// QualifiedName is the plural name with its group, like kubectl prints it:
// "deployments.apps", or just "pods" for the core group.
func (e Entry) QualifiedName() string {
	if e.Group == "" {
		return e.Name
	}
	return e.Name + "." + e.Group
}

// names are the lowercase names the entry can be addressed by.
func (e Entry) names() []string {
	out := []string{strings.ToLower(e.Name), strings.ToLower(e.Kind)}
	if e.Singular != "" {
		out = append(out, strings.ToLower(e.Singular))
	}
	for _, s := range e.ShortNames {
		out = append(out, strings.ToLower(s))
	}
	return out
}

// builtin reports whether the group belongs to Kubernetes itself: the core
// group and the groups without a dot, like kubectl's own preference.
func (e Entry) builtin() bool { return !strings.Contains(e.Group, ".") }

// Catalog is the list of resources a cluster serves.
type Catalog struct {
	entries []Entry
}

// New builds the catalog from discovery data. Subresources (names with a
// "/") are left out.
func New(d cluster.Discovery) *Catalog {
	preferred := make(map[string]string, len(d.Groups))
	versions := make(map[string][]string, len(d.Groups))
	for _, g := range d.Groups {
		preferred[g.Name] = g.PreferredVersion
		versions[g.Name] = g.Versions
	}

	c := &Catalog{}
	for _, r := range d.Resources {
		if strings.Contains(r.Name, "/") {
			continue
		}
		pv := preferred[r.Group]
		if pv == "" {
			pv = bestVersion(versions[r.Group], r.Version)
		}
		c.entries = append(c.entries, Entry{
			Group:      r.Group,
			Version:    r.Version,
			Name:       r.Name,
			Singular:   r.SingularName,
			Kind:       r.Kind,
			ShortNames: r.ShortNames,
			Namespaced: r.Namespaced,
			Preferred:  r.Version == pv,
		})
	}
	sort.SliceStable(c.entries, func(i, j int) bool { return lessEntry(c.entries[i], c.entries[j]) })
	return c
}

func lessEntry(a, b Entry) bool {
	if a.Name != b.Name {
		return a.Name < b.Name
	}
	if a.Group != b.Group {
		return a.Group < b.Group
	}
	return compareVersions(a.Version, b.Version) < 0
}

// Entries lists every resource in every served version, sorted by name.
func (c *Catalog) Entries() []Entry { return c.entries }

// Preferred lists the resources in the preferred version of their group,
// which is what a picker shows.
func (c *Catalog) Preferred() []Entry {
	var out []Entry
	for _, e := range c.entries {
		if e.Preferred {
			out = append(out, e)
		}
	}
	return out
}

// bestVersion picks the preferred of the served versions when discovery did
// not say which one is preferred.
func bestVersion(served []string, fallback string) string {
	if len(served) == 0 {
		return fallback
	}
	best := served[0]
	for _, v := range served[1:] {
		if compareVersions(v, best) < 0 {
			best = v
		}
	}
	return best
}

var versionRE = regexp.MustCompile(`^v(\d+)(?:(alpha|beta)(\d+))?$`)

// compareVersions orders Kubernetes versions by priority, best first:
// stable before beta before alpha, then higher numbers first.
func compareVersions(a, b string) int {
	ra, rb := versionRank(a), versionRank(b)
	for i := range ra {
		if ra[i] != rb[i] {
			if ra[i] > rb[i] {
				return -1
			}
			return 1
		}
	}
	return strings.Compare(a, b)
}

// versionRank is {class, major, minor}; a higher class and number is better.
func versionRank(v string) [3]int {
	m := versionRE.FindStringSubmatch(v)
	if m == nil {
		return [3]int{0, 0, 0}
	}
	major, _ := strconv.Atoi(m[1])
	class, minor := 3, 0
	switch m[2] {
	case "beta":
		class = 2
	case "alpha":
		class = 1
	}
	if m[3] != "" {
		minor, _ = strconv.Atoi(m[3])
	}
	return [3]int{class, major, minor}
}
