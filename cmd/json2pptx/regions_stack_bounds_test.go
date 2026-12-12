package main

import (
	"encoding/json"
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Validate expanded a slide's nested patterns in the default content area while
// generation expanded them in the layout's own rectangle, so a regions stack
// was rebalanced against two different heights (317pt and 389pt on one slide;
// go-slide-creator-q1te1). Both passes now see the same parent bounds.
func TestRegionsStackIsRebalancedInTheSameBoundsInValidateAndGenerate(t *testing.T) {
	analysis := hdx2lAnalysis()
	// A blank-title layout: the title's own box bounds the grid from above.
	analysis.Layouts = append(analysis.Layouts, types.LayoutMetadata{
		ID: "blank-title", Name: "Title Only",
		Placeholders: []types.PlaceholderInfo{
			{ID: "title", Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 838200, Y: 365125, Width: 10515600, Height: 1325563}},
		},
	})
	mainCell := &jsonschema.GridCellInput{Shape: &jsonschema.ShapeSpecInput{Geometry: "rect", Fill: json.RawMessage(`"none"`), Text: json.RawMessage(`"Main"`)}}
	slide := SlideInput{LayoutID: "blank-title", ShapeGrid: &jsonschema.ShapeGridInput{
		Columns: json.RawMessage("[60,40]"),
		Rows: []jsonschema.GridRowInput{{Cells: []*jsonschema.GridCellInput{
			mainCell, {Grid: regionsStackGrid("Bossard leads with 9.1%", "Market grows 4% a year")},
		}}},
	}}

	var got []pptx.RectEmu
	regionsStackBoundsHook = func(b pptx.RectEmu) { got = append(got, b) }
	defer func() { regionsStackBoundsHook = nil }()

	// The validate pass.
	out := dryRunOutput{Valid: true}
	validateSlideVisuals(&out, slide, 0, analysis, nil, nil, nil)
	if len(got) == 0 {
		t.Fatal("validate never reached the stack")
	}
	validateBounds := got[len(got)-1]

	// The generate pass: the context slide_convert builds.
	got = nil
	geom, b := patternExpansionGeometry(slide, analysis.Layouts, analysis.SlideWidth, analysis.SlideHeight, nil)
	ctx := slideExpandContext(nil, nil, geom.Zone, patterns.LayoutBounds{X: b.X, Y: b.Y, Width: b.CX, Height: b.CY},
		analysis.SlideWidth, analysis.SlideHeight, "", 0, 0)
	grid := nestedPatternExpansionCopy(slide.ShapeGrid)
	if err := expandNestedCellPatterns(grid, ctx, patterns.Default()); err != nil {
		t.Fatal(err)
	}
	if len(got) == 0 {
		t.Fatal("generate never reached the stack")
	}
	if generateBounds := got[len(got)-1]; generateBounds != validateBounds {
		t.Errorf("validate rebalances the stack in %dx%d pt, generate in %dx%d pt: the two must agree",
			validateBounds.CX/12700, validateBounds.CY/12700, generateBounds.CX/12700, generateBounds.CY/12700)
	}
}
