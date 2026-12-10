package catalog

import "strings"

// MatchesAPIVersion reports whether the entry is served in the API version
// described by s, as given to --api-version. Accepted, in any case:
//
//   - "group/version" exactly like kubectl explain: "apps/v1"
//   - a bare version: "v1" (any group serving it, including the core group)
//   - a bare group: "apps" (any of its versions)
//   - the relaxed "group.version" and "version.group"
func (e Entry) MatchesAPIVersion(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	group, version := strings.ToLower(e.Group), strings.ToLower(e.Version)
	if g, v, ok := strings.Cut(s, "/"); ok {
		return g == group && v == version
	}
	switch {
	case s == version:
		return true
	case group == "":
		return false
	}
	return s == group || s == group+"."+version || s == version+"."+group
}
