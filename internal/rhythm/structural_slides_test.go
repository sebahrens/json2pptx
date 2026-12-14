package rhythm_test

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/rhythm"
)

// Title, section, agenda and closing slides are navigation, not argument: a
// divider between look-alike slides neither breaks their run nor adds variety,
// so padding a deck with dividers does not pay toward the composition score
// (W17DIAG, decision 1 of the road to 9/10).
func TestAnalyze_DividersEarnNothingTowardRhythm(t *testing.T) {
	plain := func() rhythm.Slide { return rhythm.Slide{SlideType: "content"} }
	divider := func() rhythm.Slide { return rhythm.Slide{SlideType: "section", Role: "section"} }

	bare := rhythm.Analyze([]rhythm.Slide{plain(), plain(), plain(), plain(), plain(), plain()})
	padded := rhythm.Analyze([]rhythm.Slide{
		plain(), plain(), divider(), plain(), plain(), divider(), plain(), plain(), divider(),
	})

	if padded.CompositionScore > bare.CompositionScore {
		t.Errorf("dividers raised the composition score from %d to %d", bare.CompositionScore, padded.CompositionScore)
	}
	if bare.Aggregates.LongestRun != 6 {
		t.Fatalf("bare deck longest run = %d, want 6", bare.Aggregates.LongestRun)
	}
	if padded.Aggregates.LongestRun != 6 {
		t.Errorf("padded deck longest run = %d, want 6: dividers must not interrupt a run", padded.Aggregates.LongestRun)
	}
	if bare.Aggregates.RepetitionIndex != padded.Aggregates.RepetitionIndex {
		t.Errorf("repetition index %v vs %v: dividers must not change it", bare.Aggregates.RepetitionIndex, padded.Aggregates.RepetitionIndex)
	}
}
