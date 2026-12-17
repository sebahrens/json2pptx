package fitfindings

import (
	"strings"

	"github.com/sebahrens/json2pptx/internal/types"
)

// SideTitleBudget is the title budget of a title standing in a side rail
// of layout l: the longest run of ordinary words whose measurement
// (MeasureTitleInLayout, the room generation fits a rail title with) is not
// flagged. A rail sets a title on as many lines as its column holds, so a band's
// two-line limit and one-line strip do not apply: validation reports a rail
// title where it overflows the column or fragments into near-single-word lines.
// Returns 0 when ph is not measurable.
func SideTitleBudget(ph *types.PlaceholderInfo, l *types.LayoutMetadata) (chars, lines int) {
	if ph == nil || l == nil || ph.FontSize <= 0 || ph.Bounds.Width <= 0 || ph.Bounds.Height <= 0 {
		return 0, 0
	}
	for _, probe := range titleBudgetProbes {
		words := strings.Fields(probe)
		clean := func(n int) bool {
			m := MeasureTitleInLayout(strings.Join(words[:n], " "), ph, l)
			return m.OK && !m.Flagged() && !m.FragmentedRail()
		}
		lo, hi := 0, len(words)
		for lo < hi {
			mid := (lo + hi + 1) / 2
			if clean(mid) {
				lo = mid
			} else {
				hi = mid - 1
			}
		}
		if lo == 0 {
			return 0, 0
		}
		n := len([]rune(strings.Join(words[:lo], " ")))
		if chars == 0 || n < chars {
			m := MeasureTitleInLayout(strings.Join(words[:lo], " "), ph, l)
			chars, lines = n, m.Lines
		}
	}
	return chars, lines
}
