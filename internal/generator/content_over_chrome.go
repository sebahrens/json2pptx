package generator

import (
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

// chromeCrossTolerance is the crossing, on both axes, under which drawn
// content only touches chrome: 0.05in.
const chromeCrossTolerance int64 = 45720

// reportContentOverChrome measures the finished slide (go-slide-creator-jw11a):
// a drawn shape, table or picture that crosses the artwork the layout and
// master draw (a logo tab, an edge stripe, a footer or header band) or the top
// of the footer chrome is reported once, as CONTENT_OVER_CHROME, at the slide
// path with the height cap that clears it. slideData holds the slide's own
// shapes only (placeholders aside); the takeaway, source and footer shapes
// are inserted after this check.
func (ctx *singlePassContext) reportContentOverChrome(slideNum int, slideData []byte) {
	spec, ok := ctx.slideContentMap[slideNum]
	if !ok || ctx.profile == nil || ctx.slideWidth <= 0 || ctx.slideHeight <= 0 {
		return
	}
	layout := ctx.profile.Layout(spec.LayoutID)
	if layout == nil {
		return
	}
	drawn, err := parseFooterObstacles(slideData, ctx.slideWidth, ctx.slideHeight)
	drawn = withoutFooterRules(drawn)
	// Text in placeholders with a frame of their own (a title running under the
	// logo, a body over a tile edge) is judged like any other drawn text
	// (go-slide-creator-ey0g9). A placeholder still in the frame its layout
	// gives it is the template designer's own placement, on the designer's own
	// artwork, and is not judged; only a frame the engine moved or resized is.
	drawn = append(drawn, withoutLayoutFramedPlaceholders(placeholderTextObstacles(slideData, true), layout)...)
	if err != nil || len(drawn) == 0 {
		return
	}
	// A slide built over a full-bleed picture (an image hero) places its text
	// and scrims on the photo, chrome included.
	if ctx.pictureCoversFooterBand(slideNum) || hasFullBleedPicture(drawn, ctx.slideWidth*ctx.slideHeight) {
		return
	}
	art := withoutFooterRules(ctx.footerObstaclesForLayout(spec.LayoutID))
	frame := ctx.chromeFrameForSlide(slideNum)

	worst := ctx.worstChromeCrossing(drawn, art, frame)
	if worst == nil {
		return
	}
	pct := 0
	if worst.limit > 0 && frame.Content.Bottom() > worst.limit {
		pct = recommendedHeightCapPct(worst.limit, frame.Content.Y, frame.Content.CY)
	}
	idx := slideNum - ctx.calculateStartingSlideNum()
	ctx.emitFitFinding(patterns.ContentOverChrome(fmt.Sprintf("/slides/%d", idx), idx+1, worst.shape, worst.chrome,
		float64(worst.overlap)/types.EMUPerInch, pct))
}

// withoutLayoutFramedPlaceholders drops placeholder text whose box is the frame
// one of the layout's placeholders declares: the same origin (within 0.02in) and
// no larger, since the engine only trims a frame to the content area.
func withoutLayoutFramedPlaceholders(obs []footerObstacle, layout *types.LayoutMetadata) []footerObstacle {
	const tol int64 = 18288
	near := func(a, b int64) bool { return a-b <= tol && b-a <= tol }
	var titleRight int64
	for _, ph := range layout.Placeholders {
		if ph.Type == types.PlaceholderTitle {
			titleRight = max(titleRight, ph.Bounds.X+ph.Bounds.Width)
		}
	}
	var out []footerObstacle
	for _, o := range obs {
		given := false
		for _, ph := range layout.Placeholders {
			b := ph.Bounds
			sameOrigin := near(o.box.Offset.X, b.X) && near(o.box.Offset.Y, b.Y) && o.box.Extent.CX <= b.Width+tol && o.box.Extent.CY <= b.Height+tol
			// A frame the engine trimmed from the top or left still lies inside
			// the layout's own frame.
			inside := o.box.Offset.X >= b.X-tol && o.box.Offset.Y >= b.Y-tol &&
				o.box.Offset.X+o.box.Extent.CX <= b.X+b.Width+tol && o.box.Offset.Y+o.box.Extent.CY <= b.Y+b.Height+tol
			// A subtitle the engine widened to its title's width stays under the
			// title, on the artwork the designer already set the title on.
			widened := near(o.box.Offset.X, b.X) && near(o.box.Offset.Y, b.Y) && o.box.Extent.CY <= b.Height+tol &&
				o.box.Offset.X+o.box.Extent.CX <= titleRight+tol
			if sameOrigin || inside || widened {
				given = true
				break
			}
		}
		if !given {
			out = append(out, o)
		}
	}
	return out
}

// reportBusyBackground reports, once per deck, a content slide on a layout
// whose artwork is spread over the page (go-slide-creator-vp9ll): no content
// frame keeps clear of it, so the slide's text and exhibits sit on art. The
// finding is CONTENT_OVER_CHROME at the deck path, naming the layout; a plain
// layout of the same template (fewer pictures, a flat background) is the fix.
func (ctx *singlePassContext) reportBusyBackground(slideNum int) {
	spec, ok := ctx.slideContentMap[slideNum]
	if !ok || ctx.profile == nil || ctx.busyBackgroundReported {
		return
	}
	layout := ctx.profile.Layout(spec.LayoutID)
	if layout == nil || !layout.BusyBackground || !template.BusyContentLayout(layout.Tags) {
		return
	}
	if ctx.slideWidth > 0 && ctx.slideHeight > 0 && ctx.chromeFrameForSlide(slideNum).ArtFree {
		return // the content frame already keeps clear of the art
	}
	ctx.busyBackgroundReported = true
	idx := slideNum - ctx.calculateStartingSlideNum()
	if scrim, ok := ctx.contentScrimForSlide(slideNum); ok && scrim.Body {
		ctx.emitFitFinding(patterns.ContentOnScrim("/slides", idx+1, layout.Name))
		return
	}
	ctx.emitFitFinding(patterns.ContentOverBusyBackground("/slides", idx+1, layout.Name))
}

// contentScrimForSlide is the scrim panel set a slide gets behind its content:
// its layout is busy and no carve of the content frame keeps clear of the art
// (template.ResolveContentScrim). A slide with a background of its own draws
// none.
func (ctx *singlePassContext) contentScrimForSlide(slideNum int) (template.ContentScrim, bool) {
	spec, ok := ctx.slideContentMap[slideNum]
	if !ok {
		return template.ContentScrim{}, false
	}
	return ctx.contentScrimForSpec(spec)
}

// contentScrimForSpec is contentScrimForSlide for a slide spec.
func (ctx *singlePassContext) contentScrimForSpec(spec SlideSpec) (template.ContentScrim, bool) {
	if ctx.profile == nil || spec.Background != nil || ctx.slideWidth <= 0 || ctx.slideHeight <= 0 {
		return template.ContentScrim{}, false
	}
	frame := ctx.chromeFrameForPlacedTakeaway(spec.LayoutID, spec.Takeaway, spec.TakeawayPlacement, spec.SourceNote != "", spec.FullFrame)
	return template.ResolveContentScrim(ctx.profile.Layout(spec.LayoutID), frame, ctx.slideWidth, ctx.slideHeight)
}

// insertContentScrim draws the content scrim: panels in the page colour behind
// the content, above the background artwork and below every placeholder, grid
// cell and picture (they go in at the start of the shape tree).
func (ctx *singlePassContext) insertContentScrim(slideNum int, slideData []byte) ([]byte, error) {
	scrim, ok := ctx.contentScrimForSlide(slideNum)
	if !ok {
		return slideData, nil
	}
	for i := len(scrim.Panels) - 1; i >= 0; i-- {
		id := pptx.NewShapeIDAllocator(slideData).Alloc()
		panel, err := shapegrid.GenerateImageOverlayXML(&shapegrid.OverlaySpec{Color: scrim.Hex, Alpha: template.ContentScrimAlpha}, id, scrim.Panels[i].Rect())
		if err != nil {
			return nil, fmt.Errorf("slide %d: content scrim: %w", slideNum, err)
		}
		slideData, err = insertRawShapes(slideData, [][]byte{panel})
		if err != nil {
			return nil, fmt.Errorf("failed to insert content scrim for slide %d: %w", slideNum, err)
		}
	}
	return slideData, nil
}

// hasFullBleedPicture reports a drawn picture covering over half the slide.
func hasFullBleedPicture(drawn []footerObstacle, slideArea int64) bool {
	for _, d := range drawn {
		if d.kind == footerArtPictureKind && d.box.Extent.CX*d.box.Extent.CY*2 > slideArea {
			return true
		}
	}
	return false
}

// chromeCrossing is one drawn shape crossing chrome.
type chromeCrossing struct {
	shape, chrome string
	overlap       int64
	limit         int64 // top of the artwork a vertical cap must clear; 0 when none
}

// worstChromeCrossing is the deepest crossing of drawn content over the
// layout's artwork or the footer band, nil when none.
func (ctx *singlePassContext) worstChromeCrossing(drawn, art []footerObstacle, frame template.ChromeFrame) *chromeCrossing {
	var worst *chromeCrossing
	consider := func(c chromeCrossing) {
		if worst == nil || c.overlap > worst.overlap {
			worst = &c
		}
	}
	for _, d := range drawn {
		if strings.HasPrefix(d.name, "Sticker") || d.name == "Eyebrow" || d.name == "Tracker" {
			continue
		}
		d.box = uprightBox(d.box)
		label := drawnLabel(d)
		for _, a := range art {
			if c, ok := ctx.artworkCrossing(d, a, label); ok {
				consider(c)
			}
		}
		if frame.HasFooter && frame.FooterTop > 0 && d.kind != footerArtPictureKind {
			bottom := d.box.Offset.Y + d.box.Extent.CY
			if over := bottom - frame.FooterTop; over > chromeCrossTolerance && d.box.Offset.Y < frame.FooterTop {
				consider(chromeCrossing{shape: label, chrome: "footer band", overlap: over, limit: frame.FooterTop})
			}
		}
	}
	return worst
}

// outlineCrossing measures drawn shape d against artwork whose ink covers only
// part of its box (a triangle, a diagonal stripe, a simple custom path): only
// the ink counts, so content that stops before the visible art raises nothing
// (go-slide-creator-mjyw4).
func outlineCrossing(d, a footerObstacle, label string) (chromeCrossing, bool) {
	if polygonCoversBox(a.outline, d.box) {
		return chromeCrossing{}, false
	}
	x0, y0 := float64(d.box.Offset.X), float64(d.box.Offset.Y)
	minX, minY, maxX, maxY, ok := clipToRect(a.outline, x0, y0, x0+float64(d.box.Extent.CX), y0+float64(d.box.Extent.CY))
	if !ok {
		return chromeCrossing{}, false
	}
	ox, oy := int64(maxX-minX), int64(maxY-minY)
	if ox <= chromeCrossTolerance || oy <= chromeCrossTolerance {
		return chromeCrossing{}, false
	}
	c := chromeCrossing{shape: label, chrome: fmt.Sprintf("artwork %q", a.name), overlap: max(ox, oy)}
	if top := int64(minY); top > d.box.Offset.Y {
		c.limit = top
	}
	return c, true
}

// artworkCrossing measures drawn shape d against one piece of layout artwork.
func (ctx *singlePassContext) artworkCrossing(d, a footerObstacle, label string) (chromeCrossing, bool) {
	a.box = uprightBox(a.box)
	if a.box.Offset.X >= ctx.slideWidth || a.box.Offset.Y >= ctx.slideHeight || a.box.Offset.X+a.box.Extent.CX <= 0 || a.box.Offset.Y+a.box.Extent.CY <= 0 {
		return chromeCrossing{}, false // off the slide: not visible
	}
	// A filled panel covering a third of the slide is the layout's
	// background, which content is meant to sit on. A picture or other art
	// that large (a wordmark photo) still counts: the true full-bleed
	// backgrounds are never collected as obstacles (appendFooterObstacle)
	// (go-slide-creator-quvmx).
	if a.kind == footerArtFill && a.box.Extent.CX*a.box.Extent.CY*3 > ctx.slideWidth*ctx.slideHeight {
		return chromeCrossing{}, false
	}
	ox := min(d.box.Offset.X+d.box.Extent.CX, a.box.Offset.X+a.box.Extent.CX) - max(d.box.Offset.X, a.box.Offset.X)
	oy := min(d.box.Offset.Y+d.box.Extent.CY, a.box.Offset.Y+a.box.Extent.CY) - max(d.box.Offset.Y, a.box.Offset.Y)
	if ox <= chromeCrossTolerance || oy <= chromeCrossTolerance {
		return chromeCrossing{}, false
	}
	if a.outline != nil {
		return outlineCrossing(d, a, label)
	}
	// Content sitting wholly inside a panel the layout draws is
	// placed on it on purpose.
	if d.box.Offset.X >= a.box.Offset.X && d.box.Offset.Y >= a.box.Offset.Y &&
		d.box.Offset.X+d.box.Extent.CX <= a.box.Offset.X+a.box.Extent.CX &&
		d.box.Offset.Y+d.box.Extent.CY <= a.box.Offset.Y+a.box.Extent.CY {
		return chromeCrossing{}, false
	}
	c := chromeCrossing{shape: label, chrome: fmt.Sprintf("artwork %q", a.name), overlap: max(ox, oy)}
	// A vertical cap helps when the artwork lies below the content's top.
	if a.box.Offset.Y > d.box.Offset.Y {
		c.limit = a.box.Offset.Y
	}
	return c, true
}

// recommendedHeightCapPct is heightCapPct, or 0 when the cap would leave under
// half the content frame. Then the artwork lies beside the content for most of
// its height (a facet down the right edge), and a pattern squeezed into the
// strip above it is a worse slide than the overlap (go-slide-creator-mjyw4).
func recommendedHeightCapPct(limit, contentY, contentCY int64) int {
	if pct := heightCapPct(limit, contentY, contentCY); pct >= minUsefulHeightCapPct {
		return pct
	}
	return 0
}

// minUsefulHeightCapPct is the least share of the content frame a recommended
// max_height_pct may leave.
const minUsefulHeightCapPct = 50

// heightCapPct is the max_height_pct (share of the content frame's height) that
// ends a pattern about 0.1in above limit, the top of the artwork it crosses, or
// 0 when no cap in 20-99 does: a frame that already ends above the artwork
// cannot be tightened (the content was placed outside it by explicit bounds),
// and under 20% would leave no exhibit. Applying the cap through repair_slide
// (set_max_height_pct) re-expands the pattern in Y .. Y+CY*pct/100.
func heightCapPct(limit, contentY, contentCY int64) int {
	if limit <= 0 || contentCY <= 0 {
		return 0
	}
	keep := limit - types.EMUPerPoint*7 - contentY // ~0.1in clear of the artwork
	if p := int(keep * 100 / contentCY); p >= 20 && p < 100 {
		return p
	}
	return 0
}

func drawnLabel(d footerObstacle) string {
	kind := "shape"
	switch d.kind {
	case footerArtPictureKind:
		kind = "picture"
	case footerArtFrameKind:
		kind = "table or chart"
	}
	if d.name != "" {
		return fmt.Sprintf("%s %q", kind, d.name)
	}
	return kind
}

// uprightBox is the box a shape rotated a quarter turn covers on the slide:
// its xfrm holds the unrotated frame, so a vertical strip (a rotated picture)
// would otherwise be measured as a horizontal one.
func uprightBox(b transformXML) transformXML {
	if b.Rot/60000%180 != 90 {
		return b
	}
	cx, cy := b.Offset.X+b.Extent.CX/2, b.Offset.Y+b.Extent.CY/2
	b.Extent.CX, b.Extent.CY = b.Extent.CY, b.Extent.CX
	b.Offset.X, b.Offset.Y = cx-b.Extent.CX/2, cy-b.Extent.CY/2
	return b
}
