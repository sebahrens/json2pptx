package semantic

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/types"
)

// gridFixture is a designer 2x2 grid (a heading frame over a text frame per
// cell, four cells) and a four-column icon row (a picture over a label, four
// times), the shapes of a "2x2 Grid" and a "Four Column Icon" layout.
func gridFixture() *types.TemplateAnalysis {
	zero := &[4]int64{0, 0, 0, 0}
	title := types.PlaceholderInfo{ID: "title", Type: types.PlaceholderTitle, FontSize: 4000, Bounds: drawnBox(450000, 300000, 8200000, 700000)}
	head := func(id string, idx int, x, y int64) types.PlaceholderInfo {
		return types.PlaceholderInfo{ID: id, Index: idx, Type: types.PlaceholderBody, MaxChars: 12, FontSize: 2400, InsetsEMU: zero, Bounds: drawnBox(x, y, 3900000, 340000)}
	}
	text := func(id string, idx int, x, y int64) types.PlaceholderInfo {
		return types.PlaceholderInfo{ID: id, Index: idx, Type: types.PlaceholderBody, MaxChars: 73, FontSize: 1600, InsetsEMU: zero, Bounds: drawnBox(x, y, 3900000, 900000)}
	}
	grid := types.LayoutMetadata{ID: "slideLayout2", Name: "Grid 2x2", Placeholders: []types.PlaceholderInfo{
		title,
		head("h1", 1, 450000, 1200000), text("t1", 2, 450000, 1600000),
		head("h3", 5, 4750000, 1200000), text("t3", 6, 4750000, 1600000),
		head("h2", 3, 450000, 2800000), text("t2", 4, 450000, 3200000),
		head("h4", 7, 4750000, 2800000), text("t4", 8, 4750000, 3200000),
	}}
	row := types.LayoutMetadata{ID: "slideLayout3", Name: "Icon Row", Placeholders: []types.PlaceholderInfo{title}}
	for i := range 4 {
		x := int64(450000 + i*2100000)
		row.Placeholders = append(row.Placeholders,
			types.PlaceholderInfo{ID: "pic" + string(rune('1'+i)), Index: 10 + i, Type: types.PlaceholderImage, Bounds: drawnBox(x, 1300000, 900000, 900000)},
			types.PlaceholderInfo{ID: "lab" + string(rune('1'+i)), Index: 1 + i, Type: types.PlaceholderBody, MaxChars: 12, FontSize: 2400, InsetsEMU: zero, Bounds: drawnBox(x, 2500000, 1800000, 600000)})
	}
	return &types.TemplateAnalysis{SlideWidth: drawnSlideW, SlideHeight: drawnSlideH, Layouts: []types.LayoutMetadata{grid, row}}
}

func contentText(sl *deckinput.SlideInput, id string) string {
	for _, c := range sl.Content {
		if c.PlaceholderID == id && c.TextValue != nil {
			return *c.TextValue
		}
	}
	return ""
}

// plain_list on a heading-over-text grid layout: each item's lead goes in a
// heading frame and its support in the text frame under it, in reading order.
// Before, the layout was refused ("content zone too small") or took every item
// in its first heading box.
func TestPlainListMapsItemsOntoHeadingTextGroups(t *testing.T) {
	a := gridFixture()
	input, result := compileOne(t, KindPlainList, map[string]any{
		"title": "Four documents", "layout": "Grid 2x2",
		"items": []any{
			map[string]any{"lead": "Policy", "support": "The rule"},
			map[string]any{"lead": "Standard", "support": "The measure"},
			map[string]any{"lead": "Guide", "support": "The how"},
			map[string]any{"lead": "Template", "support": "The form"},
		},
	})
	if BindKindLayoutsOn(result, input, KindLayoutCatalogFor(a), a) != 1 || input.Slides[0].LayoutID != "slideLayout2" {
		t.Fatalf("plain_list not on the grid layout: %q; %+v", input.Slides[0].LayoutID, result.Diagnostics)
	}
	sl := &input.Slides[0]
	for id, want := range map[string]string{"h1": "Policy", "t1": "The rule", "h3": "Standard", "t3": "The measure", "h2": "Guide", "t2": "The how", "h4": "Template", "t4": "The form"} {
		if got := contentText(sl, id); got != want {
			t.Errorf("placeholder %s = %q, want %q (items run row by row)", id, got, want)
		}
	}
}

// process on a row of step boxes under icons: the labels fill the boxes left to
// right and the picture frames stay unfilled (the layout's own art).
func TestProcessMapsStepsOntoAnIconRow(t *testing.T) {
	a := gridFixture()
	input, result := compileOne(t, KindProcess, map[string]any{
		"title": "Four stages", "layout": "Icon Row",
		"steps": []any{map[string]any{"label": "Request"}, map[string]any{"label": "Approve"}, map[string]any{"label": "Hire"}, map[string]any{"label": "Onboard"}},
	})
	if BindKindLayoutsOn(result, input, KindLayoutCatalogFor(a), a) != 1 || input.Slides[0].LayoutID != "slideLayout3" {
		t.Fatalf("process not on the icon row: %q; %+v", input.Slides[0].LayoutID, result.Diagnostics)
	}
	for i, want := range []string{"Request", "Approve", "Hire", "Onboard"} {
		if got := contentText(&input.Slides[0], "lab"+string(rune('1'+i))); got != want {
			t.Errorf("label %d = %q, want %q", i+1, got, want)
		}
	}
}

// Three items cannot fill a layout with four groups: the refusal says so rather
// than leaving a group empty.
func TestPlainListRefusesAGridWithMoreGroupsThanItems(t *testing.T) {
	a := gridFixture()
	input, result := compileOne(t, KindPlainList, map[string]any{
		"title": "Three documents", "layout": "Grid 2x2",
		"items": []any{map[string]any{"lead": "Policy"}, map[string]any{"lead": "Standard"}, map[string]any{"lead": "Guide"}},
	})
	if BindKindLayoutsOn(result, input, KindLayoutCatalogFor(a), a) != 0 {
		t.Fatalf("three items took a four-group layout: %+v", input.Slides[0])
	}
	found := false
	for _, d := range result.Diagnostics {
		if strings.Contains(d.Message, "holds more than the slide's 3") {
			found = true
		}
	}
	if !found {
		t.Errorf("no refusal naming the group count: %+v", result.Diagnostics)
	}
}
