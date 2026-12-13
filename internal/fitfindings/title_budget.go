package fitfindings

import (
	"strings"

	"github.com/sebahrens/json2pptx/internal/types"
)

// titleBudgetProbes are the fillers TitleBudgetChars measures: mixed-width
// English words of ordinary length, the same kind of text a headline holds, and
// a figure-led headline (digits, currency and percent signs, capitals), which
// is wider per character. The budget is the smaller of the two, so a headline
// that quotes numbers is no longer longer than the budget shown
// (go-slide-creator-taek1).
var titleBudgetProbes = []string{
	strings.Repeat("Strategy delivers measured revenue growth across the whole business ", 8),
	strings.Repeat("Revenue grew 12% to $50M in FY26 as EMEA demand doubled and margin held at 31% ", 8),
}

// TitleBudgetChars is the title budget an agent is shown for a content slide
// on the placeholder ph (list_slide_kinds budgets, get_started): the longest
// run of ordinary words that the validator's own title checks leave clean,
// that is no flagged measurement (MeasureTitleInPlaceholder: overflow, or a
// shrink below the comfort scale) and no TITLE_TOO_LONG (a third line at the
// rendered size). It calls the functions validation calls, so the number
// shown and the number enforced cannot drift (go-slide-creator-41zq1). Words
// wider than ordinary ones reach the limit sooner; the finding then quotes
// its own figure for that title. Returns 0 when the title is not measurable.
func TitleBudgetChars(ph *types.PlaceholderInfo) int {
	if ph == nil || ph.FontSize <= 0 || ph.Bounds.Width <= 0 || ph.Bounds.Height <= 0 {
		return 0
	}
	budget := 0
	for _, probe := range titleBudgetProbes {
		n := titleBudgetCharsFor(ph, probe)
		if n == 0 {
			return 0
		}
		if budget == 0 || n < budget {
			budget = n
		}
	}
	return budget
}

// titleBudgetCharsFor is the longest run of words of probe the title checks
// leave clean on ph.
func titleBudgetCharsFor(ph *types.PlaceholderInfo, probe string) int {
	words := strings.Fields(probe)
	clean := func(n int) (string, bool) {
		text := strings.Join(words[:n], " ")
		m := MeasureTitleInPlaceholder(text, ph)
		if !m.OK || m.Flagged() {
			return text, false
		}
		return text, TitleTooLongFinding("", text, ph.FontFamily, ph.TextCaps, m.RenderedSizeHPt(ph.FontSize), ph.Bounds.Width) == nil
	}
	lo, hi := 0, len(words)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if _, ok := clean(mid); ok {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	if lo == 0 {
		return 0
	}
	text, _ := clean(lo)
	return len([]rune(text))
}
