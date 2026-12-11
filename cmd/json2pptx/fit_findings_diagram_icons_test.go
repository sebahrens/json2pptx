package main

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/types"
)

// TestUnknownIconReachesTheFitReport: the collector is wired into the shared
// set, so validate / generate / score all carry it.
func TestUnknownIconReachesTheFitReport(t *testing.T) {
	title := "Moves"
	in := &PresentationInput{
		Template: "midnight-blue",
		Slides: []SlideInput{{
			LayoutID:  "content",
			SlideType: "content",
			Content: []ContentInput{
				{PlaceholderID: "title", Type: "text", TextValue: &title},
				{PlaceholderID: "body", Type: "diagram", DiagramValue: &types.DiagramSpec{
					Type: "panel_layout",
					Data: map[string]any{"panels": []any{map[string]any{"title": "Panel", "body": "Body.", "icon": "layers"}}},
				}},
			},
		}},
	}
	for _, f := range collectFitFindings(in, nil, 0, 0, nil) {
		if f.Code == string(diagnostics.CodeIconBundledNameUnknown) {
			return
		}
	}
	t.Error("the unknown icon name did not reach collectFitFindings")
}
