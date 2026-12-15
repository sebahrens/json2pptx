package generator

import (
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/internal/utils"
	"github.com/sebahrens/json2pptx/svggen"
)

// Text the engine adds on top of layout artwork (go-slide-creator-0mosv).
//
// A layout that draws its picture as a group of shapes (a blip rectangle under
// a white frame) has no <p:bg> and no direct full-bleed shape, so the page
// colour the contrast pass judges against is white while the text sits on the
// picture; a layout whose <p:bg> is a picture leaves the canvas unknown, and
// text on it was left as authored. layoutArtForLayout resolves what is actually drawn under a text
// frame; a shape added to the slide (an eyebrow, a sticker, a tracker) is then
// judged against it like text over an authored photo.

// layoutArtForLayout is the flattened artwork of a layout, nil when it paints
// nothing the page colour does not describe (no slide-covering group of
// shapes, no picture or gradient background).
func (ctx *singlePassContext) layoutArtForLayout(layoutID string) *template.LayoutArt {
	if art, ok := ctx.layoutArtCache[layoutID]; ok {
		return art
	}
	if ctx.layoutArtCache == nil {
		ctx.layoutArtCache = map[string]*template.LayoutArt{}
	}
	var art *template.LayoutArt
	if layoutData, err := ctx.readLayoutFile(layoutID); err == nil {
		read := func(p string) ([]byte, error) { return utils.ReadFileFromZipIndex(ctx.templateIndex, p) }
		art = template.NewLayoutArt(layoutData, ctx.masterXMLForLayout(layoutID), LayoutPath(layoutID), ctx.masterPathForLayout(layoutID), read, ctx.themeForLayout(layoutID).colors, ctx.slideWidth, ctx.slideHeight)
		if !art.HasArt() {
			art = nil
		}
	}
	ctx.layoutArtCache[layoutID] = art
	return art
}

// judgeTextOverLayoutArt adds to judged (and excluded) every slide-added text
// shape whose frame lies on layout artwork the page colour does not describe:
// the shape is judged against the artwork's mean colour. Placeholders are the
// template's own text on its own artwork and are left alone.
func (ctx *singlePassContext) judgeTextOverLayoutArt(slide *slideXML, layoutID string, slideNum int, excluded map[int]bool, judged map[int]svggen.Color) {
	art := ctx.layoutArtForLayout(layoutID)
	if art == nil {
		return
	}
	shapes := slide.CommonSlideData.ShapeTree.Shapes
	colors := ctx.themeForLayout(layoutID).colors
	for i := range shapes {
		shape := &shapes[i]
		if excluded[i] || !shapeHasText(shape) {
			continue
		}
		if shape.NonVisualProperties.NvPr.Placeholder != nil {
			ctx.judgePlaceholderOverArt(art, shape, i, layoutID, slideNum, colors, excluded, judged)
			continue
		}
		if shape.ShapeProperties.Transform == nil {
			continue
		}
		t := shape.ShapeProperties.Transform
		tone, ok := art.ToneUnder(t.Offset.X, t.Offset.Y, t.Extent.CX, t.Extent.CY)
		if !ok || !artToneReadable(tone, colors) {
			continue
		}
		judged[i] = tone.Mean
		excluded[i] = true
	}
}

// judgePlaceholderOverArt judges a placeholder's own text against the layout
// artwork under its frame instead of the page colour, which a layout that
// draws a photo behind its title does not describe (go-slide-creator-xznqg):
// white-on-sky is legible, and was recoloured grey because the frame was
// measured against white. The ink the template chose is kept when it reads
// across the artwork and repaired against it when it does not; a frame whose
// artwork no ink reads across is left alone, never judged against the page.
func (ctx *singlePassContext) judgePlaceholderOverArt(art *template.LayoutArt, shape *shapeXML, index int, layoutID string, slideNum int, colors []types.ThemeColor, excluded map[int]bool, judged map[int]svggen.Color) {
	b := getPlaceholderBounds(shape, nil)
	if b.Width <= 0 || b.Height <= 0 {
		if layout := ctx.profile.Layout(layoutID); layout != nil {
			name := shape.NonVisualProperties.ConnectionNonVisual.Name
			for _, m := range layout.Placeholders {
				if m.ID == name {
					b = m.Bounds
					break
				}
			}
		}
	}
	tone, ok := art.ToneUnder(b.X, b.Y, b.Width, b.Height)
	if !ok {
		return
	}
	excluded[index] = true
	if !artToneReadable(tone, colors) {
		return
	}
	judged[index] = tone.Mean
	if ctx.pictureInk == nil {
		ctx.pictureInk = map[int]map[int]*inkRegion{}
	}
	if ctx.pictureInk[slideNum] == nil {
		ctx.pictureInk[slideNum] = map[int]*inkRegion{}
	}
	ctx.pictureInk[slideNum][index] = &inkRegion{imageRegion: imageRegion{Mean: tone.Mean, DarkLum: tone.DarkLum, LightLum: tone.LightLum}, templateOwn: true}
}

// fixGridTextOverLayoutArt repairs the text of shape-grid cells that have no
// fill of their own and sit on layout artwork (a picture background). The
// slide's canvas is unknown there, so the main grid pass left them alone; each
// is judged against the artwork under its own frame. It returns the cells'
// swaps, stamped with their shape-grid path.
func (ctx *singlePassContext) fixGridTextOverLayoutArt(shapes [][]byte, layoutID string, slideIndex int) []ContrastSwap {
	art := ctx.layoutArtForLayout(layoutID)
	if art == nil {
		return nil
	}
	theme := ctx.themeForLayout(layoutID)
	var swaps []ContrastSwap
	for i, shape := range shapes {
		if extractShapeFillHex(shape, theme.colors, canvasOf("")) != "" {
			continue // its own fill is the canvas the main pass judged it on
		}
		r, ok := parseBandRect(bandXfrmRE, string(shape))
		if !ok || !shapeXMLHasText(shape) {
			continue
		}
		tone, ok := art.ToneUnder(r.x, r.y, r.cx, r.cy)
		if !ok || !artToneReadable(tone, theme.colors) {
			continue
		}
		fixed, cell := fixShapeXMLContrast(shape, theme.colors, theme.whiteTextSafeHex, canvasOf(tone.Mean.Hex()))
		if len(cell) == 0 {
			continue
		}
		shapes[i] = fixed
		annotateContrastSwaps(cell, slideIndex, slidepath.Join(slidepath.ShapeGrid(slideIndex), fmt.Sprintf("shapes/%d", i)), "shape_grid")
		swaps = append(swaps, cell...)
	}
	return swaps
}

// artToneReadable reports whether one theme ink reads across the whole of what
// the artwork shows under a frame, not only against its mean: a frame spanning
// the dark and the light end of a gradient has a mean no ink reads on. When none
// does the tone is as good as unknown, and the frame keeps the judgement it had
// before layout artwork was consulted.
func artToneReadable(tone template.ArtTone, colors []types.ThemeColor) bool {
	region := imageRegion{Mean: tone.Mean, DarkLum: tone.DarkLum, LightLum: tone.LightLum}
	return inkReadsAcross(pickThemeTextColor(tone.Mean, colors, svggen.WCAGAANormal).Color, region)
}

// shapeXMLHasText reports whether a raw shape carries visible text.
func shapeXMLHasText(shape []byte) bool {
	return strings.Contains(shapeTextBody(shape), "<a:t>")
}
