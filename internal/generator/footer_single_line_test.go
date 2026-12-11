package generator

import (
	"testing"
)

// masterFooterPositions mirrors the bundled mktemplate masters: dt (3in) at the
// left, ftr (4.5in) in the middle, sldNum (3in) at the right.
func masterFooterPositions() map[string]*transformXML {
	return map[string]*transformXML{
		"type:dt":     {Offset: offsetXML{X: 838200, Y: 6356350}, Extent: extentXML{CX: 2743200, CY: 365125}},
		"type:ftr":    {Offset: offsetXML{X: 4038600, Y: 6356350}, Extent: extentXML{CX: 4114800, CY: 365125}},
		"type:sldNum": {Offset: offsetXML{X: 8610600, Y: 6356350}, Extent: extentXML{CX: 2743200, CY: 365125}},
	}
}

// TestLeftFooterBoxSpansFooterPlaceholder verifies the left footer text box
// starts at the dt placeholder and extends across the ftr placeholder width
// (go-slide-creator-55i1) without reaching the slide-number box.
func TestLeftFooterBoxSpansFooterPlaceholder(t *testing.T) {
	pos := masterFooterPositions()
	box := leftFooterBox(pos)
	if box == nil {
		t.Fatal("expected a left footer box")
	}
	if box.Offset.X != 838200 {
		t.Errorf("box x = %d, want dt x 838200", box.Offset.X)
	}
	if got, want := box.Offset.X+box.Extent.CX, int64(4038600+4114800); got != want {
		t.Errorf("box right = %d, want ftr right %d", got, want)
	}
	if box.Offset.X+box.Extent.CX > pos["type:sldNum"].Offset.X {
		t.Error("left footer box overlaps the slide number")
	}
	if pos["type:dt"].Extent.CX != 2743200 {
		t.Error("leftFooterBox must not mutate the shared position map")
	}

	// An ftr running under the slide number is capped short of it.
	pos["type:ftr"].Extent.CX = 9000000
	if box := leftFooterBox(pos); box.Offset.X+box.Extent.CX != 8610600-footerBoxGap {
		t.Errorf("box right = %d, want capped at sldNum-gap %d", box.Offset.X+box.Extent.CX, 8610600-footerBoxGap)
	}

	// No dt position → no left footer.
	delete(pos, "type:dt")
	if leftFooterBox(pos) != nil {
		t.Error("expected nil box without a dt position")
	}
}
