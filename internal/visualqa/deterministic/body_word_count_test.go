package deterministic

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
)

// go-slide-creator-miavv: the 80-word count is a proxy, not a measurement. The
// text still renders (shrunk), so it advises and never blocks; a measured
// overflow of the same code still does, and so does the paragraph cap.
func TestWordCountBodyTooLongNeverBlocks(t *testing.T) {
	criteria := DefaultQualityGateCriteria()
	words := blockingFinding(patterns.ErrCodeBodyTooLong, "review", "/slides/1/content/1")
	words.Fix = &patterns.FixSuggestion{Kind: "reduce_text", Params: map[string]any{"current_words": 95, "max_words": 80}}
	if BlocksGate(words, criteria) || IsSubstantiveReview(words) {
		t.Errorf("an 80-word count blocks the gate")
	}
	if w := findingWeight(words); w != substantiveReviewWeight[patterns.ErrCodeBodyTooLong] {
		t.Errorf("the word count weighs %d, want its score weight to stay %d", w, substantiveReviewWeight[patterns.ErrCodeBodyTooLong])
	}

	measured := blockingFinding(patterns.ErrCodeBodyTooLong, "review", "/slides/1/pattern/values/2/big")
	measured.Fix = &patterns.FixSuggestion{Kind: "rewrite_field", Params: map[string]any{"max_chars": 9}}
	if !BlocksGate(measured, criteria) {
		t.Errorf("a measured BODY_TOO_LONG no longer blocks")
	}
	if !BlocksGate(blockingFinding(patterns.ErrCodeBodyTooLong, "refuse", "/slides/1/content/1"), criteria) {
		t.Errorf("the paragraph-cap refusal no longer blocks")
	}
}
