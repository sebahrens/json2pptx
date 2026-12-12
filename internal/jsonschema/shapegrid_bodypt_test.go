package jsonschema

import "testing"

// The template body size reaches every nested grid that has none of its own,
// so a half-width pane grows to the template's ceiling
// (go-slide-creator-jbugk).
func TestStampBodyPtReachesNestedGrids(t *testing.T) {
	inner := &ShapeGridInput{}
	own := &ShapeGridInput{BodyPt: 14}
	outer := &ShapeGridInput{Rows: []GridRowInput{{Cells: []*GridCellInput{{Grid: inner}, nil, {Grid: own}}}}}
	outer.StampBodyPt(20)
	if outer.BodyPt != 20 || inner.BodyPt != 20 {
		t.Errorf("outer/inner body = %g/%g, want 20/20", outer.BodyPt, inner.BodyPt)
	}
	if own.BodyPt != 14 {
		t.Errorf("a nested grid with its own body size keeps it: %g", own.BodyPt)
	}
	outer.StampBodyPt(0)
	var none *ShapeGridInput
	none.StampBodyPt(20) // nil-safe
}
