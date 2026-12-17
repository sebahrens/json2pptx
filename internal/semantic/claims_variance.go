package semantic

import (
	"regexp"
	"strings"
)

const claimBenchmark = `(?:(?:the|a|its)\s+)?(?:Q[1-4]\s+)?(?:plan|target|budget|forecast)\b`

var (
	claimVarianceSuffix   = regexp.MustCompile(`(?i)^\s*(?:against|versus|vs\.?|above|below|ahead of|behind|over|under|to)\s+` + claimBenchmark)
	claimVarianceBaseline = regexp.MustCompile(`(?i)\b(?:against|versus|vs\.?)\s+` + claimBenchmark + `\s+(?:of\s+)?(?:[$€£]\s*)?\d[\d,]*(?:\.\d+)?\s*(?:bn|million|billion|m|b|k|%)?\s*$`)
	claimVarianceAside    = regexp.MustCompile(`(?i)^\s*(?:[+−-]?\s*[$€£]\s*\d[\d,]*(?:\.\d+)?\s*(?:bn|million|billion|m|b|k)?(?:\s+or)?\s*)?$`)
)

// claimComparesWithBenchmark recognizes a percentage tied to a plan or target.
// A series' temporal changes do not supply evidence for this comparison.
func claimComparesWithBenchmark(c claimRef) bool {
	if c.fig.unit != unitPct {
		return false
	}
	text := c.field.text
	matched := false
	for _, loc := range claimNumRe.FindAllStringIndex(text, -1) {
		if strings.TrimSpace(text[loc[0]:loc[1]]) != c.fig.text {
			continue
		}
		left, right := text[:loc[0]], text[loc[1]:]
		if !claimVarianceSuffix.MatchString(right) {
			open := strings.LastIndexByte(left, '(')
			if open < 0 || !strings.HasPrefix(strings.TrimSpace(right), ")") ||
				!claimVarianceAside.MatchString(left[open+1:]) || !claimVarianceBaseline.MatchString(left[:open]) {
				return false
			}
		}
		matched = true
	}
	return matched
}
