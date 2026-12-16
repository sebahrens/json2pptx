package generator

import (
	"strings"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/tokens"
	"github.com/sebahrens/json2pptx/internal/types"
)

// leadGapPt is the air kept between the lead line and the body below it; it
// mirrors gridgeom.GridChromeGapPt, which the generator cannot import.
const leadGapPt = 9.0

// placeLead draws a content slide's lead line (go-slide-creator-f99vp) in the
// rectangle the caller reserved under the title, and moves the content
// placeholders that start above its bottom edge down to clear it. The rectangle
// comes from gridgeom.ReserveLead, the same one the grid zone gave up, so a
// pattern and a native body start on one line. The text box is drawn by the
// cover-furniture step, behind the placeholders.
func (ctx *singlePassContext) placeLead(slide *slideXML, spec SlideSpec, slideNum int) {
	if spec.Lead == "" || spec.LeadRect == nil {
		return
	}
	rect := *spec.LeadRect
	clear := rect.Y + rect.CY + int64(leadGapPt*types.EMUPerPoint)
	for i := range slide.CommonSlideData.ShapeTree.Shapes {
		shape := &slide.CommonSlideData.ShapeTree.Shapes[i]
		ph := shape.NonVisualProperties.NvPr.Placeholder
		xfrm := shape.ShapeProperties.Transform
		if ph == nil || xfrm == nil || isTitleShape(shape) {
			continue
		}
		switch ph.Type {
		case "dt", "ftr", "sldNum", "hdr", "ctrTitle", "subTitle":
			continue
		}
		if ph.Index != nil && *ph.Index >= types.StaticIndexBase {
			continue // a text box the designer placed on the layout stays where it is
		}
		if min(xfrm.Offset.X+xfrm.Extent.CX, rect.X+rect.CX) <= max(xfrm.Offset.X, rect.X) {
			continue // beside the line, not under it
		}
		if xfrm.Offset.Y >= clear || xfrm.Offset.Y+xfrm.Extent.CY <= rect.Y {
			continue
		}
		cut := clear - xfrm.Offset.Y
		if cut >= xfrm.Extent.CY/2 {
			continue // the lead would leave a sliver: the box is a designed part of the layout
		}
		xfrm.Offset.Y = clear
		xfrm.Extent.CY -= cut
	}
	if ctx.coverPlans == nil {
		ctx.coverPlans = map[int]*coverPlan{}
	}
	plan := ctx.coverPlans[slideNum]
	if plan == nil {
		plan = &coverPlan{}
		ctx.coverPlans[slideNum] = plan
	}
	if plan.byline != nil {
		return // a cover's own byline holds the slot; the lead is not drawn there
	}
	color := ""
	if hex := ctx.chromeTextColorForLayout(spec.LayoutID, 0); hex != "" {
		color = strings.TrimPrefix(hex, "#")
	}
	plan.byline = &coverByline{
		name: "Lead Line", rect: rect, text: pptx.ConvertMarkdownEmphasis(spec.Lead), sizeHPt: tokens.TypeScaleSubheadHPt, colorHex: color, align: "l",
	}
}
