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

// WithBodyPt stamps a copy: the source grid and its nested grids keep what
// they were parsed with (generation must leave its input untouched).
func TestWithBodyPtLeavesTheSourceUntouched(t *testing.T) {
	inner := &ShapeGridInput{}
	outer := &ShapeGridInput{Rows: []GridRowInput{{Cells: []*GridCellInput{{Grid: inner}, nil}}}}
	got := outer.WithBodyPt(20)
	if outer.BodyPt != 0 || inner.BodyPt != 0 {
		t.Fatalf("source stamped: %g/%g", outer.BodyPt, inner.BodyPt)
	}
	if got.BodyPt != 20 || got.Rows[0].Cells[0].Grid.BodyPt != 20 {
		t.Errorf("copy not stamped")
	}
	if again := got.WithBodyPt(20); again != got {
		t.Error("an already stamped grid comes back as itself")
	}
	var none *ShapeGridInput
	if none.WithBodyPt(20) != nil || outer.WithBodyPt(0) != outer {
		t.Error("nil and pt<=0 return the receiver")
	}
}
