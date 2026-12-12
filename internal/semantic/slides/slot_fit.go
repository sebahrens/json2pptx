package slides

import (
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
}

const (
	// slotShrinkFloor is how far under the placeholder's size text may be
	// fitted. Past it the layout's type hierarchy is lost.
	slotShrinkFloor = 0.8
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
	width := int64(float64(b.WidthEMU-2*slotInsetXEMU-b.BulletIndentEMU) * slotWidthSlack)
	height := float64(b.HeightEMU-2*slotInsetYEMU) / types.EMUPerPoint
	if width <= 0 {
		return false, 0
	}
	start := b.Pt
	raiseFrom := 0.0
	if b.DensityPt {
		n := 0
		for _, p := range paragraphs {
			if strings.TrimSpace(p) != "" {
				n++
			}
		}
		start = bodySizeForDensity(b.Pt, n)
		// A template that sets body copy above the density range keeps its own
		// size where the text fits at it; the bound slide then carries that size as
		// the item font_size (RaisedBodyPt), because the generator's own body
		// policy would set it back to the density range.
		raiseFrom = b.Pt
	}
	// measure reports whether the paragraphs stack within the box at pt, and
	// whether the measurement could not run.
	measure := func(pt float64) (ok, unmeasured bool) {
		lines, paras := 0, 0
		for _, p := range paragraphs {
			p = strings.TrimSpace(p)
			if p == "" {
				continue
			}
			m, err := textfit.MeasureRun(p, b.Font, pt, width, 0)
			if err != nil {
				return true, true
			}
			if b.SingleLine && m.Lines > 1 {
				return false, false
			}
			lines += m.Lines
			paras++
		}
		used := float64(lines)*pt*slotLineHeight + float64(max(paras-1, 0))*pt*b.ParaGap
		return used <= height, false
	}
	fill := func(pt float64) float64 {
		lines, paras := 0, 0
		for _, p := range paragraphs {
			p = strings.TrimSpace(p)
			if p == "" {
				continue
			}
			if m, err := textfit.MeasureRun(p, b.Font, pt, width, 0); err == nil {
				lines += m.Lines
			}
			paras++
		}
		return float64(lines)*pt*slotLineHeight + float64(max(paras-1, 0))*pt*b.ParaGap
	}
	for pt := raiseFrom; pt > start+0.01; pt-- {
		if ok, unmeasured := measure(pt); unmeasured {
			return true, pt
		} else if ok {
			return fill(pt) >= b.MinFill*height, pt
		}
	}
	floor := max(start*slotShrinkFloor, slotMinPt)
	if floor > start {
		floor = start
	}
	for pt := start; pt >= floor-0.01; pt-- {
		ok, unmeasured := measure(pt)
		if unmeasured {
			return true, pt
		}
		if ok {
			return fill(pt) >= b.MinFill*height, pt
		}
	}
	return false, 0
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

// RaisedBodyPt is the size a list slot's text is set in when the template's own
// body size is above the density range and the text fits at it
// (go-slide-creator-xrsxv), else 0: the generator sets body text in the
// density range whatever the template says, so the bound slide names the size
// itself and the list fills the frame the layout gives it.
func (b SlotBox) RaisedBodyPt(paragraphs []string) float64 {
	if !b.DensityPt {
		return 0
	}
	n := 0
	for _, p := range paragraphs {
		if strings.TrimSpace(p) != "" {
			n++
		}
	}
	fits, pt := b.Fits(paragraphs)
	if !fits || pt <= bodySizeForDensity(b.Pt, n)+0.01 {
		return 0
	}
	return pt
}
