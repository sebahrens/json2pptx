package generator

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/tokens"
)

// A layout body drawn with zero insets and spAutoFit (a cover subtitle 0.24in
// tall) takes one 14pt line: the fit uses the declared insets, and the box
// grows with its text instead of the line being refused as unreadable
// (go-slide-creator-29tf7).
func TestGrowingZeroInsetBoxKeepsItsLine(t *testing.T) {
	zero := int64(0)
	sh := wordShape("12 May 2027", 8200000, 219456, "", "")
	sh.TextBody.BodyProperties.LIns, sh.TextBody.BodyProperties.TIns = &zero, &zero
	sh.TextBody.BodyProperties.RIns, sh.TextBody.BodyProperties.BIns = &zero, &zero
	sh.TextBody.BodyProperties.Inner = "<a:spAutoFit/>"
	sh.TextBody.Paragraphs[0].Runs[0].RunProperties.FontSize = "1400"
	replaceSpAutoFitWithNorm(sh)
	var findings []patterns.FitFinding
	applySmartAutofitWithOptions(sh, withFindingsCollector(&findings, "/b"), withReadabilityPolicy(tokens.ViewingModePresentation, tokens.TextRoleBody), withBodyTypography())
	if sz := firstRunHPt(t, sh); sz < 1200 {
		t.Errorf("the line was written at %d hpt", sz)
	}
	if inner := sh.TextBody.BodyProperties.Inner; !strings.Contains(inner, "spAutoFit") || strings.Contains(inner, "normAutofit") {
		t.Errorf("a growing box keeps growing, got bodyPr %q", inner)
	}
	for _, f := range findings {
		if f.Code == patterns.ErrCodeTextBelowReadableMin {
			t.Errorf("one line in a growing box is not unreadable: %s", f.Message)
		}
	}

	// Two lines are not a line: the legacy shrink-to-fit applies.
	two := wordShape("a long subtitle that wraps onto a second line of the narrow box here", 2400000, 219456, "", "")
	two.TextBody.BodyProperties.TIns, two.TextBody.BodyProperties.BIns = &zero, &zero
	two.TextBody.BodyProperties.Inner = "<a:spAutoFit/>"
	replaceSpAutoFitWithNorm(two)
	applySmartAutofitWithOptions(two)
	if strings.Contains(two.TextBody.BodyProperties.Inner, "spAutoFit") {
		t.Error("a wrapping text must not be handed to a growing box")
	}
}

// The preflight predicts the same: the layout's insets and growth are inputs.
func TestPreflightHonoursDeclaredInsetsAndGrowth(t *testing.T) {
	in := TextAutofitPreflightInput{
		Path: "/slides/0/content/1", WidthEMU: 8200000, HeightEMU: 219456, FontSizeHPt: 1400, FontName: "Calibri",
		Paragraphs: []string{"12 May 2027"}, TextRole: tokens.TextRoleBody, ViewingMode: tokens.ViewingModePresentation,
	}
	has := func() bool {
		for _, f := range DetectTextAutofitPreflight(in) {
			if f.Code == patterns.ErrCodeTextBelowReadableMin {
				return true
			}
		}
		return false
	}
	if !has() {
		t.Skip("default insets already hold the line on this font")
	}
	in.InsetsEMU = &[4]int64{0, 0, 0, 0}
	if has() {
		t.Error("zero declared insets hold a 14pt line in 17.3pt")
	}
	in.InsetsEMU, in.GrowsWithText = nil, true
	if has() {
		t.Error("a growing box takes one line")
	}
}
