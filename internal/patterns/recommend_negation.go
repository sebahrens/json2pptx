package patterns

import "regexp"

// numberFreeRE matches an intent that says the slide carries no figures: "no
// numbers", "without metrics", "number-free", "purely qualitative". The word
// "numbers" in it must not read as a request for number-led visuals
// (go-slide-creator-izxmp: "five design principles ... no numbers" ranked
// kpi-3up first).
var numberFreeRE = regexp.MustCompile(`\b(?:(?:no|without|zero|not any|non[- ]?numeric)\s+(?:numbers?|numerals?|figures?|metrics?|kpis?|statistics?|stats|quantit\w+|data|values?)|number[- ]?free|numberless|purely qualitative|purely conceptual)\b`)

// stripNumberFree removes the number-free phrases from a lower-cased intent and
// reports whether it found any.
func stripNumberFree(intentLower string) (string, bool) {
	if !numberFreeRE.MatchString(intentLower) {
		return intentLower, false
	}
	return numberFreeRE.ReplaceAllString(intentLower, " "), true
}

// numberLedPatterns are the named patterns whose point is a figure.
var numberLedPatterns = map[string]bool{
	"kpi-inline": true, "stat-hero": true, "metric-list": true,
	"numeric-heatmap": true, "waterfall-bridge": true, "progress-list": true,
}

// numberFreePenalty is subtracted from a figure-led candidate when the intent
// says there are no figures: large enough to fall below the 0.5 cut-off from
// any base score.
const numberFreePenalty = 0.6

// isNumberLedPattern reports whether a pattern shows figures.
func isNumberLedPattern(name string) bool {
	return IsKPINupPattern(name) || numberLedPatterns[name]
}
