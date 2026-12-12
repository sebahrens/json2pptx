package gridgeom

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A synthesized Blank + Title layout inherits a title that starts after the
// template's logo (3.3in). Its content zone spans the template's body column,
// not the half slide mirrored around that title (go-slide-creator-nlm6u).
func TestTitleOnlyZoneSpansTheTemplateBodyColumn(t *testing.T) {
	const sw, sh int64 = 12192000, 6858000
	ph := func(id string, typ types.PlaceholderType, x, y, w, h int64) types.PlaceholderInfo {
		return types.PlaceholderInfo{ID: id, Type: typ, Bounds: types.BoundingBox{X: x, Y: y, Width: w, Height: h}}
	}
	layouts := []types.LayoutMetadata{
		{ID: "slideLayout27", CanonicalType: types.CanonicalLayoutOneContent, Placeholders: []types.PlaceholderInfo{
			ph("title", types.PlaceholderTitle, 3019084, 501650, 8334715, 806645),
			ph("body", types.PlaceholderBody, 417000, 1800000, 10935000, 4300000),
		}},
		{ID: "slideLayout40", Placeholders: []types.PlaceholderInfo{
			ph("title", types.PlaceholderTitle, 3019084, 501650, 8334715, 806645),
		}},
	}
	template.AnnotateBodySpan(layouts)

	zone := ContentZoneFromLayout(&layouts[1], sw, sh)
	if zone == nil {
		t.Fatal("no zone for the title-only layout")
	}
	if zone.LeftMargin != 417000 || zone.RightEdge != 417000+10935000 {
		t.Errorf("zone spans [%d,%d], want the body column [417000,%d]", zone.LeftMargin, zone.RightEdge, 417000+10935000)
	}

	// The same layout on a template that carries no body span keeps the
	// title-derived column (unchanged behaviour).
	plain := layouts[1]
	plain.BodySpanLeft, plain.BodySpanRight = 0, 0
	zone = ContentZoneFromLayout(&plain, sw, sh)
	if zone.LeftMargin != 3019084 {
		t.Errorf("unannotated zone left = %d, want the title's 3019084", zone.LeftMargin)
	}
}
