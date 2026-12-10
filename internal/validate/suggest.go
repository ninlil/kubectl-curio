package validate

import (
	"slices"
	"strings"
)

// Suggest returns the candidate closest to name for a "did you mean"
// hint: case-insensitive Damerau-Levenshtein distance of at most 1 for names
// of 3 or 4 letters and 2 for longer ones, and below half the name length.
// Names shorter than 3 letters get no suggestion; ties go to the first
// candidate in sorted order.
func Suggest(name string, candidates []string) (string, bool) {
	n := len([]rune(name))
	if n < 3 {
		return "", false
	}
	limit := 2
	if n <= 4 {
		limit = 1
	}
	sorted := slices.Clone(candidates)
	slices.Sort(sorted)
	best, bestDist := "", limit+1
	for _, c := range sorted {
		d := distance(strings.ToLower(name), strings.ToLower(c))
		if d < bestDist && 2*d < n {
			best, bestDist = c, d
		}
	}
	return best, best != ""
}

// distance is the optimal string alignment distance: insertions, deletions,
// substitutions and transpositions of neighbours each cost 1.
func distance(a, b string) int {
	x, y := []rune(a), []rune(b)
	prev2 := make([]int, len(y)+1)
	prev := make([]int, len(y)+1)
	cur := make([]int, len(y)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(x); i++ {
		cur[0] = i
		for j := 1; j <= len(y); j++ {
			cost := 1
			if x[i-1] == y[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
			if i > 1 && j > 1 && x[i-1] == y[j-2] && x[i-2] == y[j-1] {
				cur[j] = min(cur[j], prev2[j-2]+1)
			}
		}
		prev2, prev, cur = prev, cur, prev2
	}
	return prev[len(y)]
}
