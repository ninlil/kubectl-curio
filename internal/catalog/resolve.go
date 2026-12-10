package catalog

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Resolution is the result of resolving user input.
type Resolution struct {
	Entry     Entry
	FieldPath []string // the dotted path after the resource name
	// Alternatives are the same resource in other groups; the chosen entry
	// is the one of the built-in group.
	Alternatives []Entry
}

// NotFoundError means no resource matches the input.
type NotFoundError struct {
	Input       string
	APIVersion  string   // set when the API version filter excluded the match
	Available   []string // group-versions the resource is served in
	Suggestions []string // qualified names that look similar
}

func (e *NotFoundError) Error() string {
	switch {
	case e.APIVersion != "":
		return fmt.Sprintf("resource %q is not served in API version %q (available: %s)",
			e.Input, e.APIVersion, strings.Join(e.Available, ", "))
	case len(e.Suggestions) > 0:
		return fmt.Sprintf("resource %q not found; did you mean: %s", e.Input, strings.Join(e.Suggestions, ", "))
	}
	return fmt.Sprintf("resource %q not found", e.Input)
}

// AmbiguousError means several groups match and none of them is built in, so
// guessing would be arbitrary.
type AmbiguousError struct {
	Input      string
	Candidates []Entry
}

func (e *AmbiguousError) Error() string {
	names := make([]string, len(e.Candidates))
	for i, c := range e.Candidates {
		names[i] = c.QualifiedName()
	}
	return fmt.Sprintf("%q matches several resources: %s; qualify it with a group, e.g. %q",
		e.Input, strings.Join(names, ", "), names[0])
}

// Resolve finds the resource named by input, like `kubectl explain`: the
// resource is the plural, singular, short name or kind (any case), optionally
// followed by a group or version and group (`deployments.apps`,
// `deployments.v1.apps`), and then a field path (`deploy.spec.template`).
// apiVersion, when not empty, limits the served versions (see
// Entry.MatchesAPIVersion).
func (c *Catalog) Resolve(input, apiVersion string) (Resolution, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return Resolution{}, errors.New("no resource given")
	}
	parts := strings.Split(strings.ReplaceAll(input, "/", "."), ".")
	for _, p := range parts {
		if p == "" {
			return Resolution{}, fmt.Errorf("invalid resource %q", input)
		}
	}

	// The longest prefix that names a resource wins, so a group such as
	// "apps" or "helm.cattle.io" is not mistaken for a field.
	for i := len(parts); i >= 1; i-- {
		if matches := c.match(parts[:i], apiVersion); len(matches) > 0 {
			res, err := choose(input, matches)
			res.FieldPath = parts[i:]
			return res, err
		}
	}
	return Resolution{}, c.notFound(parts, apiVersion)
}

func (c *Catalog) match(parts []string, apiVersion string) []Entry {
	name := strings.ToLower(parts[0])
	quals := make([]string, len(parts)-1)
	for i, q := range parts[1:] {
		quals[i] = strings.ToLower(q)
	}
	var out []Entry
	for _, e := range c.entries {
		if !contains(e.names(), name) {
			continue
		}
		if len(quals) > 0 && !qualifiersMatch(e, quals) {
			continue
		}
		if apiVersion != "" && !e.MatchesAPIVersion(apiVersion) {
			continue
		}
		out = append(out, e)
	}
	return out
}

// qualifiersMatch accepts the group, version.group and group.version forms.
func qualifiersMatch(e Entry, quals []string) bool {
	group, version := strings.ToLower(e.Group), strings.ToLower(e.Version)
	if group != "" && strings.Join(quals, ".") == group {
		return true
	}
	if quals[0] == version && strings.Join(quals[1:], ".") == group {
		return true
	}
	last := len(quals) - 1
	return last > 0 && quals[last] == version && strings.Join(quals[:last], ".") == group
}

// choose picks one entry per group (the preferred version) and then the
// group: built-in groups first, the core group before the others.
func choose(input string, matches []Entry) (Resolution, error) {
	byGroup := map[string]Entry{}
	for _, e := range matches {
		cur, ok := byGroup[e.Group]
		if !ok || better(e, cur) {
			byGroup[e.Group] = e
		}
	}
	chosen := make([]Entry, 0, len(byGroup))
	for _, e := range byGroup {
		chosen = append(chosen, e)
	}
	sort.Slice(chosen, func(i, j int) bool {
		if chosen[i].builtin() != chosen[j].builtin() {
			return chosen[i].builtin()
		}
		return chosen[i].Group < chosen[j].Group
	})

	if len(chosen) > 1 && !chosen[0].builtin() {
		return Resolution{}, &AmbiguousError{Input: input, Candidates: chosen}
	}
	return Resolution{Entry: chosen[0], Alternatives: chosen[1:]}, nil
}

func better(a, b Entry) bool {
	if a.Preferred != b.Preferred {
		return a.Preferred
	}
	return compareVersions(a.Version, b.Version) < 0
}

func (c *Catalog) notFound(parts []string, apiVersion string) error {
	nf := &NotFoundError{Input: parts[0]}
	if apiVersion != "" {
		var served []string
		for _, e := range c.match(parts[:1], "") {
			served = append(served, e.GroupVersion())
		}
		if len(served) > 0 {
			nf.APIVersion, nf.Available = apiVersion, served
			return nf
		}
	}
	// Scattered letters need a longer query here, or "nope" would suggest half the list.
	for i, e := range filter(c.Preferred(), parts[0], 5) {
		if i == 5 {
			break
		}
		nf.Suggestions = append(nf.Suggestions, e.QualifiedName())
	}
	return nf
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
