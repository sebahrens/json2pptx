package patterns

import "math"

// KPI cards (overrides.style "cards"): the tiles of a row that is the slide's
// whole exhibit. Each card carries the zone: it is as tall as the content area
// allows (up to a portrait card), the value sits in the upper third, the
// caption under it, and a delta / comparator line is anchored to the card's
// foot. Peers share one top inset, so the values keep one baseline; the
// context lines share the foot.
const (
	// kpiCardsAreaFrac is the share of the content area a card takes.
	kpiCardsAreaFrac = 0.90
	// kpiCardsAspect is the tallest a card is, as a multiple of its width: a
	// 4:5 portrait card reads as a card, a taller one as a slab.
	kpiCardsAspect = 1.25
	// kpiCardsTopFrac is where the value starts in a card that has a context
	// line to anchor at the foot, as a share of the card's height.
	kpiCardsTopFrac = 0.16
	// kpiCardsTopMaxPt caps that offset.
	kpiCardsTopMaxPt = 48.0
	// kpiCardsFootSafetyPt is the air kept under the last line so the stored
	// text never overflows by rounding.
	kpiCardsFootSafetyPt = 6.0
)

// kpiCardsLayout is the geometry of a card row: the card height and, per cell,
// the value's offset from the top and the air that pushes its context line to
// the foot.
type kpiCardsLayout struct {
	heightPt float64
	topPt    float64
	gapPt    []float64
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
	top := insetPt
	if annotated {
		top = clampPt(kpiCardsTopFrac*h, insetPt, kpiCardsTopMaxPt)
	} else {
		top = math.Max(insetPt, 0.42*(h-maxContent))
	}
	top = math.Min(top, insetPt+spare)
	out = kpiCardsLayout{heightPt: math.Round(h), topPt: top, gapPt: make([]float64, len(cells))}
	for i, c := range cells {
		if c.Sub == "" && c.Comparator == "" {
			continue
		}
		out.gapPt[i] = math.Max(0, math.Floor(h-top-insetPt-contents[i]-kpiCardsFootSafetyPt))
	}
	return out, true
}

// kpiCardText is cell text t as a card writes it: its context line is anchored
// by space, not by blank lines.
func kpiCardText(t kpiText) kpiText {
	t.padLines = 0
	t.reserveDelta, t.reserveComparator = false, false
	return t
}
