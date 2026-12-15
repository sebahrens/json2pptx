package patterns

import "math"

// KPI cards (overrides.style "cards"): the tiles of a row that is the slide's
// whole exhibit. Each card carries the zone: it is as tall as the content area
// allows (up to a portrait card). The value, its caption and the delta /
// comparator chip under it are one group centred on the card, so the card does
// not float its text over empty slab. The chips share one baseline under the
// tallest caption; a card with no chip centres its own value and caption.
const (
	// kpiCardsAreaFrac is the share of the content area a card takes.
	kpiCardsAreaFrac = 0.90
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
	// topPt is each cell's offset of its value from the card's top.
	topPt []float64
	gapPt []float64
}

// kpiCardsFor lays a card row out over the measured row lay. ok is false when
// the row cannot be drawn as cards (an icon cell, or no room): the row then
// keeps its hugging tiles.
func kpiCardsFor(ctx ExpandContext, cells []KPICell, lay kpiRowLayout) (out kpiCardsLayout, ok bool) {
	h := math.Min(kpiCardsAreaFrac*lay.availPt, kpiCardsAspect*lay.geo.wPt)
	if h <= lay.rowPt {
		return out, false
	}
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
	spare := h - maxContent - 2*insetPt
	if spare < 0 {
		return out, false
	}
	tops := make([]float64, len(cells))
	gaps := make([]float64, len(cells))
	if annotated {
		heads, maxHead := kpiCardsHeads(ctx, cells, lay)
		// A card with a chip: the value, the caption and the chip under it
		// are one group centred on the card, the chips sharing one baseline
		// under the tallest caption (a shorter caption gets the difference
		// as air). A card without one centres its own value and caption, so
		// no card carries its text in the top half over an empty lower one.
		group := 0.0
		for i, c := range cells {
			if c.Sub != "" || c.Comparator != "" {
				group = math.Max(group, maxHead+kpiCardsChipGapPt+contents[i]-heads[i])
			}
		}
		for i, c := range cells {
			if c.Sub != "" || c.Comparator != "" {
				tops[i] = math.Max(insetPt, (h-group)/2)
				gaps[i] = math.Ceil(maxHead - heads[i] + kpiCardsChipGapPt)
				continue
			}
			tops[i] = math.Max(insetPt, (h-heads[i])/2)
		}
	} else {
		// No chip: the value and caption block sits in the card's centre.
		top := math.Min(math.Max(insetPt, (h-maxContent)/2), insetPt+spare)
		for i := range tops {
			tops[i] = top
		}
	}
	return kpiCardsLayout{heightPt: math.Round(h), topPt: tops, gapPt: gaps}, true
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
