package patterns

import "math"

// KPI cards (overrides.style "cards"): the tiles of a row that is the slide's
// whole exhibit. The row is a compact band, centred on the zone: a number and
// its caption do not fill a full-height tile, and a slab of empty fill reads as
// a missing chart (go-slide-creator-toq3k). The value, its caption and the delta /
// comparator chip under it are one group centred on the card, so the card does
// not float its text over empty slab. The chips share one baseline under the
// tallest caption; a card with no chip centres its own value and caption.
const (
	// kpiCardsAreaFrac is the share of the content area a card takes: above
	// EXHIBIT_FLOATING's 46% of the frame, so the centred band stays the
	// slide's exhibit.
	kpiCardsAreaFrac = 0.60
	// kpiCardsMaxFrac is the most a card grows to hold a long caption.
	kpiCardsMaxFrac = 0.90
	// kpiCardsAspect is the tallest a card is, as a multiple of its width: a
	// 4:5 portrait card reads as a card, a taller one as a slab.
	kpiCardsAspect = 1.25
	// kpiCardsChipGapPt is the air between the caption and the comparator
	// chip under it.
	kpiCardsChipGapPt = 8.0
)

// kpiCardsLayout is the geometry of a card row: the card height and, per cell,
// the value's offset from the top and the air that holds its chip under the
// tallest caption of the row.
type kpiCardsLayout struct {
	heightPt float64
	// needPt is the height the tallest cell's text, its chip under the row's
	// tallest caption, needs inside the uniform margins.
	needPt float64
	// topPt is each cell's offset of its value from the card's top.
	topPt []float64
	gapPt []float64
}

const (
	// kpiTwoRowCount is the KPI count that may stand as two rows of three.
	kpiTwoRowCount = 6
	// kpiTwoRowGrowth is how much larger the values of two rows must be than
	// one row's before the cards bend.
	kpiTwoRowGrowth = 1.3
)

// kpiTwoRows is the layout of six cards as two rows of three, taken where that
// sets clearly larger values than one row does: six narrow columns leave small
// figures in a band across an empty page.
func kpiTwoRows(ctx ExpandContext, cells []KPICell, ovr *KPIOverrides, one kpiRowLayout, gapPt float64) (kpiRowLayout, bool) {
	if ovr.Style != kpiStyleCards || len(cells) != kpiTwoRowCount {
		return one, false
	}
	// The sizes set for one row are its own: two rows walk the type ladder,
	// down to the step whose cards hold their text with its chips.
	for _, st := range kpiNupSteps {
		two := measureKPIRow(ctx, cells, gapPt, st[0], st[1], false, kpiTwoRowCount/2)
		if two.valueSize < one.valueSize*kpiTwoRowGrowth {
			break
		}
		if cards, ok := kpiCardsFor(ctx, cells, two); ok && two.fits && cards.needPt <= cards.heightPt {
			return two, true
		}
	}
	return one, false
}

// kpiCardsFor lays a card row out over the measured row lay. ok is false when
// the row cannot be drawn as cards (an icon cell, or no room): the row then
// keeps its hugging tiles.
func kpiCardsFor(ctx ExpandContext, cells []KPICell, lay kpiRowLayout) (out kpiCardsLayout, ok bool) {
	insetPt := defaultShapeInsetTBPt
	width := lay.geo.wPt
	contents := make([]float64, len(cells))
	maxContent, annotated := 0.0, false
	for i, c := range cells {
		if c.Icon != nil && !c.Icon.IsEmpty() {
			return out, false
		}
		need := writtenFitHeightPt(ctx.themeFonts(), kpiCardText(lay.texts[i]).cardJSON(insetPt, 0), width, 0)
		contents[i] = need - 2*insetPt
		maxContent = math.Max(maxContent, contents[i])
		annotated = annotated || c.Sub != "" || c.Comparator != ""
	}
	h := math.Max(kpiCardsAreaFrac*lay.availPt, maxContent+4*insetPt)
	h = math.Min(h, math.Min(kpiCardsMaxFrac*lay.availPt, kpiCardsAspect*lay.geo.wPt))
	if h <= lay.rowPt {
		return out, false
	}
	spare := h - maxContent - 2*insetPt
	if spare < 0 {
		return out, false
	}
	tops := make([]float64, len(cells))
	gaps := make([]float64, len(cells))
	tallest := maxContent
	if annotated {
		heads, maxHead := kpiCardsHeads(ctx, cells, lay)
		// The values share one top. A card with a chip is value, caption and
		// the chip under the tallest caption (a shorter caption gets the
		// difference as air); a bare card is its value and caption alone.
		// The top balances the card with the most text against the one with
		// the least: each is off centre by half their difference, no card by
		// more.
		lo, hi := math.Inf(1), 0.0
		for i, c := range cells {
			own := heads[i]
			if c.Sub != "" || c.Comparator != "" {
				gaps[i] = math.Ceil(maxHead - heads[i] + kpiCardsChipGapPt)
				own = contents[i] + gaps[i]
			}
			lo, hi = math.Min(lo, own), math.Max(hi, own)
		}
		tallest = math.Max(tallest, hi)
		top := math.Max(insetPt, math.Min((h-(lo+hi)/2)/2, h-insetPt-hi))
		for i := range tops {
			tops[i] = top
		}
	} else {
		// No chip: the value and caption block sits in the card's centre.
		top := math.Min(math.Max(insetPt, (h-maxContent)/2), insetPt+spare)
		for i := range tops {
			tops[i] = top
		}
	}
	return kpiCardsLayout{heightPt: math.Round(h), needPt: tallest + 2*insetPt + kpiRowSlackPt, topPt: tops, gapPt: gaps}, true
}

// kpiCardsHeads is, per cell, the height of its value and caption block with
// the delta / comparator line left out, and the tallest of them.
func kpiCardsHeads(ctx ExpandContext, cells []KPICell, lay kpiRowLayout) (heads []float64, most float64) {
	insetPt, width := defaultShapeInsetTBPt, lay.geo.wPt
	heads = make([]float64, len(cells))
	for i := range cells {
		t := kpiCardText(lay.texts[i])
		t.sub, t.comparator = "", ""
		heads[i] = writtenFitHeightPt(ctx.themeFonts(), t.cardJSON(insetPt, 0), width, 0) - 2*insetPt
		most = math.Max(most, heads[i])
	}
	return heads, most
}

// kpiCardText is cell text t as a card writes it: its context line is anchored
// by space, not by blank lines.
func kpiCardText(t kpiText) kpiText {
	t.padLines = 0
	t.reserveDelta, t.reserveComparator = false, false
	return t
}
