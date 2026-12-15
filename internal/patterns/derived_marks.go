package patterns

import (
	"regexp"
	"strings"
)

// Marks the engine derives from what a spec already says (go-slide-creator-7lu1h).
//
// A designer pins the date a plan turns on (a freeze, a deadline, a decision)
// on the exhibit; an author who wrote it into a description has said it
// already. These helpers read that sentence and hand back the short label the
// exhibit's own marker carries. Nothing here is a field: an authored marker
// always wins.

const (
	markDateWord = `(?:jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|jun(?:e)?|jul(?:y)?|aug(?:ust)?|sep(?:t(?:ember)?)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?)`
	markDate     = `(?:\d{1,2}(?:st|nd|rd|th)? ` + markDateWord + `(?: \d{4})?|` + markDateWord + ` \d{1,2}(?:st|nd|rd|th)?(?:,? \d{4})?|` + markDateWord + ` \d{4}|q[1-4] (?:fy)?\d{2,4})`
	markWord     = `(?:freeze|deadline|decision|go-live|gate)`
)

var (
	// "1 October freeze", "Q3 FY27 gate"
	markDateFirstRE = regexp.MustCompile(`(?i)\b(` + markDate + `)\s+(` + markWord + `)\b`)
	// "decision needed on 14 January", "deadline of 1 October"
	markWordFirstRE = regexp.MustCompile(`(?i)\b(` + markWord + `)\b(?:\s+\w+){0,2}?\s+(?:on|by|at|of|is|for)\s+(?:the\s+)?(` + markDate + `)\b`)
)

// deadlineMarkLabel reads a short mark label ("1 October freeze", "Decision:
// 14 January") from text that names a date next to one of freeze, deadline,
// decision, go-live or gate. ok is false when the text names no such date.
func deadlineMarkLabel(text string) (string, bool) {
	if m := markDateFirstRE.FindStringSubmatch(text); m != nil {
		return m[1] + " " + strings.ToLower(m[2]), true
	}
	if m := markWordFirstRE.FindStringSubmatch(text); m != nil {
		w := strings.ToLower(m[1])
		return strings.ToUpper(w[:1]) + w[1:] + ": " + m[2], true
	}
	return "", false
}

// markAfterRE is "after the 1 October freeze": the text follows the date
// rather than working toward it.
var markAfterRE = regexp.MustCompile(`(?i)\bafter\b[^.;,]{0,25}(?:` + markDate + `|` + markWord + `)`)

// deadlineMarkAfter reports whether the text places itself after the date it
// names, so its mark belongs at the start of the phase, not the end.
func deadlineMarkAfter(text string) bool { return markAfterRE.MatchString(text) }
