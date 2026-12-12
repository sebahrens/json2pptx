package patterns

import "testing"

// go-slide-creator-yuw4b: a chevron strip whose steps carry descriptions takes
// the lead step for its labels, the next one down for the descriptions and a
// taller chevron row, under the deck's type scale; compact keeps the defaults.
func TestChevronStripWithDescriptionsGrowsUnlessCompact(t *testing.T) {
	p, _ := Default().Get("numbered-step-strip")
	v := validNumberedStepStripValues("chevron", 3)
	for i := range v.Steps {
		v.Steps[i].Label = []string{"Intake", "Review", "Decision"}[i]
		v.Steps[i].Body = "The business unit logs the request with a sponsor and a one-page case."
	}
	expand := func(mode string) (label, desc, chevronPt float64) {
		ctx := fillCtx(4300000)
		ctx.TypeScale = mode
		grid := mustExpand(t, p, ctx, v, nil)
		label = cellText(t, grid.Rows[0].Cells[0].Shape.Text).Paragraphs[1].Size
		desc = cellText(t, grid.Rows[1].Cells[0].Shape.Text).Paragraphs[0].Size
		_, areaH := sizingAreaPt(ctx)
		return label, desc, grid.Rows[0].Height / 100 * grid.Bounds.Height / 100 * areaH
	}
	cl, cd, cH := expand("compact")
	gl, gd, gH := expand("comfortable")
	if cl >= scaleLeadPt || cd != chevronDescDefaultSize {
		t.Errorf("compact label/description = %v/%vpt, want the defaults", cl, cd)
	}
	if gl < gd+4 || gd < scaleSubheadPt {
		t.Errorf("comfortable label/description = %v/%vpt, want a label 4pt above a description of at least %v on a wide slide", gl, gd, scaleSubheadPt)
	}
	if gH <= cH {
		t.Errorf("grown chevron row %.0fpt is not taller than the compact %.0fpt", gH, cH)
	}
}
