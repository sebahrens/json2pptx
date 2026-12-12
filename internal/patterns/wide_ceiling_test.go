package patterns

import "testing"

// go-slide-creator-jbugk: the growth ceiling follows the slide's own width. A
// content area of 10.5in or more (a 13.33in slide) lets comfortable growth take
// the 18pt body step; a narrower one (a 10in slide) keeps 14pt. Compact never
// grows.
func TestGrowthCeilingFollowsContentWidth(t *testing.T) {
	wide, narrow := themeCtx(), themeCtx()
	wide.LayoutBounds = LayoutBounds{Width: 10500000, Height: 4700000}
	narrow.LayoutBounds = LayoutBounds{Width: 7500000, Height: 4700000}
	if got := wide.bodyCeilingPt(); got != scaleLeadPt {
		t.Errorf("wide comfortable body ceiling = %v, want %v", got, scaleLeadPt)
	}
	if got := narrow.bodyCeilingPt(); got != scaleSubheadPt {
		t.Errorf("narrow comfortable body ceiling = %v, want %v", got, scaleSubheadPt)
	}
	if steps := narrow.growSteps(); len(steps) != 1 || steps[0].body != scaleSubheadPt {
		t.Errorf("narrow comfortable steps = %v, want one 18/14 step", steps)
	}
	wide.TypeScale = typeScaleCompact
	if wide.growsType() || wide.bodyCeilingPt() != scaleBodyPt {
		t.Errorf("compact must not grow on a wide slide")
	}
}
