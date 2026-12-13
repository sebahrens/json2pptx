package generator

import (
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/template"
)

// The canvas under a slide's body is the page the layout draws, unless the
// slide has a scrim panel there: then it is the panel's colour
// (go-slide-creator-hnp68). These helpers give native diagrams and the takeaway
// the same canvas the exhibits were resolved against.

// scrimCanvasHex is the panel colour under the body of slide slideNum, and
// whether the slide has a body panel.
func (ctx *singlePassContext) scrimCanvasHex(slideNum int) (string, bool) {
	scrim, ok := ctx.contentScrimForSlide(slideNum)
	if !ok || !scrim.Body {
		return "", false
	}
	return scrim.Hex, true
}

// slideCanvasHex is layoutCanvasHex for a numbered slide: the panel colour when
// the slide has a body panel, else the layout's solid background.
func (ctx *singlePassContext) slideCanvasHex(slideNum int, layoutID string) (string, bool) {
	if hex, ok := ctx.scrimCanvasHex(slideNum); ok {
		return hex, true
	}
	return ctx.layoutCanvasHex(layoutID)
}

// takeawayInkForSlide is takeawayInkForLayout for a numbered slide: ink that
// reads on the panel colour when the slide has a body panel.
func (ctx *singlePassContext) takeawayInkForSlide(slideNum int, layoutID string) string {
	hex, ok := ctx.scrimCanvasHex(slideNum)
	if !ok {
		return ctx.takeawayInkForLayout(layoutID)
	}
	themeColors := ctx.themeForLayout(layoutID).colors
	inkHex := resolveSchemeColorToHex(patterns.TakeawayInk, themeColors)
	return chromeColorVerdict(hex, inkHex, themeColors, 0).hex
}

// darkCanvasForSlide is darkCanvasForLayout for a numbered slide: the dark-page
// rules are those of the panel colour when the slide has a body panel (a light
// panel on a dark photograph is a light page), else the layout's.
func (ctx *singlePassContext) darkCanvasForSlide(slideNum int) *patterns.DarkCanvas {
	layoutID := ctx.slideContentMap[slideNum].LayoutID
	hex, ok := ctx.scrimCanvasHex(slideNum)
	if !ok {
		return ctx.darkCanvasForLayout(layoutID)
	}
	key := layoutID + "\x00scrim:" + hex
	if ctx.darkCanvasCache == nil {
		ctx.darkCanvasCache = map[string]*patterns.DarkCanvas{}
	}
	if d, cached := ctx.darkCanvasCache[key]; cached {
		return d
	}
	var dark *patterns.DarkCanvas
	if layoutData, err := ctx.readLayoutFile(layoutID); err == nil {
		colors := ctx.themeForLayout(layoutID).colors
		if d, ok := patterns.NewDarkCanvas(colors, template.EffectiveColorMap(layoutData, ctx.masterXMLForLayout(layoutID)), hex); ok {
			dark = d
		}
	}
	ctx.darkCanvasCache[key] = dark
	return dark
}
