package slides

import (
	"math"
	"strings"

	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/types"
)

// SlotBox is the measured frame of one placeholder: the text a slide puts in
// it is measured against this box instead of judged by a character estimate.
// A slot derived from a layout's placeholders (implicit bindings) carries one;
// a slot a template's hints declare keeps its max_chars.
type SlotBox struct {
	WidthEMU, HeightEMU int64
	Font                string
	// Pt is the placeholder's own type size; text may shrink to
	// slotShrinkFloor of it, never under slotMinPt.
	Pt float64
	// SingleLine marks a big-figure box (a stat value): the text must stay on
	// one line.
	SingleLine bool
	// ParaGap is the space before each further paragraph, as a fraction of
	// the type size; BulletIndentEMU narrows the measure for a list slot.
	ParaGap         float64
	BulletIndentEMU int64
	// MinFill is the share of the box height the text must reach: a short
	// list in a large frame leaves the page empty, which the drawn rows
	// avoid.
	MinFill float64
	// DensityPt makes the start size follow the generator's body policy for
	// the paragraph count (bodySizeForDensity) instead of Pt.
	DensityPt bool
	// SpaceToFill lets a short list be spaced (paragraph_space) to fill its
	// frame; a column of lead and support lines keeps its own spacing.
	SpaceToFill bool
}

const (
	// slotShrinkFloor is how far under the placeholder's size text may be
	// fitted. Past it the layout's type hierarchy is lost.
	slotShrinkFloor = 0.8
	// figureShrinkFloor is the same for a single-line big-figure box.
	figureShrinkFloor = 0.6
	// slotMinPt is the smallest size the fit accepts for any slot.
	slotMinPt = 12.0
	// slotInsetXEMU / slotInsetYEMU are the default text insets (0.1in, 0.05in).
	slotInsetXEMU, slotInsetYEMU = 91440, 45720
	// slotWidthSlack keeps a margin for glyphs the measurement has no bold for.
	slotWidthSlack = 0.95
	slotLineHeight = 1.2
)

// NewSlotBox returns the box of a placeholder, or false when its frame or type
// size is unknown (the caller then keeps an estimate).
func NewSlotBox(ph types.PlaceholderInfo, singleLine bool) (SlotBox, bool) {
	if ph.Bounds.Width <= 0 || ph.Bounds.Height <= 0 || ph.FontSize <= 0 {
		return SlotBox{}, false
	}
	return SlotBox{WidthEMU: ph.Bounds.Width, HeightEMU: ph.Bounds.Height, Font: ph.FontFamily, Pt: float64(ph.FontSize) / 100, SingleLine: singleLine}, true
}

// Fits reports whether the paragraphs fit the box at a size between the
// placeholder's own and slotShrinkFloor of it (never under slotMinPt), and
// that size. A measurement that cannot run (no font cache) fits: the render's
// own fit pass then decides.
func (b SlotBox) Fits(paragraphs []string) (bool, float64) {
	ok, pt, _ := b.plan(paragraphs)
	return ok, pt
}

const (
	// listTargetFill is the share of a list frame the paragraph spacing aims
	// for when the text at its size fills less (go-slide-creator-l5o31).
	listTargetFill = 0.7
	// listMaxSpace caps the space before a paragraph, as a share of the type
	// size: a designer's loose list, not a list drifting apart.
	listMaxSpace = 1.0
)

// plan is Fits with the space before each further paragraph that brings a
// short list up to listTargetFill of its frame (0 when the list fills it, or
// the box is no list).
func (b SlotBox) plan(paragraphs []string) (ok bool, ptSize, spacePt float64) {
	width := int64(float64(b.WidthEMU-2*slotInsetXEMU-b.BulletIndentEMU) * slotWidthSlack)
	height := float64(b.HeightEMU-2*slotInsetYEMU) / types.EMUPerPoint
	if width <= 0 {
		return false, 0, 0
	}
	start := b.Pt
	raiseFrom := 0.0
	n := 0
	for _, p := range paragraphs {
		if strings.TrimSpace(p) != "" {
			n++
		}
	}
	if b.DensityPt {
		start = bodySizeForDensity(b.Pt, n)
		// A template that sets body copy above the density range keeps its own
		// size where the text fits at it; the bound slide then carries that size as
		// the item font_size (ListPlan), because the generator's own body
		// policy would set it back to the density range.
		raiseFrom = b.Pt
	}
	// used is the height the paragraphs stack to at pt with the given gap
	// between them, and whether the measurement could not run.
	used := func(pt, gap float64) (h float64, unmeasured bool) {
		lines := 0
		for _, p := range paragraphs {
			p = strings.TrimSpace(p)
			if p == "" {
				continue
			}
			m, err := textfit.MeasureRun(p, b.Font, pt, width, 0)
			if err != nil {
				return 0, true
			}
			if b.SingleLine && m.Lines > 1 {
				return height + 1, false
			}
			lines += m.Lines
		}
		return float64(lines)*pt*slotLineHeight + float64(max(n-1, 0))*gap, false
	}
	// finish judges the fill at pt and, for a short list, finds the spacing
	// that lifts it toward listTargetFill.
	finish := func(pt, h float64) (bool, float64, float64) {
		gap := pt * b.ParaGap
		if b.SpaceToFill && b.MinFill > 0 && n > 1 && h < listTargetFill*height {
			gap = min(gap+(listTargetFill*height-h)/float64(n-1), pt*listMaxSpace)
			if gap > pt*b.ParaGap+0.5 {
				gap = math.Round(gap)
				h2, _ := used(pt, gap)
				return h2 >= b.MinFill*height, pt, gap
			}
		}
		return h >= b.MinFill*height, pt, 0
	}
	for pt := raiseFrom; pt > start+0.01; pt-- {
		h, unmeasured := used(pt, pt*b.ParaGap)
		if unmeasured {
			return true, pt, 0
		}
		if h <= height {
			return finish(pt, h)
		}
	}
	shrink := slotShrinkFloor
	if b.SingleLine {
		// A big figure in a narrow column is set smaller by the render's own fit
		// (go-slide-creator-fdjlj): it stays a headline figure down to this share.
		shrink = figureShrinkFloor
	}
	floor := max(start*shrink, slotMinPt)
	if floor > start {
		floor = start
	}
	for pt := start; pt >= floor-0.01; pt-- {
		h, unmeasured := used(pt, pt*b.ParaGap)
		if unmeasured {
			return true, pt, 0
		}
		if h <= height {
			return finish(pt, h)
		}
	}
	return false, 0, 0
}

// FitsTable reports whether a table of the given cells fits the box at the
// slotMinPt body size: every cell is measured at that size in a column of
// equal share, and the rows (header first) must stack within the box height.
func (b SlotBox) FitsTable(rows [][]string) bool {
	if len(rows) == 0 || len(rows[0]) == 0 {
		return false
	}
	cols := len(rows[0])
	colW := int64(float64(b.WidthEMU)/float64(cols)-2*slotInsetXEMU) * 9 / 10
	if colW <= 0 {
		return false
	}
	total := 0.0
	for _, row := range rows {
		lines := 1
		for _, cell := range row {
			if m, err := textfit.MeasureRun(strings.TrimSpace(cell), b.Font, slotMinPt, colW, 0); err == nil && m.Lines > lines {
				lines = m.Lines
			}
		}
		total += float64(lines)*slotMinPt*slotLineHeight + 2*slotInsetYEMU/types.EMUPerPoint
	}
	return total <= float64(b.HeightEMU)/types.EMUPerPoint
}

// bodySizeForDensity mirrors generator.BodySizeForDensity: the size the
// generator sets body text in for n visible paragraphs. A template size inside
// the density's range is kept, any other becomes the range's target.
func bodySizeForDensity(templatePt float64, n int) float64 {
	target, lo, hi := 18.0, 16.0, 20.0
	switch {
	case n >= 10:
		target, lo, hi = 14, 12, 16
	case n >= 7:
		target, lo, hi = 16, 14, 18
	}
	if templatePt >= lo && templatePt <= hi {
		return templatePt
	}
	return target
}

// ListPlan is the type size and paragraph spacing a list slot's text is set
// in, when they differ from what the generator would choose (0 = no change).
// A template body size above the density range is kept where the text fits at
// it (go-slide-creator-xrsxv): the generator sets body text in the density
// range whatever the template says, so the bound slide names the size itself.
// A list that fills under listTargetFill of its frame is spaced to fill it
// (go-slide-creator-l5o31).
func (b SlotBox) ListPlan(paragraphs []string) (raisePt, spacePt float64) {
	if !b.DensityPt {
		return 0, 0
	}
	n := 0
	for _, p := range paragraphs {
		if strings.TrimSpace(p) != "" {
			n++
		}
	}
	fits, pt, space := b.plan(paragraphs)
	if !fits {
		return 0, 0
	}
	if pt > bodySizeForDensity(b.Pt, n)+0.01 {
		raisePt = pt
	}
	return raisePt, space
}
