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

// "One shared list of eight risk categories, names only" (the Haiku l2 run)
// ranked venn first at 0.92 because "shared" is a Venn keyword; "no overlap"
// ranked it too. A taxonomy is a list of cards, and "three forces ... no
// numbers" gets a pattern, not raw_shape_grid (go-slide-creator-izxmp).
func TestRecommendVisual_SharedListAndNoOverlapAreNotVenn(t *testing.T) {
	for _, intent := range []string{
		"one shared list of eight risk categories, names only",
		"shared risk taxonomy of eight categories with no descriptions",
		"eight categories with no overlap",
	} {
		for _, c := range RecommendVisual(Default(), intent, nil, 5).Candidates {
			if c.Name == "venn" {
				t.Errorf("%q ranked venn (%.2f)", intent, c.Score)
			}
		}
	}
	if r := RecommendVisual(Default(), "how the two circles overlap and share common ground", nil, 3); len(r.Candidates) == 0 || r.Candidates[0].Name != "venn" {
		t.Errorf("an overlap intent lost venn: %+v", r.Candidates)
	}
	for _, intent := range []string{"three forces shaping the market, no numbers", "three forces shaping the market"} {
		r := RecommendVisual(Default(), intent, nil, 5)
		if len(r.Candidates) == 0 || r.Candidates[0].Category == VisualCategoryShapeGrid {
			t.Errorf("%q returned %+v, want a real candidate", intent, r.Candidates)
		}
	}
	if r := RecommendVisual(Default(), "zzz qqq", nil, 5); len(r.Candidates) == 0 || r.Candidates[0].Category != VisualCategoryShapeGrid {
		t.Errorf("an intent with no structure must still fall back to raw_shape_grid: %+v", r.Candidates)
	}
}
