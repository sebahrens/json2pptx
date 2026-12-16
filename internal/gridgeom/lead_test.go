package gridgeom

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/types"
)

func leadTestLayouts(withSubtitleBox bool) []types.LayoutMetadata {
	phs := []types.PlaceholderInfo{
		{ID: "title", Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 600000, Y: 400000, Width: 10900000, Height: 900000}},
		{ID: "body", Type: types.PlaceholderBody, Bounds: types.BoundingBox{X: 600000, Y: 1500000, Width: 10900000, Height: 4300000}},
	}
	if withSubtitleBox {
		phs = append(phs, types.PlaceholderInfo{ID: "subtitle", Type: types.PlaceholderSubtitle, Bounds: types.BoundingBox{X: 600000, Y: 1300000, Width: 10900000, Height: 300000}})
	}
	return []types.LayoutMetadata{{ID: "slideLayout2", Name: "Content", Placeholders: phs}}
}

func leadTestGeometry(titleBottom, contentTop int64) GridGeometry {
	return GridGeometry{LayoutID: "slideLayout2", Zone: &shapegrid.ContentZone{
		TitleBottom: titleBottom, ContentTop: contentTop, BodyTop: 1500000, FooterTop: 6300000,
		LeftMargin: 600000, RightEdge: 11500000, TextLeft: 690000, SlideWidth: 12192000, SlideHeight: 6858000,
	}}
}

// The lead line hangs under the title text; the zone gives up height only when
// the template leaves less room than the line needs (go-slide-creator-f99vp).
func TestReserveLead(t *testing.T) {
	slide := deckinput.SlideInput{LayoutID: "slideLayout2", Subtitle: "Group revenue by quarter, FY25"}
	layouts := leadTestLayouts(false)

	// Room above the body: the line sits under the title, the zone is untouched.
	roomy := ReserveLead(leadTestGeometry(800000, 1500000), slide, layouts)
	if roomy.Lead == nil {
		t.Fatal("no lead rect")
	}
	if roomy.Lead.Y <= 800000 || roomy.Lead.X != 690000 {
		t.Errorf("lead rect = %+v, want under the title bottom and at the text edge", *roomy.Lead)
	}
	if roomy.Zone.TitleBottom != 800000 || roomy.Zone.ContentTop != 1500000 {
		t.Errorf("zone moved though the template leaves room: %+v", *roomy.Zone)
	}

	// Body right under the title: the body starts below the line.
	tight := ReserveLead(leadTestGeometry(1300000, 1400000), slide, layouts)
	if tight.Lead == nil {
		t.Fatal("no lead rect")
	}
	if bottom := tight.Lead.Y + tight.Lead.CY; tight.Zone.ContentTop < bottom || tight.Zone.TitleBottom+9*types.EMUPerPoint < bottom {
		t.Errorf("the body (content top %d, title bottom %d) overlaps the line ending at %d", tight.Zone.ContentTop, tight.Zone.TitleBottom, bottom)
	}
	if tight.Zone.BodyTop < tight.Lead.Y+tight.Lead.CY {
		t.Errorf("body top %d is inside the line", tight.Zone.BodyTop)
	}

	// A layout with a subtitle box takes the line there: nothing is reserved.
	boxed := ReserveLead(leadTestGeometry(800000, 1500000), slide, leadTestLayouts(true))
	if boxed.Lead != nil {
		t.Errorf("a layout with a subtitle box reserved a drawn line: %+v", *boxed.Lead)
	}
	// No subtitle: nothing changes.
	if got := ReserveLead(leadTestGeometry(800000, 1500000), deckinput.SlideInput{LayoutID: "slideLayout2"}, layouts); got.Lead != nil {
		t.Errorf("lead reserved without a subtitle")
	}
}
