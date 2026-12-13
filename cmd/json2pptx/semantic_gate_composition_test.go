package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// go-slide-creator-zar1u: the DeckSpec render gate scores deck rhythm, as
// score_deck's does, so one deck gets one verdict.
func TestSemanticQualityGateScoresComposition(t *testing.T) {
	values, _ := json.Marshal([]map[string]any{{"big": "12%", "small": "Revenue"}, {"big": "31%", "small": "Margin"}, {"big": "2%", "small": "Churn"}})
	input := &PresentationInput{Template: "midnight-blue"}
	for i := 0; i < 8; i++ {
		input.Slides = append(input.Slides, SlideInput{
			LayoutID: "blank-title",
			Pattern:  &PatternInput{Name: "kpi-3up", Values: values},
		})
	}
	q := semanticQualityScorePtr(input, nil, nil, nil)
	if q.QualityGate == nil || q.QualityGate.Passed {
		t.Fatalf("eight identical kpi-3up slides passed the DeckSpec gate: %+v", q.QualityGate)
	}
	found := false
	for _, r := range q.QualityGate.Reasons {
		found = found || strings.HasPrefix(r, "composition ")
	}
	if !found {
		t.Errorf("reasons = %v, want a composition reason", q.QualityGate.Reasons)
	}
}
