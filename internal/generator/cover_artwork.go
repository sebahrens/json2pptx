package generator

import (
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/internal/utils"
)

// Cover text clear of the template's painted artwork (go-slide-creator-kq5rs).
//
// The footer-obstacle pass skips a filled shape that spans most of the slide
// (it reads as the page colour), so a ring or arc whose bounding box is a large
// square was invisible to it and the subtitle and byline ran into the ring.
// LayoutArt.Ink is the flattened painted artwork of the layout and its master
// (the page colour and a page-spanning picture left out): a cover text box that
// runs into one from the left stops short of it.

// layoutInk is the painted artwork of layoutID and its master.
func (ctx *singlePassContext) layoutInk(layoutID string) []types.DecorRegion {
	layoutData, err := ctx.readLayoutFile(layoutID)
	if err != nil {
		return nil
	}
	read := func(p string) ([]byte, error) { return utils.ReadFileFromZipIndex(ctx.templateIndex, p) }
	art := template.NewLayoutArt(layoutData, ctx.masterXMLForLayout(layoutID), LayoutPath(layoutID), ctx.masterPathForLayout(layoutID), read, ctx.themeForLayout(layoutID).colors, ctx.slideWidth, ctx.slideHeight)
	return art.Ink(ctx.slideWidth, ctx.slideHeight)
}

// rectClearOfInk narrows r from the right where painted artwork starts inside
// its span: a box that begins left of the artwork keeps the room to its left,
// when that is still a usable line. A box that lies wholly on the artwork (text
// set on a panel), begins on it, or has too little room left is untouched.
func (ctx *singlePassContext) rectClearOfInk(r pptx.RectEmu, layoutID string) pptx.RectEmu {
	minW := ctx.slideWidth / 5
	for _, ink := range template.WithoutTiledBands(ctx.layoutInk(layoutID), ctx.slideWidth, ctx.slideHeight) {
		ox := min(r.X+r.CX, ink.X+ink.Width) - max(r.X, ink.X)
		oy := min(r.Y+r.CY, ink.Y+ink.Height) - max(r.Y, ink.Y)
		if ox <= chromeCrossTolerance || oy <= chromeCrossTolerance {
			continue
		}
		if ink.X <= r.X {
			continue // the box starts on the artwork: a panel the text sits on
		}
		if free := ink.X - footerArtGap - r.X; free >= minW {
			r.CX = free
		}
	}
	return r
}

// clearCoverSubtitleOfArtwork narrows a cover's subtitle box clear of the
// layout's painted artwork, before the subtitle is sized and the byline stacks
// under it.
func (ctx *singlePassContext) clearCoverSubtitleOfArtwork(slide *slideXML, layoutID string) {
	for i := range slide.CommonSlideData.ShapeTree.Shapes {
		s := &slide.CommonSlideData.ShapeTree.Shapes[i]
		ph := s.NonVisualProperties.NvPr.Placeholder
		t := s.ShapeProperties.Transform
		if ph == nil || ph.Type != "subTitle" || t == nil || s.TextBody == nil || shapePlainText(s) == "" {
			continue
		}
		r := ctx.rectClearOfInk(pptx.RectEmu{X: t.Offset.X, Y: t.Offset.Y, CX: t.Extent.CX, CY: t.Extent.CY}, layoutID)
		if r.CX != t.Extent.CX {
			box := *t
			box.Extent.CX = r.CX
			s.ShapeProperties.Transform = &box
		}
	}
}

// clearCoverTitleOfArtwork narrows a cover's title box clear of the layout's
// painted artwork. It runs before the text is placed so the title is fitted to
// the box it keeps. Only a slide that also has a subtitle placeholder (a cover
// or closing layout) is touched: a content layout's title is where the design
// put it (go-slide-creator-kq5rs).
func (ctx *singlePassContext) clearCoverTitleOfArtwork(slide *slideXML, layoutID string) {
	shapes := slide.CommonSlideData.ShapeTree.Shapes
	hasSubtitle := false
	for i := range shapes {
		if ph := shapes[i].NonVisualProperties.NvPr.Placeholder; ph != nil && ph.Type == "subTitle" {
			hasSubtitle = true
		}
	}
	if !hasSubtitle {
		return
	}
	for i := range shapes {
		s := &shapes[i]
		ph := s.NonVisualProperties.NvPr.Placeholder
		t := s.ShapeProperties.Transform
		if ph == nil || (ph.Type != "title" && ph.Type != "ctrTitle") || t == nil {
			continue
		}
		r := ctx.rectClearOfInk(pptx.RectEmu{X: t.Offset.X, Y: t.Offset.Y, CX: t.Extent.CX, CY: t.Extent.CY}, layoutID)
		if r.CX != t.Extent.CX {
			box := *t
			box.Extent.CX = r.CX
			s.ShapeProperties.Transform = &box
		}
	}
}
