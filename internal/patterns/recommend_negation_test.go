package patterns

import "testing"

// An intent that says "no numbers" must not rank figure-led visuals, and an
// appetite scale is a spectrum (go-slide-creator-izxmp).
func TestRecommend_NumberFreeIntentDropsFigureLedPatterns(t *testing.T) {
	intents := []string{
		"five design principles that guide the operating model, no numbers",
		"three forces shaping the market without numbers",
	}
	for _, intent := range intents {
		for _, c := range Recommend(Default(), intent, nil, 5).Candidates {
			if isNumberLedPattern(c.PatternName) {
				t.Errorf("%q ranked %s (%.2f)", intent, c.PatternName, c.Score)
			}
		}
		for _, c := range RecommendVisual(Default(), intent, nil, 8).Candidates {
			if c.Category == VisualCategoryChart || isNumberLedPattern(c.Name) {
				t.Errorf("%q visual ranked %s (%.2f)", intent, c.Name, c.Score)
			}
		}
	}
	// The same words without the negation still reach the KPI family.
	found := false
	for _, c := range Recommend(Default(), "three key metrics numbers", nil, 5).Candidates {
		found = found || isNumberLedPattern(c.PatternName)
	}
	if !found {
		t.Error("an intent that asks for numbers lost the KPI family")
	}
}

func TestRecommendVisual_AppetiteScaleIsASpectrum(t *testing.T) {
	r := RecommendVisual(Default(), "where each division sits on the risk appetite scale from averse to hungry", nil, 3)
	if len(r.Candidates) == 0 || r.Candidates[0].Name != "spectrum" {
		t.Fatalf("top candidate = %+v, want spectrum", r.Candidates)
	}
}
