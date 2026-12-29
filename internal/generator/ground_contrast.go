package generator

import (
	"bytes"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/internal/utils"
	"github.com/sebahrens/json2pptx/svggen"
)

// Text ink against the painted ground (go-slide-creator-v577l). The page
// colour says nothing about a gradient shape, a title band or a side rail; the
// passes below judge a text frame against template.Ground wherever that differs
// from the page, and leave everything else to the page-colour passes.

// Within these ratios of the page colour a ground is the page: the typical
// colour, and its darkest and lightest tenth (a faint decoration).
const (
	groundSameAsPage  = 1.15
	groundSmallMark   = 1.5
	groundUniformSpan = 1.25
)

// groundForLayout is the composited ground of a layout, nil when unreadable.
func (ctx *singlePassContext) groundForLayout(layoutID string) *template.Ground {
	if g, ok := ctx.groundCache[layoutID]; ok {
		return g
	}
	if ctx.groundCache == nil {
		ctx.groundCache = map[string]*template.Ground{}
	}
	var g *template.Ground
	if layoutData, err := ctx.readLayoutFile(layoutID); err == nil {
		var read func(string) ([]byte, error)
		if ctx.templateIndex != nil {
			read = func(p string) ([]byte, error) { return utils.ReadFileFromZipIndex(ctx.templateIndex, p) }
		}
		g = template.NewGround(layoutData, ctx.masterXMLForLayout(layoutID), LayoutPath(layoutID), ctx.masterPathForLayout(layoutID), read, ctx.themeForLayout(layoutID).colors, ctx.slideWidth, ctx.slideHeight)
	}
	ctx.groundCache[layoutID] = g
	return g
}

// groundDiffers reports whether the ground under a frame is something the page
// colour ("" when unknown) does not describe.
func groundDiffers(tone template.GroundTone, pageHex string) bool {
	page, err := svggen.ParseColor(pageHex)
	if pageHex == "" || err != nil {
		return true
	}
	l := page.Luminance()
	return contrastOfLuminances(l, tone.Color.Luminance()) > groundSameAsPage ||
		contrastOfLuminances(l, tone.Dark) > groundSmallMark ||
		contrastOfLuminances(l, tone.Light) > groundSmallMark
}

// judgeTextOnGround adds to judged (and excluded) every unfilled text shape,
// placeholder or slide-added, whose ground is not the page colour. The
// template's ink is kept while it reads there.
func (ctx *singlePassContext) judgeTextOnGround(slide *slideXML, spec SlideSpec, slideNum int, pageHex string, styles *template.InheritedTextStyles, excluded map[int]bool, judged map[int]svggen.Color) (grounded map[int]bool) {
	grounded = map[int]bool{}
	ground := ctx.groundForLayout(spec.LayoutID)
	if ground == nil {
		return grounded
	}
	theme := ctx.themeForLayout(spec.LayoutID)
	shapes := slide.CommonSlideData.ShapeTree.Shapes
	for i := range shapes {
		shape := &shapes[i]
		if excluded[i] || !shapeHasText(shape) {
			continue
		}
		ph := shape.NonVisualProperties.NvPr.Placeholder
		// The placeholder's own fill is what its text sits on; a band or
		// gradient drawn behind it is part of the ground.
		if ph != nil && styles != nil && (layoutPlaceholderOwnFill(styles, ph, theme.colors, pageHex, nil) != "" || layoutPlaceholderGradientFill(styles, ph)) {
			continue
		}
		b := getPlaceholderBounds(shape, nil)
		if b.Width <= 0 || b.Height <= 0 {
			if ctx.profile == nil {
				continue
			}
			if own, ok := layoutPlaceholderFrame(ctx.profile.Layout(spec.LayoutID), shape.NonVisualProperties.ConnectionNonVisual.Name); ok {
				b = own
			}
		}
		tone, ok := ground.Under(b.X, b.Y, b.Width, b.Height)
		if !ok || !groundDiffers(tone, pageHex) {
			continue
		}
		judged[i], excluded[i], grounded[i] = tone.Color, true, true
		// Over a flat colour the plain AA bar applies; over a gradient or a
		// picture the template's ink is kept while it is near it.
		if contrastOfLuminances(tone.Dark, tone.Light) <= groundUniformSpan {
			continue
		}
		if ctx.pictureInk == nil {
			ctx.pictureInk = map[int]map[int]*inkRegion{}
		}
		if ctx.pictureInk[slideNum] == nil {
			ctx.pictureInk[slideNum] = map[int]*inkRegion{}
		}
		ctx.pictureInk[slideNum][i] = &inkRegion{imageRegion: imageRegion{Mean: tone.Color, DarkLum: tone.Dark, LightLum: tone.Light}, templateOwn: true}
	}
	return grounded
}

// layoutPlaceholderFrame is the frame of layout's placeholder with the given ID.
func layoutPlaceholderFrame(layout *types.LayoutMetadata, id string) (types.BoundingBox, bool) {
	if layout == nil {
		return types.BoundingBox{}, false
	}
	for _, m := range layout.Placeholders {
		if m.ID == id {
			return m.Bounds, true
		}
	}
	return types.BoundingBox{}, false
}

// fixGridTextOnGround repairs the text of unfilled grid cells whose ground is
// not the colour the grid pass judged them on. original is the list before that
// pass; a repaired cell replaces its result and its swaps.
func (ctx *singlePassContext) fixGridTextOnGround(original, shapes [][]byte, swaps []ContrastSwap, spec SlideSpec, slideIndex int, canvasHex string) ([][]byte, []ContrastSwap) {
	ground := ctx.groundForLayout(spec.LayoutID)
	if ground == nil || spec.Background != nil {
		return shapes, swaps
	}
	theme := ctx.themeForLayout(spec.LayoutID)
	out := shapes
	cloned := false
	for i, shape := range original {
		if hasOpaqueFill(shape, theme.colors) || !shapeXMLHasText(shape) {
			continue
		}
		r, ok := parseBandRect(bandXfrmRE, string(shape))
		if !ok {
			continue
		}
		tone, ok := ground.Under(r.x, r.y, r.cx, r.cy)
		if !ok || !groundDiffers(tone, canvasHex) {
			continue
		}
		fixed, cell := fixShapeXMLContrast(shape, theme.colors, theme.whiteTextSafeHex, canvasOf(tone.Color.Hex()))
		if !cloned {
			out, cloned = slices.Clone(shapes), true
		}
		out[i] = fixed
		path := slidepath.Join(slidepath.ShapeGrid(slideIndex), fmt.Sprintf("shapes/%d", i))
		swaps = slices.DeleteFunc(swaps, func(s ContrastSwap) bool { return s.Cells <= 1 && strings.TrimSuffix(s.Path, "/") == path })
		annotateContrastSwaps(cell, slideIndex, path, "shape_grid")
		swaps = append(swaps, cell...)
	}
	return out, swaps
}

// fixGridTextOnPanels repairs the text of unfilled grid cells drawn over an
// earlier filled shape of the same grid: a step row's words sit in their own
// text box on top of the row's panel, so neither the page nor the ground under
// the slide is what they are read against (go-slide-creator-dqtmb). The panel
// is blended over that ground when it is translucent. original, shapes and
// swaps are as in fixGridTextOnGround.
func (ctx *singlePassContext) fixGridTextOnPanels(original, shapes [][]byte, swaps []ContrastSwap, spec SlideSpec, slideIndex int, canvasHex string) ([][]byte, []ContrastSwap) {
	theme := ctx.themeForLayout(spec.LayoutID)
	var ground *template.Ground
	if spec.Background == nil {
		ground = ctx.groundForLayout(spec.LayoutID)
	}
	return repairTextOnPanels(original, shapes, swaps, theme.colors, theme.whiteTextSafeHex, ground, slideIndex, canvasHex)
}

// repairTextOnPanels is fixGridTextOnPanels for a stated theme and ground, so
// validate predicts the repair generation makes (PredictCompiledGridContrast).
func repairTextOnPanels(original, shapes [][]byte, swaps []ContrastSwap, colors []types.ThemeColor, whiteTextSafeHex map[string]bool, ground *template.Ground, slideIndex int, canvasHex string) ([][]byte, []ContrastSwap) {
	out := shapes
	cloned := false
	for i, shape := range original {
		if !shapeXMLHasText(shape) || extractShapeFillHex(shape, colors, canvasOf("#000000")) != "" {
			continue
		}
		panelHex := panelUnder(original[:i], shape, colors, ground, canvasHex)
		if panelHex == "" {
			continue
		}
		fixed, cell := fixShapeXMLContrast(shape, colors, whiteTextSafeHex, canvasOf(panelHex))
		if !cloned {
			out, cloned = slices.Clone(shapes), true
		}
		out[i] = fixed
		path := slidepath.Join(slidepath.ShapeGrid(slideIndex), fmt.Sprintf("shapes/%d", i))
		swaps = slices.DeleteFunc(swaps, func(s ContrastSwap) bool { return s.Cells <= 1 && strings.TrimSuffix(s.Path, "/") == path })
		annotateContrastSwaps(cell, slideIndex, path, "shape_grid")
		swaps = append(swaps, cell...)
	}
	return out, swaps
}

// panelUnder is the colour of the topmost filled shape of below that holds the
// middle of text's frame and most of its area, "" when there is none.
func panelUnder(below [][]byte, text []byte, colors []types.ThemeColor, ground *template.Ground, canvasHex string) string {
	r, ok := parseBandRect(bandXfrmRE, string(text))
	if !ok || r.cx <= 0 || r.cy <= 0 {
		return ""
	}
	for j := len(below) - 1; j >= 0; j-- {
		p, ok := parseBandRect(bandXfrmRE, string(below[j]))
		if !ok || !p.contains(r.x+r.cx/2, r.y+r.cy/2) {
			continue
		}
		w := min(r.x+r.cx, p.x+p.cx) - max(r.x, p.x)
		h := min(r.y+r.cy, p.y+p.cy) - max(r.y, p.y)
		if float64(w)*float64(h) < 0.9*float64(r.cx)*float64(r.cy) {
			continue
		}
		under := canvasHex
		if ground != nil {
			if tone, ok := ground.Under(p.x, p.y, p.cx, p.cy); ok {
				under = tone.Color.Hex()
			}
		}
		onBlack := extractShapeFillHex(below[j], colors, canvasOf("#000000"))
		if onBlack == "" || onBlack == extractShapeFillHex(below[j], colors, canvasOf("#FFFFFF")) {
			if onBlack != "" {
				return onBlack // opaque
			}
			continue
		}
		return extractShapeFillHex(below[j], colors, canvasOf(under))
	}
	return ""
}

var groundSpRE = regexp.MustCompile(`(?s)<p:sp>.*?</p:sp>`)

// fixEngineTextOnGround repairs the text the engine draws after the slide's
// placeholders are judged (cover byline, takeaway, source note): every
// non-placeholder box without an opaque fill whose ground is not the page.
func (ctx *singlePassContext) fixEngineTextOnGround(slideNum int, slideData []byte) []byte {
	spec, ok := ctx.slideContentMap[slideNum]
	if !ok || spec.Background != nil || (spec.ContrastCheck != nil && !*spec.ContrastCheck) {
		return slideData
	}
	if _, panel := ctx.scrimCanvasHex(slideNum); panel {
		return slideData
	}
	ground := ctx.groundForLayout(spec.LayoutID)
	if ground == nil {
		return slideData
	}
	theme := ctx.themeForLayout(spec.LayoutID)
	pageHex, _ := ctx.layoutCanvasHex(spec.LayoutID)
	slideIndex := slideNum - ctx.calculateStartingSlideNum()
	var below [][]byte
	return groundSpRE.ReplaceAllFunc(slideData, func(shape []byte) []byte {
		earlier := below
		below = append(below, bytes.Clone(shape))
		// Text over a panel is read against the panel, which the grid pass
		// judged (fixGridTextOnPanels).
		if bytes.Contains(shape, []byte("<p:ph")) || hasOpaqueFill(shape, theme.colors) || !shapeXMLHasText(shape) ||
			panelUnder(earlier, shape, theme.colors, ground, pageHex) != "" {
			return shape
		}
		r, ok := parseBandRect(bandXfrmRE, string(shape))
		if !ok {
			return shape
		}
		tone, ok := ground.Under(r.x, r.y, r.cx, r.cy)
		if !ok || !groundDiffers(tone, pageHex) {
			return shape
		}
		fixed, swaps := fixShapeXMLContrast(shape, theme.colors, theme.whiteTextSafeHex, canvasOf(tone.Color.Hex()))
		annotateContrastSwaps(swaps, slideIndex, slidepath.Slide(slideIndex), "slide_text")
		ctx.contrastSwaps = append(ctx.contrastSwaps, swaps...)
		return fixed
	})
}

// hasOpaqueFill reports a shape whose own fill hides the ground: one that
// reads the same over black and over white.
func hasOpaqueFill(shape []byte, colors []types.ThemeColor) bool {
	onBlack := extractShapeFillHex(shape, colors, canvasOf("#000000"))
	return onBlack != "" && onBlack == extractShapeFillHex(shape, colors, canvasOf("#FFFFFF"))
}
