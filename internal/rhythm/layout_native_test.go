package rhythm_test

import (
	"fmt"
	"testing"

	"github.com/sebahrens/json2pptx/internal/rhythm"
)

// A deck whose slides each sit on a different template layout draws different
// designs, whatever their content kinds (go-slide-creator-2rlkw).
func TestMotif_LayoutNativeSlidesAreToldApartByLayout(t *testing.T) {
	build := func(layout func(i int) string, kinds []string) []rhythm.Slide {
		out := make([]rhythm.Slide, 8)
		for i := range out {
			out[i] = rhythm.Slide{LayoutClass: layout(i), ContentKinds: kinds, Title: "t"}
		}
		return out
	}
	for _, kinds := range [][]string{{"text", "image"}, {"text"}} {
		varied := rhythm.Analyze(build(func(i int) string { return fmt.Sprintf("slideLayout%d", i+3) }, kinds))
		if len(varied.Aggregates.MotifRuns) != 0 || len(varied.Aggregates.PatternRuns) != 0 {
			t.Errorf("%v on eight layouts: motif runs %+v, pattern runs %+v", kinds, varied.Aggregates.MotifRuns, varied.Aggregates.PatternRuns)
		}
		if recs := recsWithCode(varied, rhythm.CodeMotifDominant); len(recs) != 0 {
			t.Errorf("%v on eight layouts: dominant motif %+v", kinds, recs)
		}
		if varied.CompositionScore < 65 {
			t.Errorf("%v on eight layouts: composition %d", kinds, varied.CompositionScore)
		}
		same := rhythm.Analyze(build(func(int) string { return "slideLayout3" }, kinds))
		if len(same.Aggregates.PatternRuns) == 0 && len(same.Aggregates.MotifRuns) == 0 {
			t.Errorf("%v on one layout should still read as a run", kinds)
		}
	}
}
