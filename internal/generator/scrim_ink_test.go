package generator

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/svggen"
)

// Ink that passes against the mean but not across the region is not kept
// (go-slide-creator-0bjr3): without the region the black run survives, with it
// the run is replaced by an ink that reads across.
func TestInkRegionReplacesInkThatOnlyPassesAgainstTheMean(t *testing.T) {
	region := imageRegion{Mean: svggen.MustParseColor("#767676"), DarkLum: 0.01, LightLum: 0.25}
	run := func(over *inkRegion) string {
		slide := bodySlide("Visible")
		slide.CommonSlideData.ShapeTree.Shapes[0].TextBody.Paragraphs[0].Runs[0].RunProperties.Inner = `<a:solidFill><a:srgbClr val="000000"/></a:solidFill>`
		enforceTextContrastOverPictures(slide, map[int]svggen.Color{0: region.Mean}, map[int]*inkRegion{0: over}, scrimTheme, 0, nil, nil)
		return slideRunFills(slide)[0]
	}
	if got := run(nil); !strings.Contains(got, `"000000"`) {
		t.Fatalf("setup: black passes against the mean and must be kept without a region, got %s", got)
	}
	got := run(&inkRegion{imageRegion: region, margin: scrimReadMargin})
	if strings.Contains(got, `"000000"`) {
		t.Errorf("black does not read across a region whose dark tenth is black: %s", got)
	}
}
