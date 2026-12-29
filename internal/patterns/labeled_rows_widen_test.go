package patterns

import (
	"strings"
	"testing"
)

// Rows whose height comes from labels wrapping in the narrow column widen the
// column instead of reporting BODY_TOO_LONG; bodies that cannot fit at any
// column width are still reported (go-slide-creator-j9px6).
func TestLabeledRowsWidensLabelColumnBeforeReportingOverflow(t *testing.T) {
	ctx := ExpandContext{LayoutBounds: LayoutBounds{Width: 8418576, Height: 4663440}, SlideWidth: 12192000, SlideHeight: 6858000}
	ctx.Theme.BodyFont = "Poppins"
	body := "The annual privileged-access recertification was not performed for 3 of the 9 in-scope applications (claims, policy admin, general ledger). 41 privileged accounts went unreviewed in FY26."
	vals := &LabeledRowsValues{Rows: []LabeledRow{
		{Label: "WHAT WE FOUND", Sublabel: "access management", Body: body},
		{Label: "WHY IT MATTERS", Sublabel: "financial reporting risk", Body: body},
		{Label: "ACTION", Sublabel: "agreed by management", Body: body},
		{Label: "OWNER AND DATE", Sublabel: "severity: high", Body: body},
	}}
	lay := layoutLabeledRows(ctx, vals, &LabeledRowsOverrides{})
	if lay.natural() > lay.areaH || lay.cols[0] <= labeledRowsDefaultLabelPct {
		t.Fatalf("label column %.0f%%, need %.0fpt of %.0fpt: want a wider column that fits", lay.cols[0], lay.natural(), lay.areaH)
	}
	for _, w := range (&labeledRows{}).PostExpandWarnings(ctx, vals, nil) {
		if strings.HasPrefix(w, ErrCodeBodyTooLong) {
			t.Errorf("unexpected finding: %s", w)
		}
	}

	long := strings.Repeat("Unreviewed privileged accounts can change financial data. ", 5)
	for i := range vals.Rows {
		vals.Rows[i].Body = long
	}
	warnings := (&labeledRows{}).PostExpandWarnings(ctx, vals, nil)
	if len(warnings) == 0 || !strings.HasPrefix(warnings[len(warnings)-1], ErrCodeBodyTooLong) {
		t.Errorf("overflowing bodies raised no %s: %v", ErrCodeBodyTooLong, warnings)
	}
}
