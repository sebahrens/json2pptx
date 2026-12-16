package patterns

import "testing"

// A date is a figure label ("Dec 2026", "Q3 2027"): the layout gives its column
// the width the label needs, taken from the action column, or steps the type
// down, so the label never breaks across two lines.
func TestNextStepsDateColumnKeepsFigureLabelsOnOneLine(t *testing.T) {
	for _, tc := range []struct {
		name         string
		areaW, areaH float64
		dates        []string
	}{
		{"half-width zone", 330, 300, []string{"Dec 2026", "Jun 2027", "Q3 2027"}},
		{"narrow zone", 300, 320, []string{"Dec 2026", "Q3 2027"}},
		{"range label", 520, 300, []string{"Q1-Q2 2027", "Q1 2027"}},
		// A date too long to be a figure wraps at its spaces; it must not stop
		// the short figures beside it from getting the width they need.
		{"long date beside figures", 330, 300, []string{"Q1 2027", "Q3 2027 to Q2 2028"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := areaCtx(tc.areaW, tc.areaH)
			vals := &NextStepsValues{}
			for _, d := range tc.dates {
				vals.Actions = append(vals.Actions, NextStepsAction{Action: "Complete the access recertification", Owner: "IAM lead", Date: d})
			}
			lay := layoutNextSteps(ctx, vals, &NextStepsOverrides{})
			if lay.dateCol < 0 {
				t.Fatal("no date column")
			}
			for _, d := range figureLabels(tc.dates) {
				if !labelHoldsLine(ctx.themeFonts(), nextStepsDateCell(d, lay.metaSize, 0).Shape.Text, tc.areaW*lay.cols[lay.dateCol]/100) {
					t.Errorf("date %q breaks in its %.1f%% column at %.0fpt (area %.0fpt wide)", d, lay.cols[lay.dateCol], lay.metaSize, tc.areaW)
				}
			}
		})
	}
}
