package generator

import "github.com/sebahrens/json2pptx/internal/template"

// titleTwoLineFit is how many lines of the title size the title box must hold
// before a centre anchor is traded for a top anchor.
const titleTwoLineFit = 1.6

// anchorContentTitleTop writes anchor="t" on a content slide's title when the
// template inherits a centre anchor for a box tall enough for two lines.
// A centred one-line title otherwise sits about half a line lower than the
// first line of a two-line title, so the title baseline wanders from slide to
// slide (go-slide-creator-k67ez). Bottom-anchored titles and boxes that hold
// one line (a title band, where centre and top are the same place) are left
// as the template drew them, and an authored vertical_align wins.
func (ctx *singlePassContext) anchorContentTitleTop(shape *shapeXML, layoutID string) {
	if shape.TextBody == nil || shape.TextBody.BodyProperties == nil {
		return
	}
	bp := shape.TextBody.BodyProperties
	anchor := bp.Anchor
	if anchor == "" {
		if master := ctx.masterXMLForLayout(layoutID); master != nil {
			anchor = template.ParseMasterTitleAnchor(master)
		}
	}
	if anchor != "ctr" {
		return
	}
	_, height := getShapeDimensions(shape)
	sizeHPt := 2800
	if st, ok := ctx.inheritedTitleStyle(layoutID); ok && st.SizeHPt > 0 {
		sizeHPt = st.SizeHPt
	}
	oneLine := float64(sizeHPt) / 100 * 12700 * 1.2
	if height <= 0 || float64(height) < titleTwoLineFit*oneLine {
		return
	}
	bp.Anchor = "t"
}
