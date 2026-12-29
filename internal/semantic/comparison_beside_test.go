package semantic

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/semantic/slides"
)

// Two columns of prose keep equal widths: their takeaway goes below, where
// beside would squeeze them (go-slide-creator-vb65n). Short columns keep the
// default panel, and an authored beside is honoured.
func TestComparisonTextColumnsTakeTheirTakeawayBelow(t *testing.T) {
	body := func(items ...any) map[string]any {
		return map[string]any{"takeaway": "Same lines, one report.", "columns": []any{
			map[string]any{"header": "Today", "items": items},
			map[string]any{"header": "Target", "items": items},
		}}
	}
	long := body("a", "b", "c", "d", "e", "f")
	if why := slides.DefaultBesideProblem("comparison", long); why == "" {
		t.Error("six items a column: want the band")
	}
	if placement, _ := TakeawayPlacement(SlideSpec{Kind: KindComparison, Body: long}); placement != slides.PlacementBand {
		t.Errorf("placement = %q, want band", placement)
	}
	if why := slides.DefaultBesideProblem("comparison", body("One vendor", "Fast")); why != "" {
		t.Errorf("short columns: %s", why)
	}
	long["takeaway_placement"] = "beside"
	if placement, _ := TakeawayPlacement(SlideSpec{Kind: KindComparison, Body: long}); placement != slides.PlacementBeside {
		t.Errorf("authored beside = %q", placement)
	}
}
