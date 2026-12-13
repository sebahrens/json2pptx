package generator

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

const scrimTestSlide = `<p:sld xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"><p:cSld><p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/><p:sp><p:nvSpPr><p:cNvPr id="2" name="Title 1"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr/></p:sp></p:spTree></p:cSld></p:sld>`

func scrimTestContext(busy bool, art []types.DecorRegion) *singlePassContext {
	ctx := newSinglePassContext("", nil, nil, true, nil)
	ctx.slideWidth, ctx.slideHeight = 12192000, 6858000
	ctx.profile = &template.TemplateProfile{SlideWidth: 12192000, SlideHeight: 6858000, Layouts: []types.LayoutMetadata{{
		ID: "slideLayout5", Name: "Blank + Title", Tags: []string{"blank-title"}, BusyBackground: busy, ArtRegions: art,
		BackgroundHex: "#F4F1EA",
		Placeholders: []types.PlaceholderInfo{
			{ID: "title", Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 600000, Y: 300000, Width: 9000000, Height: 800000}},
			{ID: "body", Type: types.PlaceholderBody, Bounds: types.BoundingBox{X: 600000, Y: 1400000, Width: 10900000, Height: 4400000}},
		},
	}}}
	ctx.slideContentMap = map[int]SlideSpec{1: {LayoutID: "slideLayout5"}}
	return ctx
}

var scrimTestSpread = []types.DecorRegion{
	{Source: "layout", X: 3000000, Y: 1400000, Width: 1200000, Height: 4000000},
	{Source: "layout", X: 6500000, Y: 1400000, Width: 1200000, Height: 4000000},
	{Source: "layout", X: 9500000, Y: 1400000, Width: 1200000, Height: 4000000},
}

// A busy layout with no free rectangle gets a panel in the page colour behind
// the content, below every shape of the slide, and the deck-level finding drops
// to info (go-slide-creator-hnp68).
func TestContentScrimDrawnOnBusyLayoutWithNoFreeRectangle(t *testing.T) {
	ctx := scrimTestContext(true, scrimTestSpread)
	out, err := ctx.insertContentScrim(1, []byte(scrimTestSlide))
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if !strings.Contains(s, "F4F1EA") || !strings.Contains(s, `<a:alpha val="88000"/>`) {
		t.Errorf("panel fill is not the page colour at 88%%: %s", s)
	}
	if strings.Index(s, "F4F1EA") > strings.Index(s, `name="Title 1"`) {
		t.Error("the panel must sit below the slide's own shapes")
	}
	ctx.reportBusyBackground(1)
	if len(ctx.fitFindings) != 1 || ctx.fitFindings[0].Action != "info" || !strings.Contains(ctx.fitFindings[0].Message, "content sits on a scrim over background artwork") {
		t.Fatalf("findings = %+v, want one info finding about the scrim", ctx.fitFindings)
	}
}

func TestContentScrimAbsentOnPlainLayoutAndWhenTheCarveQualifies(t *testing.T) {
	for name, ctx := range map[string]*singlePassContext{
		"plain layout":    scrimTestContext(false, nil),
		"carve qualifies": scrimTestContext(true, []types.DecorRegion{{Source: "layout", X: 9300000, Y: 2800000, Width: 2800000, Height: 3000000}}),
	} {
		out, err := ctx.insertContentScrim(1, []byte(scrimTestSlide))
		if err != nil {
			t.Fatal(err)
		}
		if string(out) != scrimTestSlide {
			t.Errorf("%s: slide changed, want no panel", name)
		}
	}
}

// A slide that fell back to the full frame draws the panel instead of a carve.
func TestContentScrimDrawnForFullFrameFallback(t *testing.T) {
	ctx := scrimTestContext(true, []types.DecorRegion{{Source: "layout", X: 9300000, Y: 2800000, Width: 2800000, Height: 3000000}})
	spec := ctx.slideContentMap[1]
	spec.FullFrame = true
	ctx.slideContentMap[1] = spec
	out, err := ctx.insertContentScrim(1, []byte(scrimTestSlide))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "F4F1EA") {
		t.Error("full-frame fallback should draw the panel")
	}
}
