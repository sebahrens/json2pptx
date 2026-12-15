package slides

import (
	"regexp"
	"strings"
)

// A KPI caption that already names its comparison ("Share of over-80s by 2030,
// up from 5.1%") carries a comparator the author never typed into the field.
// The engine reads it out: the caption keeps what is measured and the
// comparison stands under the value as the card's comparator line, with an
// arrow glyph in ink for a direction, never colour alone
// (go-slide-creator-7lu1h). An authored comparator, delta or trend always wins.

// kpiDerivedComparatorMax mirrors the comparator budget of the kpi-Nup
// patterns (patterns.kpiComparatorMaxChars): a longer phrase stays a caption.
const kpiDerivedComparatorMax = 40

var (
	// ", up from 5.1%", "(down from EUR 1.2m)"
	kpiDirectionRE = regexp.MustCompile(`(?i)\s*[,;(\x{2013}\x{2014}]\s*(up|down)\s+from\s+([^()]+?)\)?\s*$`)
	// ", vs target 97%", "(vs FY25: 91.4%)", "- versus plan"
	kpiVersusRE = regexp.MustCompile(`(?i)\s*[,;(\x{2013}\x{2014}]\s*((?:vs\.?|versus|against)\s+[^()]+?)\)?\s*$`)
	// ", +2.1%-pt vs FY25", "(-3 pts)"
	kpiSignedRE = regexp.MustCompile(`(?i)\s*[,;(]\s*([+\-\x{2212}]\s?\d[\d.,]*\s?(?:%-?pts?|pp|pts|%-points?|%)(?:\s+[^()]+?)?)\)?\s*$`)
)

// deriveKPIComparator splits a caption into what is measured and the
// comparison it ends with. ok is false when the caption names none, or the
// comparison would not fit the comparator line or leave a caption.
func deriveKPIComparator(small string) (caption, comparator string, ok bool) {
	small = strings.TrimSpace(small)
	var cmp string
	var m []int
	switch {
	case kpiDirectionRE.MatchString(small):
		m = kpiDirectionRE.FindStringSubmatchIndex(small)
		arrow := "↑"
		if strings.EqualFold(small[m[2]:m[3]], "down") {
			arrow = "↓"
		}
		cmp = arrow + " from " + strings.TrimSpace(small[m[4]:m[5]])
	case kpiVersusRE.MatchString(small):
		m = kpiVersusRE.FindStringSubmatchIndex(small)
		cmp = strings.TrimSpace(small[m[2]:m[3]])
	case kpiSignedRE.MatchString(small):
		m = kpiSignedRE.FindStringSubmatchIndex(small)
		cmp = strings.TrimSpace(small[m[2]:m[3]])
		arrow := "↑"
		if strings.HasPrefix(cmp, "-") || strings.HasPrefix(cmp, "−") {
			arrow = "↓"
		}
		cmp = arrow + " " + cmp
	default:
		return "", "", false
	}
	caption = strings.TrimSpace(small[:m[0]])
	if len([]rune(caption)) < 3 || len([]rune(cmp)) > kpiDerivedComparatorMax {
		return "", "", false
	}
	return caption, cmp, true
}
