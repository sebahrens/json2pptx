package main

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/gridgeom"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A drawn block on a layout with no body placeholder (Title Only) is judged
// against that layout's own content zone, not the body line of the reference
// layout's multi-column siblings (go-slide-creator-st2t0).
func TestGridViolationTitleOnlyLayoutUsesItsOwnContentZone(t *testing.T) {
	const w, h = int64(12192000), int64(6858000)
	ph := func(id string, typ types.PlaceholderType, x, y, cx, cy int64) types.PlaceholderInfo {
		return types.PlaceholderInfo{ID: id, Type: typ, Bounds: types.BoundingBox{X: x, Y: y, Width: cx, Height: cy}}
	}
	layouts := []types.LayoutMetadata{
		{ID: "ref", Placeholders: []types.PlaceholderInfo{
			ph("title", types.PlaceholderTitle, 800000, 400000, 10000000, 900000),
			ph("body", types.PlaceholderBody, 800000, 1924050, 10000000, 4000000)}},
		{ID: "titleonly", Placeholders: []types.PlaceholderInfo{
			ph("title", types.PlaceholderTitle, 800000, 400000, 10000000, 895401)}},
	}
	frame := contentFrame{TitleBottomY: 1300000, ContentTopY: 1924050, LeftX: 800000, SlideWidth: w, SlideHeight: h,
		Source: "template", Action: "info", TopTolerance: templateFrameTopToleranceEMU, LeftTolerance: templateFrameLeftToleranceEMU, CheckGrids: true}
	slide := SlideInput{LayoutID: "titleonly", SlideType: "content", ShapeGrid: &ShapeGridInput{}}
	zone := resolveGridGeometry(slide, layouts, w, h).Zone
	if zone == nil {
		t.Fatal("title-only layout must yield a content zone")
	}
	want := shapegrid.DefaultBoundsFromZone(*zone, gridgeom.GridChromeGapPt).Y
	own := layoutOwnFrame(frame, &slide, &layouts[1], layouts)
	if own.ContentTopY != want {
		t.Errorf("content top of a body-less layout = %d, want its own content zone top %d (reference body top %d)", own.ContentTopY, want, frame.ContentTopY)
	}
	// A slide without a drawn block keeps the title-relative reading.
	plain := SlideInput{LayoutID: "titleonly", SlideType: "content"}
	if got := layoutOwnFrame(frame, &plain, &layouts[1], layouts); got.TitleBottomY != 1295401 {
		t.Errorf("title baseline of the title-only layout = %d, want 1295401", got.TitleBottomY)
	}
}

// A slide is judged against the layout it sits on, not the reference layout
// (go-slide-creator-7kpcz): a layout that sets its title lower and its body
// beside it is the template's design.
func TestGridViolationJudgesLayoutNativeSlideAgainstItsOwnLayout(t *testing.T) {
	const w, h = int64(12192000), int64(6858000)
	ph := func(id string, typ types.PlaceholderType, x, y, cx, cy int64) types.PlaceholderInfo {
		return types.PlaceholderInfo{ID: id, Type: typ, Bounds: types.BoundingBox{X: x, Y: y, Width: cx, Height: cy}}
	}
	layouts := []types.LayoutMetadata{
		{ID: "ref", Placeholders: []types.PlaceholderInfo{
			ph("title", types.PlaceholderTitle, 800000, 400000, 10000000, 900000),
			ph("body", types.PlaceholderBody, 800000, 1500000, 10000000, 4500000)}},
		{ID: "side", Placeholders: []types.PlaceholderInfo{
			ph("title", types.PlaceholderTitle, 800000, 3000000, 4000000, 1800000),
			ph("body", types.PlaceholderBody, 5600000, 900000, 5800000, 5000000)}},
	}
	frame := contentFrame{TitleBottomY: 1300000, ContentTopY: 1500000, LeftX: 800000, SlideWidth: w, SlideHeight: h,
		Source: "template", Action: "info", TopTolerance: templateFrameTopToleranceEMU, LeftTolerance: templateFrameLeftToleranceEMU, CheckGrids: true}
	text := "Words"
	content := []ContentInput{
		{PlaceholderID: "title", Type: "text", TextValue: &text},
		{PlaceholderID: "body", Type: "text", TextValue: &text},
	}
	onSide := SlideInput{LayoutID: "side", SlideType: "content", Content: content}
	if got := detectContentFrameViolations(frame, layouts, []SlideInput{onSide}); len(got) != 0 {
		t.Errorf("a slide on a layout with its own title and body geometry is judged against the reference layout: %+v", got)
	}
	// The same slide measured against the deck frame (the old behaviour) is
	// what produced three findings.
	if got := framePlaceholderFindings(frame, 0, &onSide, &layouts[1], layouts); len(got) != 3 {
		t.Errorf("fixture must deviate from the deck frame on title baseline, content top and left, got %d", len(got))
	}
	own := layoutOwnFrame(frame, &onSide, &layouts[1], layouts)
	if own.TitleBottomY != 4800000 || own.ContentTopY != 900000 || own.LeftX != 5600000 {
		t.Errorf("own frame of the side layout = title %d top %d left %d, want 4800000 / 900000 / 5600000", own.TitleBottomY, own.ContentTopY, own.LeftX)
	}
	// The reference layout keeps the deck frame, and a block that misses the
	// layout's own body line is still a deviation.
	onRef := SlideInput{LayoutID: "ref", SlideType: "content", Content: content}
	if got := layoutOwnFrame(frame, &onRef, &layouts[0], layouts); got.TitleBottomY != 1300000 || got.ContentTopY != 1500000 || got.LeftX != 800000 {
		t.Errorf("the reference layout's own frame must equal the deck frame, got %+v", got)
	}
	if f, ok := frameDeviation(own, "/slides/0/shape_grid", "content_top", 3000000, own.ContentTopY, h, own.TopTolerance); !ok || f.Code != "grid_violation" {
		t.Error("a block that starts away from the layout's own body line must still be reported")
	}
}
