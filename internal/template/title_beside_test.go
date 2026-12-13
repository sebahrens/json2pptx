package template

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A title block at the left with the body beside it is a side title whatever
// its height (MS Atlas: 29% wide, 36% tall; go-slide-creator-95zdz).
func TestAnnotateTitleBesideAtlasShape(t *testing.T) {
	const w, h = 12192000, 6858000
	const in = 914400
	title := types.BoundingBox{X: 887000, Y: 2350000, Width: 3500000, Height: 2460000}
	body := types.BoundingBox{X: 5120000, Y: 800000, Width: 6300000, Height: 5230000}
	layouts := []types.LayoutMetadata{
		{ID: "slideLayout2", Name: "Title and Content", CanonicalType: types.CanonicalLayoutOneContent, CanonicalConfidence: 0.95,
			Placeholders: []types.PlaceholderInfo{
				{Type: types.PlaceholderTitle, Bounds: title},
				{Type: types.PlaceholderBody, Bounds: body},
			}},
		{ID: "slideLayout6", Name: "Title Only", Placeholders: []types.PlaceholderInfo{
			{Type: types.PlaceholderTitle, Bounds: title},
		}},
		{ID: "slideLayout7", Name: "Top Title", Placeholders: []types.PlaceholderInfo{
			{Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: in, Y: in / 2, Width: 10 * in, Height: in}},
		}},
	}
	if ClassifyTitle(title, w, h) != TitleEdgeTop {
		t.Fatal("precondition: the box alone must call this title a top band")
	}
	AnnotateTitleBeside(layouts, w, h)
	for _, i := range []int{0, 1} {
		if edge := LayoutTitleEdge(&layouts[i], layouts[i].Placeholders[0].Bounds, w, h); edge != TitleEdgeLeft {
			t.Errorf("%s: title edge = %v, want left", layouts[i].Name, edge)
		}
	}
	if edge := LayoutTitleEdge(&layouts[2], layouts[2].Placeholders[0].Bounds, w, h); edge != TitleEdgeTop {
		t.Errorf("a top-band title was reclassified: %v", edge)
	}

	// The content frame is the column beside the title, from the top margin.
	ref := ChromeReferenceLayout(layouts)
	frame := ResolveChromeFrame(&layouts[1], ref, w, h, false, false)
	if frame.Content.X < title.X+title.Width || frame.Content.Y > h/10 || frame.Content.CY < h/2 {
		t.Errorf("Title Only content frame %+v is not the body column beside the title", frame.Content)
	}
}

// A title-only layout's content column ends at the title's right edge when the
// One Content body shares both of the title's edges and the mirrored margin
// would run well past them (MS Facet: artwork in the right third;
// go-slide-creator-mjyw4). A symmetric template is unchanged.
func TestTitleColumnCapStopsBeforeRightArtwork(t *testing.T) {
	const w, h = 12192000, 6858000
	build := func(bodyRight int64) []types.LayoutMetadata {
		title := types.BoundingBox{X: 677334, Y: 609600, Width: 8596668, Height: 1320800}
		return []types.LayoutMetadata{
			{ID: "slideLayout2", Name: "Title and Content", CanonicalType: types.CanonicalLayoutOneContent, CanonicalConfidence: 0.95,
				Placeholders: []types.PlaceholderInfo{
					{Type: types.PlaceholderTitle, Bounds: title},
					{Type: types.PlaceholderBody, Bounds: types.BoundingBox{X: 677334, Y: 2160000, Width: bodyRight - 677334, Height: 3960000}},
				}},
			{ID: "slideLayout6", Name: "Title Only", Placeholders: []types.PlaceholderInfo{{Type: types.PlaceholderTitle, Bounds: title}}},
		}
	}
	layouts := build(9274002)
	AnnotateTitleBeside(layouts, w, h)
	frame := ResolveChromeFrame(&layouts[1], ChromeReferenceLayout(layouts), w, h, true, false)
	if right := frame.Content.X + frame.Content.CX; right != 9274002 {
		t.Errorf("content right edge = %d, want the title's right edge 9274002", right)
	}

	// Body wider than the title: the mirrored margin stays.
	layouts = build(11514666)
	AnnotateTitleBeside(layouts, w, h)
	if layouts[1].TitleColumnCap != 0 {
		t.Errorf("cap %d set although the body runs to the mirrored margin", layouts[1].TitleColumnCap)
	}
}
