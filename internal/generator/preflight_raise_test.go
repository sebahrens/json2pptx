package generator

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/tokens"
)

// A density raise never leaves text smaller than the template's own size
// (ms-quotable-14 slideLayout10 caption: 12pt in a 38.9pt box, raised to 18pt
// and predicted shrunk to 10.8pt under the legacy insets and a first-paragraph
// space-before the renderer does not apply).
func TestPreflightRaiseNeverEndsBelowTemplateSize(t *testing.T) {
	in := TextAutofitPreflightInput{
		Path: "/slides/0/content/2", Paragraphs: []string{"Bays 1 to 120 handle overnight servicing; the wheel lathe runs 24 hours."},
		WidthEMU: 10561418, HeightEMU: 493712, FontSizeHPt: 1200, FontName: "Arial", NormalizeBody: true,
		ViewingMode: tokens.ParseViewingMode(""), TextRole: tokens.TextRoleBody, ExtraSpacingPt: 12,
	}
	for _, f := range DetectTextAutofitPreflight(in) {
		if f.Code == patterns.ErrCodeTextBelowReadableMin {
			t.Errorf("one line that holds at the raised size drew %s: %s", f.Code, f.Message)
		}
	}
	// Text that does not hold when raised keeps the template's 12pt: no
	// finding that it renders under 12pt.
	in.Paragraphs = []string{"Bays 1 to 120 handle overnight servicing; the wheel lathe runs 24 hours and the new bays take the night fleet."}
	in.WidthEMU = 4200000
	in.HeightEMU = 900000
	for _, f := range DetectTextAutofitPreflight(in) {
		if f.Code == patterns.ErrCodeTextBelowReadableMin {
			t.Errorf("raise that does not hold must fall back to the template size, got %s: %s", f.Code, f.Message)
		}
	}
}
