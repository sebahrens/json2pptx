package main

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/types"
)

func carvedFixtureLayouts() []types.LayoutMetadata {
	art := []types.DecorRegion{{Source: "layout", X: 9300000, Y: 2800000, Width: 2800000, Height: 3000000}}
	return []types.LayoutMetadata{
		{ID: "busy", Name: "Busy", Tags: []string{"content"}, BusyBackground: true, ArtRegions: art},
		{ID: "plain", Name: "Plain", Tags: []string{"content"}},
	}
}

// A slide in a carved frame that generation refuses, or a finding blocks, goes
// back to the full frame before anything else gives; a slide on a plain layout,
// or already on the full frame, has nothing to fall back to
// (go-slide-creator-hnp68).
func TestFrameLadderFallsBackToTheFullFrame(t *testing.T) {
	ladder := &frameStepLadder{layouts: carvedFixtureLayouts(), slideW: 12192000, slideH: 6858000}
	specs := []generator.SlideSpec{{LayoutID: "plain"}, {LayoutID: "busy"}}
	toInput := []int{0, 1}

	if ladder.fullFrame(specs, toInput, 0) {
		t.Error("a plain layout has no carve to fall back from")
	}
	if !ladder.fullFrame(specs, toInput, 1) {
		t.Fatal("a refused slide in a carved frame should fall back to the full frame")
	}
	slides := []SlideInput{{}, {}}
	ladder.apply(slides)
	if slides[0].FullFrame || !slides[1].FullFrame {
		t.Errorf("apply: FullFrame = %v / %v, want only the carved slide set", slides[0].FullFrame, slides[1].FullFrame)
	}
	specs[1].FullFrame = true
	if ladder.fullFrame(specs, toInput, 1) {
		t.Error("a slide already on the full frame has nothing left to give")
	}
}

func TestFrameLadderFullFrameWhenAFindingBlocks(t *testing.T) {
	ladder := &frameStepLadder{layouts: carvedFixtureLayouts(), slideW: 12192000, slideH: 6858000}
	specs := []generator.SlideSpec{{LayoutID: "busy"}}
	block := patterns.FitFinding{
		ValidationError: patterns.ValidationError{Path: "/slides/0/title", Code: patterns.ErrCodeTextBelowReadableMin},
		Action:          "refuse",
	}
	if !ladder.fullFrameBlocked(specs, []int{0}, func() []patterns.FitFinding { return []patterns.FitFinding{block} }) {
		t.Fatal("a blocking finding on a carved slide should send it back to the full frame")
	}
	if !ladder.full[0] {
		t.Error("slide 0 not recorded as full frame")
	}
}
