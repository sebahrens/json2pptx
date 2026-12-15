package fitfindings

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
)

// A slide whose content spans under 55% of the content area's height with its
// type at the ceiling is reported, with the swap to the full-slide twin where
// the pattern has one (go-slide-creator-jbugk).
func TestCeilingUnderfilledFinding(t *testing.T) {
	safe := pptx.RectEmu{X: 0, Y: 1000000, CX: 10800000, CY: 4400000}
	slide := &deckinput.SlideInput{}
	// 40% of the height, centred: 30% above, 30% below (no lopsided band).
	centred := []pptx.RectEmu{{X: 0, Y: 1000000 + 1320000, CX: 10800000, CY: 1760000}}
	f := ceilingUnderfilledFinding(centred, safe, slide, 0, "", "comfortable", 20, 0)
	if f == nil || f.Code != patterns.ErrCodeSlideUnderused {
		t.Fatalf("a content block spanning 40%% of the height was not reported: %+v", f)
	}
	if !strings.Contains(f.Message, "18pt body") || !strings.Contains(f.Message, "limit 55%") {
		t.Errorf("message does not name the ceiling and the limit: %s", f.Message)
	}
	if f.Fix == nil || f.Fix.Params["type_ceiling_pt"] != 18.0 {
		t.Errorf("fix params do not carry the ceiling: %+v", f.Fix)
	}
	named := &deckinput.SlideInput{Pattern: &deckinput.PatternInput{Name: "kpi-3up"}}
	if f := ceilingUnderfilledFinding(centred, safe, named, 0, "kpi-3up", "comfortable", 20, 0); f != nil {
		t.Errorf("a pattern slide is placed by the composition policy and judged by SLIDE_UNDERUSED: %s", f.Message)
	}

	filled := []pptx.RectEmu{{X: 0, Y: 1000000 + 400000, CX: 10800000, CY: 3200000}}
	if f := ceilingUnderfilledFinding(filled, safe, slide, 0, "", "comfortable", 20, 0); f != nil {
		t.Errorf("a block spanning 73%% of the height must not be reported: %s", f.Message)
	}
	if f := ceilingUnderfilledFinding(centred, safe, slide, 0, "", "compact", 20, 0); f != nil {
		t.Errorf("a compact deck asks for no growth: %s", f.Message)
	}
	if f := ceilingUnderfilledFinding(centred, safe, slide, 0, "stat-hero", "comfortable", 20, 0); f != nil {
		t.Errorf("a hero statement is sparse by design: %s", f.Message)
	}
}

// A circular figure that runs the content width is bound by its aspect: a
// figure eight in a narrow rail column spans about half the height and larger
// type cannot fill it, so it is not reported; a small figure alone still is.
func TestCeilingUnderfilledSparesWidthBoundFigure(t *testing.T) {
	safe := pptx.RectEmu{X: 0, Y: 1000000, CX: 7600000, CY: 4600000}
	slide := &deckinput.SlideInput{}
	// 52% of the height, 94% of the width.
	wide := []pptx.RectEmu{{X: 230000, Y: 1000000 + 1100000, CX: 7140000, CY: 2400000}}
	if f := ceilingUnderfilledFinding(wide, safe, slide, 0, "cycle-figure-eight", "comfortable", 20, 12); f != nil {
		t.Errorf("a width-bound figure eight was reported: %s", f.Message)
	}
	narrow := []pptx.RectEmu{{X: 2000000, Y: 1000000 + 1100000, CX: 3600000, CY: 2400000}}
	if f := ceilingUnderfilledFinding(narrow, safe, slide, 0, "cycle-figure-eight", "comfortable", 20, 12); f == nil {
		t.Error("a small figure alone in a wide area must still report")
	}
}
