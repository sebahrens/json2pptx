// Package textdist holds the one edit-distance and closest-match
// implementation of the svggen module, used for "did you mean" suggestions.
package textdist

import "strings"

// Distance returns the Levenshtein edit distance between a and b, counted in
// runes.
func Distance(a, b string) int {
	ar, br := []rune(a), []rune(b)
	prev := make([]int, len(br)+1)
	cur := make([]int, len(br)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ar); i++ {
		cur[0] = i
		for j := 1; j <= len(br); j++ {
			cost := 1
			if ar[i-1] == br[j-1] {
				cost = 0
			}
			cur[j] = min(cur[j-1]+1, prev[j]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(br)]
}

// Closest returns the candidate nearest to target by case-insensitive edit
// distance, or "" when none lies within limit. Ties go to the
// lexicographically smaller candidate, so the result does not depend on the
// order of candidates.
func Closest(target string, candidates []string, limit int) string {
	lower := strings.ToLower(target)
	best, bestDist := "", limit+1
	for _, c := range candidates {
		if d := Distance(lower, strings.ToLower(c)); d < bestDist || (d == bestDist && c < best) {
			best, bestDist = c, d
		}
	}
	if bestDist > limit {
		return ""
	}
	return best
}
