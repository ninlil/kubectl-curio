package catalog

import (
	"sort"
	"strings"
)

// Filter returns the entries matching q as a case-insensitive prefix,
// substring or subsequence of the plural, singular, short names, kind, group
// or qualified name; best matches first.
func Filter(all []Entry, q string) []Entry { return filter(all, q, 3) }

// filter is Filter with a minimum query length for scattered-letter matches.
func filter(all []Entry, q string, scatterMin int) []Entry {
	q = strings.ToLower(strings.TrimSpace(q))
	type scored struct {
		e     Entry
		score int
	}
	var hits []scored
	for _, e := range all {
		if s, ok := matchScore(q, e, scatterMin); ok {
			hits = append(hits, scored{e, s})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score < hits[j].score
		}
		return lessEntry(hits[i].e, hits[j].e)
	})
	out := make([]Entry, len(hits))
	for i, h := range hits {
		out[i] = h.e
	}
	return out
}

// MatchText scores q against candidates as the resource filter does: 0 for
// a case-insensitive prefix, 1 for a substring, 2 for scattered letters
// (queries of 3 or more letters); the best tier of any candidate counts.
func MatchText(q string, candidates ...string) (score int, ok bool) {
	return matchText(strings.ToLower(strings.TrimSpace(q)), 3, candidates...)
}

// matchText is MatchText for a lower-cased q, with scattered letters from
// scatterMin letters on.
func matchText(q string, scatterMin int, candidates ...string) (int, bool) {
	if q == "" {
		return 0, true
	}
	scattered := len(q) >= scatterMin
	best, found := 0, false
	for _, cand := range candidates {
		cand = strings.ToLower(cand)
		s := -1
		switch {
		case cand == "":
		case strings.HasPrefix(cand, q):
			s = 0
		case strings.Contains(cand, q):
			s = 1
		case scattered && isSubsequence(q, cand):
			s = 2
		}
		if s >= 0 && (!found || s < best) {
			best, found = s, true
		}
	}
	return best, found
}

// matchScore scores an entry. Scattered letters only count against names
// and only for longer queries, otherwise "ds" would match half of the list.
func matchScore(q string, e Entry, scatterMin int) (int, bool) {
	names, okNames := matchText(q, scatterMin, e.names()...)
	other, okOther := matchText(q, len(q)+1, e.Group, e.QualifiedName())
	switch {
	case okNames && okOther:
		return min(names, other), true
	case okNames:
		return names, true
	}
	return other, okOther
}

func isSubsequence(q, s string) bool {
	i := 0
	for _, c := range s {
		if i < len(q) && rune(q[i]) == c {
			i++
		}
	}
	return i == len(q)
}
