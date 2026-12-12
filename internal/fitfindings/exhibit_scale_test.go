package fitfindings

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
)

const testInch = 914400

func TestExhibitTextSmallIsMeasuredFromRoomAndCeiling(t *testing.T) {
	safe := pptx.RectEmu{X: 0, Y: 0, CX: 11 * testInch, CY: 4 * testInch}
	slide := &deckinput.SlideInput{}
	// A drawing that takes the top-left quarter of the frame, set at 10pt: scaled by
	// its room (2x) it would be 20pt, capped at the ceiling.
	half := []pptx.RectEmu{{X: 0, Y: 0, CX: 55 * testInch / 10, CY: 2 * testInch}}
	small := &GeomAccumulator{Ink: half, textSizes: []textSize{{pt: 10, chars: 40}, {pt: 10, chars: 30}}}
	f := exhibitTextSmallFinding(small, safe, slide, 0, "org-chart", "comfortable", 0)
	if f == nil || f.Code != patterns.ErrCodeExhibitTextSmall {
		t.Fatalf("10pt text in half the frame: %+v, want EXHIBIT_TEXT_SMALL", f)
	}
	if f.Fix.Params["text_pt"] != 10.0 || f.Fix.Params["could_be_pt"].(float64) < 13.3 {
		t.Errorf("params = %+v", f.Fix.Params)
	}
	// The same drawing at the ceiling's own size is not small.
	big := &GeomAccumulator{Ink: half, textSizes: []textSize{{pt: 16, chars: 40}}}
	if f := exhibitTextSmallFinding(big, safe, slide, 0, "org-chart", "comfortable", 0); f != nil {
		t.Errorf("16pt text under a 16pt ceiling: %+v, want none", f)
	}
	// A drawing that fills the frame has no room to grow.
	full := &GeomAccumulator{Ink: []pptx.RectEmu{safe}, textSizes: []textSize{{pt: 10, chars: 40}}}
	if f := exhibitTextSmallFinding(full, safe, slide, 0, "org-chart", "comfortable", 0); f != nil {
		t.Errorf("a drawing that fills the frame: %+v, want none", f)
	}
	// A list of sources is small by design.
	if f := exhibitTextSmallFinding(small, safe, slide, 0, "sources-list", "comfortable", 0); f != nil {
		t.Errorf("sources-list: %+v, want none", f)
	}
}

func TestExhibitFloatingNeedsBothBands(t *testing.T) {
	safe := pptx.RectEmu{X: 0, Y: 0, CX: 11 * testInch, CY: 5 * testInch}
	slide := &deckinput.SlideInput{}
	at := func(y, h int64) []pptx.RectEmu {
		return []pptx.RectEmu{{X: 0, Y: y * testInch / 10, CX: 11 * testInch, CY: h * testInch / 10}}
	}
	if exhibitFloatingFinding(at(15, 20), safe, slide, 0, "x") == nil {
		t.Error("a 2in block with 1.5in above and 1.5in below did not float")
	}
	if exhibitFloatingFinding(at(0, 20), safe, slide, 0, "x") != nil {
		t.Error("a block hung from the top was reported as floating")
	}
	if exhibitFloatingFinding(at(5, 40), safe, slide, 0, "x") != nil {
		t.Error("a block spanning 80% of the frame was reported as floating")
	}
}
