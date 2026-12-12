package patterns

import (
	"strings"
	"testing"
)

// go-slide-creator-fqzaz: six stacked rows keep the detail on one line beside
// the label, so a one-line description is not refused as "no readable body",
// and one past that line is reported with the length that fits.
func TestNumberedStepStrip_SixStackedRowsHoldOneLineOfDetail(t *testing.T) {
	p, _ := Default().Get("numbered-step-strip")
	warner := p.(PostExpandWarner)

	v := validNumberedStepStripValues("stacked-box", 6)
	for i := range v.Steps {
		v.Steps[i].Body = "Agree the control population with the committee"
	}
	for _, w := range warner.PostExpandWarnings(ExpandContext{}, v, nil) {
		t.Errorf("six one-line details were refused: %s", w)
	}

	v.Steps[2].Body = strings.Repeat("a long detail ", 12)
	warnings := warner.PostExpandWarnings(ExpandContext{}, v, nil)
	if len(warnings) != 1 || !strings.Contains(warnings[0], "steps[2].body") || !strings.Contains(warnings[0], "about 100") {
		t.Errorf("want one warning naming steps[2] and the 100-character line, got %v", warnings)
	}
}

// go-slide-creator-9qd5b: a cell that opens with a tick or a cross (a pro or a
// con the author sorted) is not marked a second time by markers: tick-cross.
func TestComparisonMarkersKeepAMarkTheAuthorSorted(t *testing.T) {
	values := &Comparison2colValues{Rows: []Comparison2colRow{
		{Left: "✓ Control", Right: "✗ Lock-in"},
		{Left: "Plain", Right: "Plain too"},
	}}
	got := comparisonWithMarkers(values, &Comparison2colOverrides{Markers: "tick-cross"})
	if got.Rows[0].Left != "✓ Control" || got.Rows[0].Right != "✗ Lock-in" {
		t.Errorf("sorted marks were doubled or flipped: %+v", got.Rows[0])
	}
	if got.Rows[1].Left != "✓ Plain" || got.Rows[1].Right != "✗ Plain too" {
		t.Errorf("plain items keep the column marks: %+v", got.Rows[1])
	}
}
