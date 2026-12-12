package main

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
)

// A bullet list that fills under half of its body placeholder reports
// VERTICAL_IMBALANCE with an executable set_vertical_align fix, and applying
// that fix (an explicit vertical_align on the content item, written as the
// placeholder's bodyPr anchor) clears the finding.
func TestPlaceholderImbalanceFixClearsTheFinding(t *testing.T) {
	a := loadTemplateAnalysis(t, "midnight-blue")
	title := "Five habits keep the platform healthy"
	bullets := []string{
		"Review every change in pairs", "Release small and release often", "Keep one source of truth for data",
		"Retire what nobody uses each quarter", "Write down every decision and why",
	}
	input := &PresentationInput{Slides: []SlideInput{{LayoutID: "content", Content: []ContentInput{
		{PlaceholderID: "title", Type: "text", TextValue: &title},
		{PlaceholderID: "body", Type: "bullets", BulletsValue: &bullets},
	}}}}
	resolveCanonicalLayoutIDs(input.Slides, a.Layouts)

	imbalance := func() *patterns.FitFinding {
		for _, f := range collectSparsePlaceholderFindings(input, a.Layouts, 0) {
			if f.Code == patterns.ErrCodeVerticalImbalance {
				return &f
			}
		}
		return nil
	}
	f := imbalance()
	if f == nil {
		t.Skip("five bullets fill at least half of this template's body placeholder")
	}
	if f.Fix == nil || f.Fix.Kind != "set_vertical_align" {
		t.Fatalf("fix = %+v, want set_vertical_align", f.Fix)
	}
	if !patterns.FixKindIsExecutable(f.Fix.Kind) {
		t.Fatalf("%s must be executable so the gate may count the finding", f.Fix.Kind)
	}
	result := applyRepairFix(input, 0, repairFixInput{Kind: f.Fix.Kind, Params: f.Fix.Params})
	if !result.Applied {
		t.Fatalf("fix not applied: %s", result.Message)
	}
	if got := input.Slides[0].Content[1].VerticalAlign; got != "center" {
		t.Fatalf("content vertical_align = %q, want center", got)
	}
	if again := imbalance(); again != nil {
		t.Errorf("finding persists after the fix: %+v", again)
	}
}
