package template

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func TestLiftedTitleBounds(t *testing.T) {
	layouts := []types.LayoutMetadata{{ID: "slideLayout1", SlideHeight: 5_670_000}}
	low := types.BoundingBox{X: 10, Y: 1_384_000, Width: 100, Height: 950_000}
	got, ok := liftedTitleBounds(low, layouts, "slideLayout1")
	if !ok || got.Y != 5_670_000*liftedTitleTopPct/100 || got.Height != low.Height {
		t.Errorf("low title = %+v, %v; want it lifted to %d%%", got, ok, liftedTitleTopPct)
	}
	high := types.BoundingBox{Y: 300_000, Width: 100, Height: 950_000}
	if _, ok := liftedTitleBounds(high, layouts, "slideLayout1"); ok {
		t.Error("a title near the top must stay")
	}

	xml := `<p:sp><p:nvPr><p:ph type="title"/></p:nvPr><p:spPr><a:xfrm><a:off x="10" y="1384000"/><a:ext cx="100" cy="950000"/></a:xfrm></p:spPr></p:sp>`
	moved, ok := moveTitle([]byte(xml), got)
	if !ok || !strings.Contains(string(moved), `<a:off x="10" y="283500"/>`) {
		t.Errorf("moveTitle = %s, %v", moved, ok)
	}
	if _, ok := moveTitle([]byte(`<p:sp><p:ph type="title"/></p:sp>`), got); ok {
		t.Error("a title with no transform of its own cannot be moved")
	}
}
