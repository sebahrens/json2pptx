package generator

import (
	"strconv"

	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/tokens"
)

// coverSubtitleMinHPt is the least a cover or closing subtitle is set at, in
// hundredths of a point on the reference 13.33in slide: a clear step under the
// title, not the layout's own caption size (go-slide-creator-7aa56).
const coverSubtitleMinHPt = 2000

// stepCoverSubtitle sets a cover's or closing's subtitle at a clear step below
// its title: half the title's size, at least coverSubtitleMinHPt, measured to
// hold its placeholder. A subtitle the layout already sets that large, one
// that carries a size of its own, or one that cannot hold a larger size keeps
// what it has.
func (ctx *singlePassContext) stepCoverSubtitle(slide *slideXML, spec SlideSpec, layoutData []byte) {
	if !spec.CoverAccent {
		return
	}
	shapes := slide.CommonSlideData.ShapeTree.Shapes
	var title, sub *shapeXML
	for i := range shapes {
		s := &shapes[i]
		ph := s.NonVisualProperties.NvPr.Placeholder
		if ph == nil || s.TextBody == nil || s.ShapeProperties.Transform == nil {
			continue
		}
		switch {
		case isTitleShape(s):
			if title == nil {
				title = s
			}
		case ph.Type == "subTitle" && sub == nil && shapePlainText(s) != "":
			sub = s
		}
	}
	if title == nil || sub == nil || extractFontSizeFromShape(sub) > 0 {
		return
	}
	styles := ctx.inheritedTextStylesForLayout(spec.LayoutID, layoutData)
	titleSz := extractFontSizeFromShape(title)
	if tph := title.NonVisualProperties.NvPr.Placeholder; titleSz <= 0 && tph != nil {
		titleSz = styles.Level(tph.Type, tph.Index, 1).SizeHundredthsPt
	}
	sph := sub.NonVisualProperties.NvPr.Placeholder
	have := styles.Level(sph.Type, sph.Index, 1).SizeHundredthsPt
	want := max(framedHPt(coverSubtitleMinHPt, ctx.slideFrameScale()), tokens.WholeHPt(titleSz/2))
	font := ctx.themeForLayout(spec.LayoutID).bodyFont
	text := shapePlainText(sub)
	boxH := sub.ShapeProperties.Transform.Extent.CY
	width := shapeTextWidth(sub)
	// Step down in whole points until the subtitle holds its box.
	for ; want > have && want > 0; want -= 100 {
		m, err := textfit.MeasureRun(text, font, float64(want)/100, width, 1)
		if err != nil {
			return
		}
		if int64(m.Lines)*int64(want)*127*12/10+2*45720 <= boxH {
			setSubtitleSize(sub, want)
			return
		}
	}
}

// setSubtitleSize writes sz (hundredths of a point) on every run of shape.
func setSubtitleSize(shape *shapeXML, sz int) {
	for p := range shape.TextBody.Paragraphs {
		runs := shape.TextBody.Paragraphs[p].Runs
		for r := range runs {
			if runs[r].RunProperties == nil {
				runs[r].RunProperties = &runPropertiesXML{Lang: "en-US"}
			}
			runs[r].RunProperties.FontSize = strconv.Itoa(sz)
		}
	}
}
