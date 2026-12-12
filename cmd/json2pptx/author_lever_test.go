package main

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/semantic"
)

// A DeckSpec author holds no lever for a compiled body placeholder's
// vertical_align or a generated pattern's heading size: those findings are not
// raised on the kind's slides, and stay on a raw_json2pptx slide, whose payload
// is the author's own.
func TestFindingsWithoutAnAuthorLeverAreNotRaisedOnKindSlides(t *testing.T) {
	ir := &semantic.DeckIR{Slides: []semantic.SlideIR{{Kind: semantic.KindProcess}, {Kind: semantic.KindRawJSON2pptx}}}
	placeholder := func(path string) patterns.FitFinding {
		return patterns.FitFinding{ValidationError: patterns.ValidationError{Path: path, Code: patterns.ErrCodeVerticalImbalance,
			Fix: &patterns.FixSuggestion{Kind: "set_vertical_align", Params: map[string]any{"placeholder_id": "body"}}}}
	}
	flat := func(path string) patterns.FitFinding {
		return patterns.FitFinding{ValidationError: patterns.ValidationError{Path: path, Code: patterns.ErrCodeTypeHierarchyFlat}}
	}
	grid := patterns.FitFinding{ValidationError: patterns.ValidationError{Path: "/slides/0", Code: patterns.ErrCodeVerticalImbalance,
		Fix: &patterns.FixSuggestion{Kind: "add_detail_or_resize", Params: map[string]any{}}}}
	for _, tc := range []struct {
		name string
		f    patterns.FitFinding
		want bool
	}{
		{"placeholder imbalance on a kind slide", placeholder("/slides/0"), true},
		{"flat hierarchy on a kind slide", flat("/slides/0/shape_grid/rows/0/cells/1"), true},
		{"placeholder imbalance on a raw slide", placeholder("/slides/1"), false},
		{"flat hierarchy on a raw slide", flat("/slides/1/shape_grid"), false},
		{"grid imbalance keeps its advice", grid, false},
	} {
		if got := authorHasNoLever(ir, tc.f); got != tc.want {
			t.Errorf("%s: authorHasNoLever = %v, want %v", tc.name, got, tc.want)
		}
	}
}
