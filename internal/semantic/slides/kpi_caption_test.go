package slides

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/tokens"
)

// A lone row of four metrics or fewer sets its captions at the lead step; five
// and six keep the subhead step their columns hold (go-slide-creator-v0q2z).
func TestKPICaptionStepFollowsTheCardCount(t *testing.T) {
	for n, want := range map[int]float64{2: tokens.TypeScaleLeadPt, 3: tokens.TypeScaleLeadPt, 4: tokens.TypeScaleLeadPt, 5: tokens.TypeScaleSubheadPt, 6: tokens.TypeScaleSubheadPt} {
		if got := kpiCaptionPt(n); got != want {
			t.Errorf("kpiCaptionPt(%d) = %g, want %g", n, got, want)
		}
	}
}
