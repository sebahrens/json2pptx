package generator

import (
	"log/slog"

	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

// loadTemplateProfile builds (or fetches from the content-hash cache) the
// template profile for the generation run. The profile carries the per-layout
// chrome geometry — footer regions, body column, takeaway/source bands — that
// late shape emission and placeholder reservation read. A template the
// profiler cannot open leaves ctx.profile nil, and chrome falls back to
// slide-relative margins.
func (ctx *singlePassContext) loadTemplateProfile(templatePath string) {
	reader, err := template.OpenTemplate(templatePath)
	if err != nil {
		slog.Debug("template profile unavailable; chrome uses slide fallback", slog.String("error", err.Error()))
		return
	}
	defer func() { _ = reader.Close() }()
	profile, err := template.BuildProfile(reader.WithOverlay(ctx.syntheticFiles))
	if err != nil {
		slog.Debug("template profile build failed; chrome uses slide fallback", slog.String("error", err.Error()))
		return
	}
	ctx.profile = profile
}

// clampToTemplateGridMargin narrows a late-bound visual frame (a placeholder
// chart / diagram whose transform may be inherited, so the slide-level
// placeholder clamp never saw it) to the content column when the template
// declares a grid margin_pct (go-slide-creator-5ms8c). Templates without a
// grid margin keep the placeholder's own frame.
func (ctx *singlePassContext) clampToTemplateGridMargin(slideNum int, bounds types.BoundingBox) types.BoundingBox {
	if ctx.profile == nil {
		return bounds
	}
	if grid := types.TemplateGridOf(ctx.profile.Layouts); grid == nil || grid.MarginPct <= 0 {
		return bounds
	}
	bounds.X, bounds.Width = clampHorizontalToFrame(bounds.X, bounds.Width, ctx.chromeFrameForSlide(slideNum).Content)
	return bounds
}

// chromeFrameForLayout resolves the chrome frame for a slide on layoutID from
// the template profile. Layouts the profile does not know (synthesized
// layouts) resolve against the profile's One Content reference layout.
//
// takeaway is the slide's takeaway text ("" for none): the frame reserves the
// band its line count needs, the same measurement preflight makes.
func (ctx *singlePassContext) chromeFrameForLayout(layoutID, takeaway string, hasSource bool) template.ChromeFrame {
	return ctx.chromeFrameForPlacedTakeaway(layoutID, takeaway, "", hasSource, false)
}

// chromeFrameForPlacedTakeaway is chromeFrameForLayout with the slide's
// takeaway_placement: "beside" narrows the content column and puts the
// takeaway in a side panel instead of the band.
//
// fullFrame is the slide's fallback to the frame its layout's art does not
// carve (SlideSpec.FullFrame).
func (ctx *singlePassContext) chromeFrameForPlacedTakeaway(layoutID, takeaway, placement string, hasSource, fullFrame bool) template.ChromeFrame {
	if ctx.profile == nil {
		return template.ResolveChromeFrameForPlacedTakeaway(nil, nil, ctx.slideWidth, ctx.slideHeight, takeaway, placement, hasSource)
	}
	return ctx.profile.ChromeFrameForPlacedTakeawayFull(layoutID, takeaway, placement, hasSource, fullFrame)
}

// chromeFrameForSlide resolves the chrome frame for an output slide number,
// reserving the bands the slide actually carries.
func (ctx *singlePassContext) chromeFrameForSlide(slideNum int) template.ChromeFrame {
	_, hasSource := ctx.slideSources[slideNum]
	spec := ctx.slideContentMap[slideNum]
	return ctx.chromeFrameForPlacedTakeaway(spec.LayoutID, ctx.slideTakeaways[slideNum], spec.TakeawayPlacement, hasSource, spec.FullFrame)
}

// clampBoundsToChrome applies the same reservation as
// clampContentPlaceholdersToChrome to late-bound visual content. Native tables
// are generated after placeholder population and can resolve an inherited
// layout transform even when the slide-level placeholder was already clamped.
func clampBoundsToChrome(bounds types.BoundingBox, frame template.ChromeFrame) types.BoundingBox {
	if bounds.Height <= 0 {
		return bounds
	}
	bounds.X, bounds.Width = clampHorizontalToFrame(bounds.X, bounds.Width, frame.Content)
	if !frame.Fits {
		return bounds
	}
	limit := frame.Content.Bottom()
	if bottom := bounds.Y + bounds.Height; bounds.Y < limit && bottom > limit {
		bounds.Height = limit - bounds.Y
	}
	return bounds
}

// clampContentPlaceholdersToChrome clips content placeholders (body, generic
// content, picture, chart, table) horizontally around side artwork and, when
// the band fits, vertically above the takeaway/source stack. Title, subtitle,
// and footer chrome placeholders are left untouched. A frame that does not
// fit still reserves side artwork but does not shorten content vertically.
func clampContentPlaceholdersToChrome(slide *slideXML, frame template.ChromeFrame) {
	if slide == nil {
		return
	}
	limit := frame.Content.Bottom()
	for i := range slide.CommonSlideData.ShapeTree.Shapes {
		shape := &slide.CommonSlideData.ShapeTree.Shapes[i]
		ph := shape.NonVisualProperties.NvPr.Placeholder
		xfrm := shape.ShapeProperties.Transform
		if ph == nil || xfrm == nil {
			continue
		}
		if ph.Index != nil && *ph.Index >= types.StaticIndexBase {
			continue // a text box the designer placed on the layout stays where it is
		}
		switch ph.Type {
		case "title":
			alignTitleWithInsetContent(xfrm, frame)
			clipTitleBeforeArt(xfrm, frame)
			continue
		case "ctrTitle", "subTitle":
			clipCenteredTextAboveFooterArt(xfrm, frame)
			continue
		case "dt", "ftr", "sldNum", "hdr":
			continue
		}
		xfrm.Offset.X, xfrm.Extent.CX = clampHorizontalToFrame(xfrm.Offset.X, xfrm.Extent.CX, frame.Content)
		// A text body whose frame runs onto the footer artwork baked into the
		// layout's background picture stops at it, so its last lines do not
		// land on the logo band (go-slide-creator-ey0g9).
		if textBodyPlaceholder(ph.Type) {
			clipCenteredTextAboveFooterArt(xfrm, frame)
		}
		if !frame.Fits {
			continue
		}
		if xfrm.Offset.Y+xfrm.Extent.CY <= limit || xfrm.Offset.Y >= limit {
			continue
		}
		if !keepsHalfAfterBandClamp(xfrm.Offset.Y, xfrm.Extent.CY, limit) {
			continue
		}
		xfrm.Extent.CY = limit - xfrm.Offset.Y
	}
}

// keepsHalfAfterBandClamp reports whether a content box that starts at y and
// is cy tall keeps at least half its height when cut at limit. A box the cut
// would reduce to a sliver (a lower tile row of a dashboard layout, drawn
// where the takeaway stack would sit) is a deliberate part of the layout, not
// a body that ran on to the footer: it keeps its frame and the band is placed
// around it or reported (chrome_band_no_fit) instead of the text being
// squeezed to 4pt of height (go-slide-creator-wf9da).
func keepsHalfAfterBandClamp(y, cy, limit int64) bool {
	return (limit-y)*2 >= cy
}

// textBodyPlaceholder reports a body or object placeholder, the ones that carry
// running text (a picture, chart or table frame over artwork is a design choice).
func textBodyPlaceholder(phType string) bool {
	return phType == "" || phType == "body" || phType == "obj"
}

// clipCenteredTextAboveFooterArt ends a cover/closing title or subtitle box at
// the top of the artwork baked into the layout's background picture (a logo
// block along the bottom edge) it would otherwise run over: the text these boxes centre vertically
// then centres in the art-free region instead of on the art
// (go-slide-creator-angf5). A box that starts above the art keeps at least
// half its height; a box that starts on it, or would lose more, is left as the
// template drew it.
func clipCenteredTextAboveFooterArt(xfrm *transformXML, frame template.ChromeFrame) {
	limit := frame.BackgroundArtTop
	if limit <= 0 {
		return
	}
	y, cy := xfrm.Offset.Y, xfrm.Extent.CY
	if cy <= 0 || y >= limit || y+cy <= limit || (limit-y)*2 < cy {
		return
	}
	xfrm.Extent.CY = limit - y
}

// alignTitleWithInsetContent moves a title that starts left of a content
// column side artwork pushed inward, so the title and the content share one
// left edge instead of the title hugging the art (go-slide-creator-oa0ru). The
// title keeps its width — title fit is measured against the layout's
// placeholder width — unless that would run it off the canvas.
func alignTitleWithInsetContent(xfrm *transformXML, frame template.ChromeFrame) {
	if !frame.SideDecorInset || xfrm.Extent.CX <= 0 || frame.Content.CX <= 0 {
		return
	}
	x, width := xfrm.Offset.X, xfrm.Extent.CX
	if x >= frame.Content.X || x+width <= frame.Content.X {
		return
	}
	newX := frame.Content.X
	// Side artwork insets a column by a margin, not by half the page: a content
	// column that starts a quarter of the canvas or more from the title's own
	// edge belongs to a tiled or split layout, and sliding a title there pushes
	// it under the corner artwork and logo at the top right
	// (go-slide-creator-ey0g9).
	if newX-x >= frame.Canvas.CX/4 {
		return
	}
	// Never closer to the right canvas edge than half the content's right
	// margin.
	rightMargin := frame.Canvas.CX - (frame.Content.X + frame.Content.CX)
	if limit := frame.Canvas.CX - rightMargin/2; newX+width > limit {
		width = limit - newX
	}
	if width <= 0 {
		return
	}
	xfrm.Offset.X, xfrm.Extent.CX = newX, width
}

// clipTitleBeforeArt shortens a title frame that runs under a logo, badge or
// corner mark the master or layout draws at its right: the frame ends one pad
// before the mark. Only a mark whose vertical span overlaps the frame (the
// frame is the title's text band: its text sits inside it), that starts in the
// frame's right three quarters, and that leaves at least half the frame's
// width counts; a mark at the title's left edge or one that would leave a
// stub is the template's own composition and is left alone.
func clipTitleBeforeArt(xfrm *transformXML, frame template.ChromeFrame) {
	x, y, cx, cy := xfrm.Offset.X, xfrm.Offset.Y, xfrm.Extent.CX, xfrm.Extent.CY
	if cx <= 0 || cy <= 0 {
		return
	}
	pad := frame.Canvas.CX * 8 / 1000
	limit := x + cx
	for _, m := range frame.TitleArt {
		if m.CX <= 0 || m.Y >= y+cy || m.Y+m.CY <= y || m.X <= x+cx/4 || m.X >= x+cx {
			continue
		}
		limit = min(limit, m.X-pad)
	}
	if limit < x+cx && limit-x >= cx/2 {
		xfrm.Extent.CX = limit - x
	}
}

// ContentTitleBoundsOnFrame is the box a content title is drawn in on a slide
// whose chrome frame is frame: the layout's title box slid to the inset content
// column beside side artwork and clipped before art at its right, as generation
// does (clampContentPlaceholdersToChrome). A fit check that measures a title on
// a layout reads this box, not the layout's own.
func ContentTitleBoundsOnFrame(b types.BoundingBox, frame template.ChromeFrame) types.BoundingBox {
	xfrm := &transformXML{}
	xfrm.Offset.X, xfrm.Offset.Y, xfrm.Extent.CX, xfrm.Extent.CY = b.X, b.Y, b.Width, b.Height
	alignTitleWithInsetContent(xfrm, frame)
	clipTitleBeforeArt(xfrm, frame)
	return types.BoundingBox{X: xfrm.Offset.X, Y: xfrm.Offset.Y, Width: xfrm.Extent.CX, Height: xfrm.Extent.CY}
}

// alignFooterWithInsetContent returns footer positions whose left footer text
// (the date slot the left text box starts at) begins on the content column
// when side artwork pushed that column inward, so title, content, source and
// footer share one left edge (go-slide-creator-oa0ru). positions is returned
// unchanged otherwise; the cached map is never mutated.
func alignFooterWithInsetContent(positions map[string]*transformXML, frame template.ChromeFrame) map[string]*transformXML {
	dt, ok := positions["type:dt"]
	if !frame.SideDecorInset || !ok || dt == nil || dt.Offset.X >= frame.Content.X {
		return positions
	}
	shift := frame.Content.X - dt.Offset.X
	if shift >= dt.Extent.CX {
		return positions
	}
	out := make(map[string]*transformXML, len(positions))
	for k, v := range positions {
		out[k] = v
	}
	moved := *dt
	moved.Offset.X += shift
	moved.Extent.CX -= shift
	out["type:dt"] = &moved
	return out
}

// minKeptWidthDivisor is the share of a box's width (one over this) the content
// frame must leave it for the horizontal clamp to apply.
const minKeptWidthDivisor = 4

// clampHorizontalToFrame cuts a box to the content frame's left and right
// edges. A box that keeps under a quarter of its width inside the frame was
// drawn in the column the frame reserves (a body under a side title, on a
// layout whose title panel fills the left half): cutting it would leave a
// sliver, 30pt wide on dstk-253 slideLayout102, that no text fits and the
// readable floor refuses, so it keeps the frame the template drew
// (go-slide-creator-ywevq).
func clampHorizontalToFrame(x, width int64, content template.ChromeRect) (int64, int64) {
	if width <= 0 || content.CX <= 0 {
		return x, width
	}
	x0, right := x, x+width
	if x < content.X && right > content.X {
		x = content.X
	}
	limit := content.X + content.CX
	if right > limit && x < limit {
		right = limit
	}
	if right <= x || (right-x)*minKeptWidthDivisor < width {
		return x0, width
	}
	return x, right - x
}
