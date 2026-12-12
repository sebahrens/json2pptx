package main

import (
	"encoding/json"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
)

// A drawn exhibit that floats between two empty bands, or whose text is far
// smaller than its room would carry, no longer scores 100
// (go-slide-creator-5q717, go-slide-creator-rvdsy).
func TestExhibitScaleFindingsAreMeasured(t *testing.T) {
	a := loadTemplateAnalysis(t, "midnight-blue")
	thin := PresentationInput{Slides: []SlideInput{titledPatternSlide("process-flow", json.RawMessage(
		`{"steps":[{"label":"Scope"},{"label":"Build"},{"label":"Run"}]}`))}}
	got := findingsByCode(collectGeometryFindings(&thin, a.Layouts, a.SlideWidth, a.SlideHeight, &a.Theme), patterns.ErrCodeExhibitFloating)
	if len(got) != 1 {
		t.Fatalf("a three-label flow over two empty bands: %d EXHIBIT_FLOATING findings, want 1", len(got))
	}
	for _, key := range []string{"content_share_pct", "empty_above_in", "empty_below_in"} {
		if _, ok := got[0].Fix.Params[key]; !ok {
			t.Errorf("EXHIBIT_FLOATING carries no %s: %+v", key, got[0].Fix.Params)
		}
	}
	if got[0].Action != "review" {
		t.Errorf("action = %q, want review", got[0].Action)
	}
}

// The product's own exemplar of every pattern is a well-filled exhibit: none
// floats and none reads small.
func TestExemplarsDoNotFloatOrReadSmall(t *testing.T) {
	templates := []string{"midnight-blue", "business-template"}
	if !testing.Short() {
		templates = []string{"midnight-blue", "business-template", "modern-template", "warm-coral", "forest-green"}
	}
	for _, tpl := range templates {
		for _, f := range exemplarDeckFitFindings(t, tpl) {
			if (f.Code == patterns.ErrCodeExhibitFloating || f.Code == patterns.ErrCodeExhibitTextSmall) && supportingBandPatterns[f.Pattern] == "" {
				t.Errorf("%s: %s exemplar: %s: %s", tpl, f.Pattern, f.Code, f.Message)
			}
		}
	}
}
