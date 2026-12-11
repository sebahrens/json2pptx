// Package textdist holds the one edit-distance and closest-match
// implementation of the root module, used for "did you mean" suggestions.
// svggen is a separate module and keeps its own copy in
// svggen/internal/textdist.
package textdist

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

// Closest returns the candidate nearest to target by case-sensitive edit
// distance together with that distance. Ties go to the earliest candidate. It
// returns ("", -1) when candidates is empty; callers apply their own limit to
// the returned distance, or use Within.
func Closest(target string, candidates []string) (string, int) {
	best, bestDist := "", -1
	for _, c := range candidates {
		if d := Distance(target, c); bestDist < 0 || d < bestDist {
			best, bestDist = c, d
		}
	}
	return best, bestDist
}

// Within is Closest limited to candidates at most limit edits away; it returns
// ("", -1) when none qualifies.
func Within(target string, candidates []string, limit int) (string, int) {
	best, d := Closest(target, candidates)
	if d < 0 || d > limit {
		return "", -1
	}
	return best, d
}
