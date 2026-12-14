package rhythm_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/rhythm"
)

// One pattern drawing three slides of a deck is the same component again even
// with other slides between them (go-slide-creator-amj2v); two are not, and a
// deck too short for a habit is left alone.
func TestComponentRepeated(t *testing.T) {
	mk := func(names ...string) []rhythm.Slide {
		var out []rhythm.Slide
		for i, n := range names {
			out = append(out, patternSlide(n, fmt.Sprintf("Slide %d states a point about costs", i+1), "Cost 12% 4.2M"))
		}
		return out
	}
	three := rhythm.Analyze(mk("exec-summary", "kpi-4up", "exec-summary", "pyramid", "exec-summary", "card-grid", "swimlane", "matrix-2x2"))
	recs := recsWithCode(three, rhythm.CodeComponentRepeated)
	if len(recs) != 1 || !strings.Contains(recs[0].Message, "exec-summary") || recs[0].SlideIndex != 4 {
		t.Fatalf("want one component_repeated for exec-summary at slide 4, got %+v", three.Recommendations)
	}
	if len(recs[0].RecommendedBreak) == 0 {
		t.Errorf("component_repeated carries no patch alternatives")
	}
	two := rhythm.Analyze(mk("exec-summary", "kpi-4up", "exec-summary", "pyramid", "swimlane", "card-grid", "matrix-2x2", "pull-quote"))
	if recs := recsWithCode(two, rhythm.CodeComponentRepeated); len(recs) != 0 {
		t.Errorf("two uses must not be reported, got %+v", recs)
	}
	short := rhythm.Analyze(mk("exec-summary", "kpi-4up", "exec-summary", "exec-summary"))
	if recs := recsWithCode(short, rhythm.CodeComponentRepeated); len(recs) != 0 {
		t.Errorf("a four-slide deck is not a habit, got %+v", recs)
	}
}
