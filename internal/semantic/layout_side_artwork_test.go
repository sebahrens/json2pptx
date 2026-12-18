package semantic

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A kind is not bound onto a layout whose body placeholder sits under narrow
// side artwork: the CHROME_COLLISION it would raise is one the author cannot
// clear, because the kind picked the layout (a template's "One Content").
func TestBodyUnderSideArtwork(t *testing.T) {
	const slideW int64 = 12192000
	body := types.PlaceholderInfo{ID: "body", Type: types.PlaceholderBody, Bounds: types.BoundingBox{X: 600000, Y: 1600000, Width: 11000000, Height: 4400000}}
	side := types.DecorRegion{Name: "Graphic 5", Source: "layout", X: 10800000, Y: 1000000, Width: 1392000, Height: 5000000}
	clear := types.DecorRegion{Name: "Bar", Source: "layout", X: 0, Y: 6500000, Width: 12192000, Height: 358000}

	if !bodyUnderSideArtwork(&types.LayoutMetadata{Placeholders: []types.PlaceholderInfo{body}, DecorRegions: []types.DecorRegion{side}}, slideW) {
		t.Error("side artwork crossing the body's right edge should be reported")
	}
	if bodyUnderSideArtwork(&types.LayoutMetadata{Placeholders: []types.PlaceholderInfo{body}, DecorRegions: []types.DecorRegion{clear}}, slideW) {
		t.Error("a full-width footer bar is not side artwork")
	}
	title := body
	title.Type = types.PlaceholderTitle
	if bodyUnderSideArtwork(&types.LayoutMetadata{Placeholders: []types.PlaceholderInfo{title}, DecorRegions: []types.DecorRegion{side}}, slideW) {
		t.Error("only body and content placeholders count")
	}
}

// A layout whose column sits under side artwork is left out of a kind's
// bindings while another layout of the kind holds it clear, and kept when it is
// the kind's only layout (go-slide-creator-kq5rs).
func TestKindBindingsSkipLayoutsWithABodyUnderSideArtwork(t *testing.T) {
	body := func(id string, idx int, x int64) types.PlaceholderInfo {
		return types.PlaceholderInfo{ID: id, Index: idx, Type: types.PlaceholderBody, MaxChars: 900,
			Bounds: types.BoundingBox{X: x, Y: 1600000, Width: 5300000, Height: 4400000}}
	}
	crossed := implicitLayout1("slideLayout3", "Two Content Corner", body("body", 1, 600000), body("body_2", 2, 6000000))
	crossed.DecorRegions = []types.DecorRegion{{Name: "Corner", Source: "layout", X: 10800000, Y: 1000000, Width: 1392000, Height: 5000000}}
	sibling := implicitLayout1("slideLayout4", "Two Content", body("body", 1, 600000), body("body_2", 2, 6000000))
	both := &types.TemplateAnalysis{SlideWidth: 12192000, Layouts: []types.LayoutMetadata{crossed, sibling}}
	if got := ImplicitKindCatalog(both)["executive_summary"]; len(got) != 1 || got[0].LayoutID != "slideLayout4" {
		t.Errorf("with a clear sibling, exec summary layouts = %+v, want only slideLayout4", got)
	}
	only := &types.TemplateAnalysis{SlideWidth: 12192000, Layouts: []types.LayoutMetadata{crossed}}
	if got := ImplicitKindCatalog(only)["executive_summary"]; len(got) != 1 || got[0].LayoutID != "slideLayout3" {
		t.Errorf("a lone crossed layout is kept, got %+v", got)
	}
}
