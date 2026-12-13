package main

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/semantic"
)

// go-slide-creator-6y9s7: recommend_visual, given a kind's own catalogue
// summary (the words list_slide_kinds uses to say when to choose it), returns
// that kind. The table runs over the whole catalogue, so a kind added later
// cannot be unreachable from the tool that sends an agent to find a visual.
func TestRecommendVisualReturnsEveryKindForItsOwnSummary(t *testing.T) {
	mc := newTestMC(t)
	for _, kind := range semantic.AllSlideKinds() {
		if kindNeverRecommended[kind] {
			continue
		}
		info, ok := semantic.LookupKind(kind)
		if !ok {
			t.Fatalf("kind %s has no registry entry", kind)
		}
		summary := catalogueKindSummary(kind, info.Summary)
		rec := callRecommendVisual(t, mc, map[string]any{"intent": summary})
		found := false
		for _, c := range rec.Candidates {
			if c.DeckSpec != nil && c.DeckSpec.Kind == string(kind) {
				found = true
				if c.NextToolCall == nil || c.DataContract == nil {
					t.Errorf("%s: candidate %q carries no runnable call or data contract", kind, c.Name)
				}
			}
		}
		if !found {
			var got []string
			for _, c := range rec.Candidates {
				name := ""
				if c.DeckSpec != nil {
					name = c.DeckSpec.Kind
				}
				got = append(got, c.Name+"/"+name)
			}
			t.Errorf("%s: intent %q returned no candidate of that kind: %v", kind, summary, got)
		}
	}
}
