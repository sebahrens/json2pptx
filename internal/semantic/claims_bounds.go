package semantic

import (
	"regexp"
	"slices"
	"strings"
)

var (
	claimBoundBefore = regexp.MustCompile(`(?i)\b(?:max(?:imum)?\.?|min(?:imum)?\.?|up to|at most|at least|no more than|no less than|capped at|(?:cap|limit) of)\s*$`)
	claimBoundAfter  = regexp.MustCompile(`(?i)^\s+(?:(?:fee|cost|budget|spend)\s+)?(?:cap|limit|ceiling|floor)\b`)
)

// explicitClaimBound identifies bounds stated next to the number. A bid's
// quoted fee is an observation, so it cannot contradict a fee ceiling merely
// by differing from it. For repeated spellings, keep checking any figure that
// could refer to an observation with the same word window.
func explicitClaimBound(text string, figure claimFigure) bool {
	matched := false
	for _, m := range claimNumRe.FindAllStringSubmatchIndex(text, -1) {
		if strings.TrimSpace(text[m[0]:m[1]]) != figure.text {
			continue
		}
		other, ok := parseFigure(text, m)
		if !ok || !slices.Equal(figure.window, other.window) {
			continue
		}
		end := m[0] + len(strings.TrimRight(text[m[0]:m[1]], " \t\r\n"))
		if !claimBoundBefore.MatchString(text[:m[0]]) && !claimBoundAfter.MatchString(text[end:]) {
			return false
		}
		matched = true
	}
	return matched
}
