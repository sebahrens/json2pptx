package patterns

import "testing"

// go-slide-creator-7fn58: four columns of two or three bullets take the
// lead-heading step over 18pt bullets instead of stopping at 20 / 16pt with a
// third of the content area empty. The 24pt headings sit within the renderer's
// face slack of the column width for some titles; their row is measured at
// that slack, so the step is no longer passed over as unstable.
func TestStylishPanelsFourColumnsTakeTheLeadBodyStep(t *testing.T) {
	v := &StylishPanelsValues{
		{Title: "What we found", Body: []string{"Privileged access not recertified for 3 of 9 applications", "3 of 14 access controls had exceptions"}},
		{Title: "Why it matters", Body: []string{"Unreviewed privileged access can go unnoticed", "Misuse or error could affect reported figures"}},
		{Title: "Action", Body: []string{"Run a full recertification across all 9 applications", "Remove privileged access no longer needed", "Deploy access tooling in Q1 to Q2 2027"}},
		{Title: "Owner and date", Body: []string{"Owner: Head of Identity and Access", "Due: 31 Dec 2026", "Status: accepted by management"}},
	}
	ctx := areaCtx(899, 360)
	steps := stylishPanelsSteps(ctx, len(*v), &StylishPanelsOverrides{})
	if !ctx.growsType() {
		t.Skip("the plain test context does not grow type")
	}
	want := stylishStep{sparseHeadPt, scaleLeadPt}
	fit := stylishPanelsFit(ctx, *v, &StylishPanelsOverrides{})
	if !fit.fits || fit.headerSize != want.header || fit.bodySize != want.body {
		t.Errorf("fit = %vpt headings over %vpt bullets (fits %v, total %.0f of %.0fpt), want %vpt over %vpt; steps %v",
			fit.headerSize, fit.bodySize, fit.fits, fit.totalPt, fit.areaHPt, want.header, want.body, steps)
	}
}
