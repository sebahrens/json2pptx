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
	width := int64(float64(b.WidthEMU-2*slotInsetXEMU) * slotWidthSlack)
	height := float64(b.HeightEMU-2*slotInsetYEMU) / types.EMUPerPoint
	if width <= 0 {
		return false, 0
	}
	floor := max(b.Pt*slotShrinkFloor, slotMinPt)
	if floor > b.Pt {
		floor = b.Pt
	}
	for pt := b.Pt; pt >= floor-0.01; pt-- {
		lines := 0
		ok := true
		for _, p := range paragraphs {
			p = strings.TrimSpace(p)
			if p == "" {
				continue
			}
			m, err := textfit.MeasureRun(p, b.Font, pt, width, 0)
			if err != nil {
				return true, pt
			}
			if b.SingleLine && m.Lines > 1 {
				ok = false
				break
			}
			lines += m.Lines
		}
		if ok && float64(lines)*pt*slotLineHeight <= height {
			return true, pt
		}
	}
	return false, 0
}
