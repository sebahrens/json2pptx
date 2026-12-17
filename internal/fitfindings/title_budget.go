package fitfindings

import (
	"strings"
	"sync"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/types"
)

// TitleLineBudgetChars is the longest headline of at most limit characters that
// sits on one line of every placeholder in phs and draws no one-word last line (TITLE_ORPHAN). A
// total budget that is fitted by shrinking over two lines is no per-line
// budget: a title of half the total can wrap with a lone word on its second
// line, so the line width shown is the largest length that validates clean
// (go-slide-creator-41zq1, taek1). Returns 0 when nothing up to limit is clean.
func TitleLineBudgetChars(phs []*types.PlaceholderInfo, limit int) int {
	best := 0
	for _, probe := range titleLineProbes {
		n := titleLineBudgetFor(phs, probe, limit)
		if n == 0 {
			return 0
		}
		if best == 0 || n < best {
			best = n
		}
	}
	return best
}

// titleLineProbes are the fillers the one-word-last-line check runs on: the
// budget probes and a headline of short words, whose line breaks fall elsewhere.
var titleLineProbes = append([]string{
	strings.Repeat("Margin grew while churn fell and the plan held across every region this year ", 8),
}, titleBudgetProbes...)

func titleLineBudgetFor(phs []*types.PlaceholderInfo, probe string, limit int) int {
	runes := []rune(probe)
	for n := min(limit, len(runes)); n > 0; n-- {
		text := strings.TrimRight(string(runes[:n]), " ")
		if len([]rune(text)) != n {
			continue
		}
		item := &deckinput.ContentInput{Type: "text", PlaceholderID: "title", TextValue: &text}
		clean := true
		for _, ph := range phs {
			if _, f := nativeTitleLayoutReview(item, ph, ""); f != nil {
				clean = false
				break
			}
		}
		if clean {
			return n
		}
	}
	return 0
}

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

// TitleOrdinaryChars is the longest headline of ordinary words that fits ph
// without a flagged measurement: the length at which the measured title_wraps
// check fires for such a headline, above the figure TitleBudgetChars shows,
// which also holds for wide figure-led wording (go-slide-creator-wkvly).
func TitleOrdinaryChars(ph *types.PlaceholderInfo) int {
	if ph == nil || ph.FontSize <= 0 || ph.Bounds.Width <= 0 || ph.Bounds.Height <= 0 {
		return 0
	}
	return titleBudgetCharsCached(ph, 0)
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
	for i := range titleBudgetProbes {
		n := titleBudgetCharsCached(ph, i)
		if n == 0 {
			return 0
		}
		if budget == 0 || n < budget {
			budget = n
		}
	}
	return budget
}

// TitleLinesHeld is how many lines of title the placeholder ph holds at the
// smallest size the budget measures (the comfort floor), at the wrapped-title
// pitch: 1 for a one-line strip such as an 8in x 0.7in title box, 2 or more
// where the box has room. A budget advertises a second line only where this
// says there is one (go-slide-creator-gpsyz). 0 when ph is not measurable.
func TitleLinesHeld(ph *types.PlaceholderInfo) int {
	if ph == nil || ph.FontSize <= 0 || ph.Bounds.Height <= 0 {
		return 0
	}
	floorPt := float64(ph.FontSize) / 100 * float64(generator.TitleComfortScalePct(ph.FontSize)) / 100
	const emuPerPt, insetsEMU = 12700.0, 91440.0
	pitch := floorPt * 1.2 * 0.9 * emuPerPt
	lines := int((float64(ph.Bounds.Height) - insetsEMU + pitch*0.1) / pitch)
	return max(1, lines)
}

// titleBudgetKey is every field of a placeholder the title measurement reads
// (MeasureTitleInPlaceholder, TitleTooLongFinding) and the probe it is run on.
type titleBudgetKey struct {
	probe          int
	bounds         types.BoundingBox
	fontSize       int
	fontFamily     string
	textCaps       bool
	lineSpacingPct int
	bold           bool
	charSpacing    int
	authoredSize   bool
	phType         types.PlaceholderType
}

// titleBudgetCache memoizes titleBudgetCharsFor: it is a pure function of the
// key, and a deck's slides share a handful of layouts, so the binary search
// (about eight text wraps per probe) would otherwise rerun for every slide of
// every validation (CollectTitleNotActionFindings asks once a slide).
var titleBudgetCache sync.Map // titleBudgetKey -> int

func titleBudgetCharsCached(ph *types.PlaceholderInfo, probe int) int {
	key := titleBudgetKey{
		probe: probe, bounds: ph.Bounds, fontSize: ph.FontSize, fontFamily: ph.FontFamily,
		textCaps: ph.TextCaps, lineSpacingPct: ph.LineSpacingPct, bold: ph.TextBold,
		charSpacing: ph.CharSpacingHPt, authoredSize: ph.AuthoredSize, phType: ph.Type,
	}
	if v, ok := titleBudgetCache.Load(key); ok {
		if n, isInt := v.(int); isInt {
			return n
		}
	}
	n := titleBudgetCharsFor(ph, titleBudgetProbes[probe])
	titleBudgetCache.Store(key, n)
	return n
}

// TitleCleanInPlaceholder reports a title the budget counts as inside it: no
// flagged measurement, no wrap the regime had to rescue (a grown box, a smaller
// shared size: TITLE_OVERFLOW as an autofix notice, atlas-multimaster's 0.8in
// strip holds two lines only by shrinking) and no TITLE_TOO_LONG. Budget and
// page-fit checks share it, so the number shown and the page a slide moves to
// cannot drift.
func TitleCleanInPlaceholder(text string, ph *types.PlaceholderInfo) bool {
	return TitleCleanInLayout(text, ph, nil)
}

// TitleCleanInLayout is TitleCleanInPlaceholder for a title standing in layout
// l: a title in a side rail grows down its own column (MeasureTitleInLayout).
// A nil l measures as a plain content title.
func TitleCleanInLayout(text string, ph *types.PlaceholderInfo, l *types.LayoutMetadata) bool {
	m := MeasureTitleInLayout(text, ph, l)
	if !m.OK || m.Flagged() || m.Wrapped {
		return false
	}
	return TitleTooLongFinding("", text, ph.FontFamily, ph.TextCaps, m.RenderedSizeHPt(ph.FontSize), ph.Bounds.Width) == nil
}

// titleBudgetCharsFor is the longest run of words of probe the title checks
// leave clean on ph.
func titleBudgetCharsFor(ph *types.PlaceholderInfo, probe string) int {
	words := strings.Fields(probe)
	clean := func(n int) (string, bool) {
		text := strings.Join(words[:n], " ")
		return text, TitleCleanInPlaceholder(text, ph)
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
