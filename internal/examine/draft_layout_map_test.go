package examine

import (
	"slices"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// go-slide-creator-bmuwc: a layout no kind reaches comes with a draft
// meta.layout_map entry drafted from its boxes; go-slide-creator-ssfjp: the
// report says once how each kind of box content is written.
func TestReportDraftsAMapForUnreachedLayouts(t *testing.T) {
	const emu = 12700
	ph := func(id string, ty types.PlaceholderType, idx int, x, y, w, h int64) types.PlaceholderInfo {
		return types.PlaceholderInfo{ID: id, Type: ty, Index: idx, FontSize: 1800, FontFamily: "Arial", MaxChars: 120,
			Bounds: types.BoundingBox{X: x * emu, Y: y * emu, Width: w * emu, Height: h * emu}}
	}
	// Four pictures in a 2 x 2 block beside two text boxes: no kind takes this
	// page by its boxes, and naming it does not help either.
	duo := types.LayoutMetadata{ID: "slideLayout7", Name: "Duo", BackgroundHex: "#FFFFFF", Placeholders: []types.PlaceholderInfo{
		ph("title", types.PlaceholderTitle, 0, 32, 28, 896, 60),
		ph("p1", types.PlaceholderImage, 20, 32, 110, 200, 180), ph("p2", types.PlaceholderImage, 21, 250, 110, 200, 180),
		ph("p3", types.PlaceholderImage, 22, 32, 310, 200, 180), ph("p4", types.PlaceholderImage, 23, 250, 310, 200, 180),
		ph("lead", types.PlaceholderBody, 30, 500, 110, 420, 50),
		ph("main", types.PlaceholderBody, 31, 500, 180, 420, 300),
	}}
	r := BuildReport(Inputs{Template: "t.pptx", SlideWidthEMU: 960 * emu, SlideHeightEMU: 540 * emu, Layouts: append(fullCoverageLayouts(), duo)})

	if !slices.Contains(r.UnreachedLayouts, "Duo") {
		t.Fatalf("unreached = %v, want Duo", r.UnreachedLayouts)
	}
	var draft *struct{ kind, layout string }
	for _, e := range r.DraftLayoutMap {
		if e.Layout == "Duo" {
			draft = &struct{ kind, layout string }{e.Kind, e.Layout}
			if e.Slots["item_1.image"] != "p1" || e.Slots["item_4.image"] != "p4" || e.Slots["title"] != "title" || len(e.Slots) != 7 {
				t.Errorf("draft slots = %v", e.Slots)
			}
		}
		if !slices.Contains(r.UnreachedLayouts, e.Layout) {
			t.Errorf("draft entry for %q, a layout a kind already reaches", e.Layout)
		}
	}
	if draft == nil || draft.kind != "photo_grid" {
		t.Errorf("draft_layout_map = %+v, want a photo_grid entry for Duo", r.DraftLayoutMap)
	}
	if len(r.BoxShapes) != 5 {
		t.Errorf("box_shapes = %d entries, want one per kind of box content", len(r.BoxShapes))
	}
}

// go-slide-creator-wqb5j: a picture-only grid and a title-less caption page get a draft entry; a layout no kind takes (two charts) says why.
func TestReportBindsOrExplainsEveryUnreachedLayout(t *testing.T) {
	const emu = 12700
	ph := func(id string, ty types.PlaceholderType, idx int, x, y, w, h int64) types.PlaceholderInfo {
		return types.PlaceholderInfo{ID: id, Type: ty, Index: idx, FontSize: 1800, FontFamily: "Arial", MaxChars: 120,
			Bounds: types.BoundingBox{X: x * emu, Y: y * emu, Width: w * emu, Height: h * emu}}
	}
	title := ph("title", types.PlaceholderTitle, 0, 32, 28, 896, 60)
	trio := types.LayoutMetadata{ID: "slideLayout7", Name: "Trio Images", Placeholders: []types.PlaceholderInfo{title,
		ph("i1", types.PlaceholderImage, 10, 32, 110, 280, 300), ph("i2", types.PlaceholderImage, 11, 340, 110, 280, 300), ph("i3", types.PlaceholderImage, 12, 650, 110, 280, 300)}}
	caption := types.LayoutMetadata{ID: "slideLayout9", Name: "Caption Only", Placeholders: []types.PlaceholderInfo{
		ph("cap", types.PlaceholderBody, 10, 100, 200, 760, 100)}}
	twoCharts := types.LayoutMetadata{ID: "slideLayout10", Name: "Two Charts", Placeholders: []types.PlaceholderInfo{title,
		ph("c1", types.PlaceholderChart, 10, 32, 110, 430, 380), ph("c2", types.PlaceholderChart, 11, 500, 110, 430, 380)}}
	r := BuildReport(Inputs{Template: "t.pptx", SlideWidthEMU: 960 * emu, SlideHeightEMU: 540 * emu,
		Layouts: append(fullCoverageLayouts(), trio, caption, twoCharts)})

	kinds := map[string]string{}
	for _, e := range r.DraftLayoutMap {
		kinds[e.Layout] = e.Kind
		if e.Layout == "Trio Images" && (e.Slots["item_3.image"] != "i3" || e.Slots["title"] != "title") {
			t.Errorf("trio slots = %v", e.Slots)
		}
	}
	for layout, want := range map[string]string{"Trio Images": "photo_grid", "Caption Only": "big_statement"} {
		if kinds[layout] != want {
			t.Errorf("draft kind for %q = %q, want %q (unreached %v)", layout, kinds[layout], want, r.UnreachedLayouts)
		}
	}
	if kinds["Two Charts"] != "" || r.UnboundReasons["Two Charts"] == "" {
		t.Errorf("Two Charts: draft %q, reasons %v; want no draft and a stated reason", kinds["Two Charts"], r.UnboundReasons)
	}
	for _, name := range r.UnreachedLayouts {
		if kinds[name] == "" && r.UnboundReasons[name] == "" {
			t.Errorf("unreached layout %q has neither a draft nor a reason", name)
		}
	}
}

// content_example is built from the same shapes the report lists.
func TestContentExampleUsesTheDocumentedBoxShapes(t *testing.T) {
	lm := &types.LayoutMetadata{ID: "slideLayout3", Placeholders: []types.PlaceholderInfo{
		{ID: "pic", Type: types.PlaceholderImage}, {ID: "chart", Type: types.PlaceholderChart}, {ID: "tbl", Type: types.PlaceholderTable},
	}}
	got := layoutContentExample(lm)
	if len(got) != 3 {
		t.Fatalf("content_example = %v", got)
	}
	if got[0]["type"] != "image" || got[0]["image_value"] == nil || got[0]["placeholder_id"] != "pic" {
		t.Errorf("picture item = %v", got[0])
	}
	if got[1]["type"] != "chart" || got[1]["chart_value"] == nil || got[2]["type"] != "table" || got[2]["table_value"] == nil {
		t.Errorf("chart / table items = %v / %v", got[1], got[2])
	}
}
