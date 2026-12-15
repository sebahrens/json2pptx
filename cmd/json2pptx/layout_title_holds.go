package main

import (
	"fmt"
	"sync"

	"github.com/sebahrens/json2pptx/internal/fitfindings"
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

func init() {
	layout.TitleHolds = layoutTitleHolds
}

// titleHoldsCache memoizes titleHoldsCleanly: a pure function of the title and
// the title frame, asked once per layout of the template for every slide.
var (
	titleHoldsMu    sync.Mutex
	titleHoldsCache = map[string]bool{}
)

const titleHoldsCacheMax = 50000

// layoutTitleHolds is layout.TitleHolds: whether the title frame of l holds
// title cleanly. A layout that carries no content title (a cover, divider or
// closing), has none, or sets it in a side rail (which wraps down its column
// by design) holds any title.
func layoutTitleHolds(l *types.LayoutMetadata, title string) bool {
	if l == nil || !generator.ContentTitleLayoutEligible(template.EffectiveCanonicalType(l)) || generator.IsSideTitle(l) {
		return true
	}
	ph := fitfindings.TitlePlaceholderIn(l, "title")
	if ph == nil || ph.FontSize <= 0 || ph.Bounds.Width <= 0 || ph.Bounds.Height <= 0 {
		return true
	}
	return titleHoldsCleanly(title, ph)
}

// titleHoldsCleanly is the check the title budget shown to authors is measured
// with (fitfindings.TitleBudgetChars): the measured fit flags nothing, the wrap
// regime did not have to rescue the title, and it draws no TITLE_TOO_LONG.
func titleHoldsCleanly(title string, ph *types.PlaceholderInfo) bool {
	key := fmt.Sprintf("%v|%d|%s|%t|%d|%t|%d|%s", ph.Bounds, ph.FontSize, ph.FontFamily, ph.TextCaps, ph.LineSpacingPct, ph.TextBold, ph.CharSpacingHPt, title)
	titleHoldsMu.Lock()
	v, ok := titleHoldsCache[key]
	titleHoldsMu.Unlock()
	if ok {
		return v
	}
	m := fitfindings.MeasureTitleInPlaceholder(title, ph)
	holds := !m.OK || (!m.Flagged() && !m.Wrapped &&
		fitfindings.TitleTooLongFinding("", title, ph.FontFamily, ph.TextCaps, m.RenderedSizeHPt(ph.FontSize), ph.Bounds.Width) == nil)
	titleHoldsMu.Lock()
	if len(titleHoldsCache) >= titleHoldsCacheMax {
		clear(titleHoldsCache)
	}
	titleHoldsCache[key] = holds
	titleHoldsMu.Unlock()
	return holds
}
