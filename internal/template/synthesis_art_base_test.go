package template

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A blank-only template whose primary master is covered in swatches across the
// content area takes a plain blank layout of another master as the synthesis
// base (go-slide-creator-5mt22).
func TestLayoutBasePrefersPlainLayoutOverArtworkOnPrimaryMaster(t *testing.T) {
	const w, h = int64(12192000), int64(6858000)
	var swatches []types.DecorRegion
	for row := int64(0); row < 2; row++ {
		for col := int64(0); col < 6; col++ {
			swatches = append(swatches, types.DecorRegion{Source: "layout", X: 900000 + col*1700000, Y: 870000 + row*2100000, Width: 1216000, Height: 914000})
		}
	}
	layouts := []types.LayoutMetadata{
		{ID: "slideLayout1", DecorRegions: swatches},
		{ID: "slideLayout2", MasterPath: "ppt/slideMasters/slideMaster2.xml", DecorRegions: []types.DecorRegion{
			{Source: "master", Name: "header band", X: 0, Y: 0, Width: w, Height: 500000},
			{Source: "master", Name: "logo", X: 11000000, Y: 6000000, Width: 800000, Height: 600000},
		}},
	}
	if got := layoutBase(layouts, w, h); got != 1 {
		t.Errorf("base = layout %d, want the plain layout of the other master", got)
	}

	// With no artwork across the content area the primary master still wins.
	layouts[0].DecorRegions = []types.DecorRegion{{Source: "master", Name: "logo", X: 11000000, Y: 6000000, Width: 800000, Height: 600000}}
	if got := layoutBase(layouts, w, h); got != 0 {
		t.Errorf("base = layout %d, want the primary master's layout", got)
	}
}

// A column of many speck-sized shapes is one piece of artwork: the synthesized
// subtitle takes the same clear span as the title (go-slide-creator-p9tp5).
func TestSideSpeckClusterClearsTitleAndSubtitle(t *testing.T) {
	const w, h = int64(10080625), int64(5670550)
	var helix []types.DecorRegion
	for i := int64(0); i < 54; i++ {
		helix = append(helix, types.DecorRegion{Source: "layout", X: 420000 + (i%3)*400000, Y: i * 100000, Width: 180000, Height: 180000})
	}
	decor := withSideSpeckClusters(helix, w, h)
	if len(decor) != len(helix)+1 {
		t.Fatalf("clusters added = %d, want 1", len(decor)-len(helix))
	}
	box := types.BoundingBox{X: w * 6 / 100, Y: h * 26 / 100, Width: w - 2*(w*6/100), Height: h * 14 / 100}
	cleared := clearTitleOfArt(box, decor, w, h)
	if cleared.X <= 420000+2*400000+180000 {
		t.Errorf("box starts at %d, still on the column", cleared.X)
	}
	if got := clearTitleOfArt(box, helix, w, h); got != box {
		t.Logf("without the cluster the box already moved: %+v", got)
	}
	// Few specks are not a cluster.
	if got := withSideSpeckClusters(helix[:5], w, h); len(got) != 5 {
		t.Errorf("5 specks made a cluster")
	}
}
