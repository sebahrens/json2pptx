package patterns

import (
	"testing"
)

// go-slide-creator-c5bqa: beside decision cards the action table is half a
// slide wide, and "03" broke onto two lines in atlas-multimaster's serif
// heading face. The index column holds every index on one line with the
// renderer's face slack and its share of the gutters to spare.
func TestNextSteps_IndexColumnHoldsTwoDigits(t *testing.T) {
	ctx := ExpandContext{SlideWidth: 12192000, SlideHeight: 6858000}
	ctx.Theme.TitleFont, ctx.Theme.BodyFont = "Lora", "Arial"
	for _, areaW := range []float64{450, 860} {
		for _, size := range []float64{scaleSubheadPt, scaleLeadPt, scaleDisplayPt} {
			pct := nextStepsNumberColPct(ctx, areaW, size, 6, size, 0)
			if inner := areaW*pct/100 - 2*defaultShapeInsetLRPt; inner < size*1.4 {
				t.Errorf("area %.0fpt, %.0fpt numerals: index column %.0f%% leaves %.1fpt of text", areaW, size, pct, inner)
			}
			for i := 0; i < 6; i++ {
				text := nextStepsNumberCell(i, size, "dk1", 0).Shape.Text
				if !labelHoldsLine(ctx.themeFonts(), text, areaW*pct/100-2*SubGridInsetPt) {
					t.Errorf("area %.0fpt, %.0fpt: index %d wraps in a %.0f%% column", areaW, size, i+1, pct)
				}
			}
		}
	}
}
