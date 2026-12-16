package generator

import (
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/internal/utils"
)

// Cover furniture (go-slide-creator-zbsi4).
//
// A title slide on a plain layout is a headline on white: the template draws
// nothing and the engine added nothing. Two things lift it. The byline (the
// audience, presenter and date an agent states about the meeting) goes into a
// template slot that is named for it or, without one, into a textbox stacked
// under the subtitle. The accent block is a solid theme-accent band along the
// slide's left edge (else its bottom edge), drawn only when the layout's own
// artwork covers next to nothing and the slide carries no picture, so a
// branded cover is never second-guessed.

// coverArtCeiling is the share of the slide the layout's artwork may cover
// before the cover counts as branded and gets no accent of its own: a logo or a
// hairline is not a design, a brand bar along an edge is.
const coverArtCeiling = 0.015

// coverPlan is what a title slide gets drawn after its placeholders are
// populated: the geometry is decided where the shapes are known, the XML is
// written where the slide's shape ids are.
type coverPlan struct {
	accent *pptx.RectEmu
	rule   *pptx.RectEmu
	byline *coverByline
}

type coverByline struct {
	// name is the shape's name; "" is the cover byline.
	name     string
	rect     pptx.RectEmu
	text     string
	sizeHPt  int
	align    string
	colorHex string
	insetL   int64
	insetR   int64
}

// bylineSlotWords name the layout placeholders a byline belongs in.
var bylineSlotWords = []string{"presenter", "author", "speaker", "byline", "date"}

// planCover decides the byline and accent of a title slide and records the
// plan for the insertion step. It returns warnings for what could not be drawn.
func (ctx *singlePassContext) planCover(slide *slideXML, spec SlideSpec, slideNum, slideIndex int) []string {
	if spec.Byline == "" && !spec.CoverAccent {
		return nil
	}
	var warnings []string
	bylinePath := slidepath.SlideField(slideIndex, "byline")
	notPlaced := func(cause string) {
		ctx.emitFitFinding(patterns.CoverBylineNotPlaced(bylinePath, slideIndex+1, cause))
	}
	if spec.Byline != "" {
		// A date the cover layout already prints is not stated twice.
		if rest, removed := ctx.bylineWithoutLayoutDate(spec.LayoutID, spec.Byline); len(removed) > 0 {
			ctx.emitFitFinding(patterns.BylineDateDuplicated(bylinePath, slideIndex+1, strings.Join(removed, ", "), spec.LayoutID, rest))
			spec.Byline = rest
			if spec.Byline == "" && !spec.CoverAccent {
				return nil
			}
		}
	}
	plan := &coverPlan{}
	shapes := slide.CommonSlideData.ShapeTree.Shapes
	if spec.CoverAccent {
		// A short rule under the title is the accent; the edge band is for a
		// cover with no gap under its title to hold one. It is planned first: it
		// may move the subtitle down for air, and the byline stacks under that.
		if plan.rule = ctx.coverRuleRect(shapes, spec); plan.rule == nil {
			plan.accent = ctx.coverAccentRect(shapes, spec)
		}
	}
	if spec.Byline != "" {
		if slot := fillBylineSlotShape(shapes, spec.Byline); slot != nil {
			if w := ctx.bylineSlotClearOfSubtitle(shapes, slot, spec); w != "" {
				warnings = append(warnings, w)
				notPlaced("overprints_subtitle")
			}
		} else {
			var ok bool
			if plan.byline, ok = ctx.bylineBelowSubtitle(shapes, spec); !ok {
				warnings = append(warnings, "cover byline dropped: no room below the subtitle")
				notPlaced("no_room_below_subtitle")
			} else if plan.byline = ctx.bylineClearOfSiblings(shapes, plan.byline); plan.byline == nil {
				warnings = append(warnings, "cover byline dropped: it would overprint another text box of the layout")
				notPlaced("overprints_sibling")
			}
		}
	}
	if plan.accent == nil && plan.rule == nil && plan.byline == nil {
		return warnings
	}
	if ctx.coverPlans == nil {
		ctx.coverPlans = map[int]*coverPlan{}
	}
	ctx.coverPlans[slideNum] = plan
	return warnings
}

// reserveSectionLine sets aside the strip under a section divider's title for
// its one-line question ("what this part answers") and plans the textbox that
// fills it. It runs before the title is populated, so measured autofit sees
// the shorter title box. A title box too short to give the strip up keeps its
// height and the line is dropped, with a warning.
func (ctx *singlePassContext) reserveSectionLine(slide *slideXML, spec SlideSpec, slideNum int) []string {
	if spec.SectionLine == "" {
		return nil
	}
	shapes := slide.CommonSlideData.ShapeTree.Shapes
	for i := range shapes {
		title := &shapes[i]
		if !isTitleShape(title) || title.ShapeProperties.Transform == nil {
			continue
		}
		box := *title.ShapeProperties.Transform
		size := framedHPt(2000, ctx.slideFrameScale())
		font := ctx.themeForLayout(spec.LayoutID).bodyFont
		lines := 1
		if m, err := textfit.MeasureRun(spec.SectionLine, font, float64(size)/100, box.Extent.CX-2*91440, 0); err == nil && m.Lines > 1 {
			lines = min(m.Lines, 3)
		}
		h := int64(lines)*int64(size)*127*12/10 + 2*45720
		gap := int64(8 * types.EMUPerPoint)
		color := ""
		if hex := ctx.chromeTextColorForLayout(spec.LayoutID, 0); hex != "" {
			color = strings.TrimPrefix(hex, "#")
		}
		line := &coverByline{
			rect: pptx.RectEmu{X: box.Offset.X, Y: box.Offset.Y + box.Extent.CY - h, CX: box.Extent.CX, CY: h},
			text: spec.SectionLine, sizeHPt: size, colorHex: color, insetL: 91440, insetR: 91440,
			align: eyebrowAlignment(title, ctx.masterXMLForLayout(spec.LayoutID)),
		}
		if box.Extent.CY < 2*(h+gap) {
			// A title box too short to share keeps its height and the question
			// is drawn in a text box right under it, when the slide has room
			// there (a design-tool export's divider holds only a title).
			line.rect.Y = box.Offset.Y + box.Extent.CY + gap
			if line.rect.Y+h > ctx.slideHeight-int64(24*types.EMUPerPoint) {
				return []string{"section line dropped: the divider's title box is too short to share and the slide has no room under it"}
			}
			if ctx.coverPlans == nil {
				ctx.coverPlans = map[int]*coverPlan{}
			}
			ctx.coverPlans[slideNum] = &coverPlan{byline: line}
			return nil
		}
		box.Extent.CY -= h + gap
		title.ShapeProperties.Transform = &box
		// Bottom-anchored, the title ends where the line begins, whatever its
		// length and wherever the layout anchored it.
		if title.TextBody == nil {
			title.TextBody = &textBodyXML{}
		}
		if title.TextBody.BodyProperties == nil {
			title.TextBody.BodyProperties = &bodyPropertiesXML{}
		}
		title.TextBody.BodyProperties.Anchor = "b"
		if ctx.coverPlans == nil {
			ctx.coverPlans = map[int]*coverPlan{}
		}
		ctx.coverPlans[slideNum] = &coverPlan{byline: line}
		return nil
	}
	return []string{"section line dropped: the divider has no title placeholder"}
}

// fillBylineSlot writes the byline into a layout placeholder named for it. It
// reports whether a slot took the text.
func fillBylineSlot(shapes []shapeXML, byline string) bool {
	return fillBylineSlotShape(shapes, byline) != nil
}

// fillBylineSlotShape is fillBylineSlot returning the slot that took the text,
// nil when none did.
func fillBylineSlotShape(shapes []shapeXML, byline string) *shapeXML {
	for i := range shapes {
		shape := &shapes[i]
		ph := shape.NonVisualProperties.NvPr.Placeholder
		if ph == nil || isTitleShape(shape) || shape.TextBody == nil {
			continue
		}
		switch ph.Type {
		case "dt", "ftr", "sldNum", "subTitle", "pic":
			continue
		}
		name := strings.ToLower(shape.NonVisualProperties.ConnectionNonVisual.Name)
		for _, w := range bylineSlotWords {
			if strings.Contains(name, w) {
				writeBylineSlot(shape, byline)
				return shape
			}
		}
	}
	// A placeholder the layout itself prompts a date in takes it as well.
	if shape := dateSlot(shapes); shape != nil {
		writeBylineSlot(shape, byline)
		return shape
	}
	return nil
}

// coverTextGapPt is the air kept between a cover's subtitle text and a byline
// slot or box set under it.
const coverTextGapPt = 6.0

// bylineSlotClearOfSubtitle moves a byline slot that sits under the subtitle
// down when the subtitle's wrapped text (or the box the accent rule pushed down)
// reaches into it, so the two lines never overprint (go-slide-creator-4gpoz).
// A slot with no room to move keeps its place, with a warning. A slot above the
// subtitle, or one the subtitle's text does not reach, is left alone.
func (ctx *singlePassContext) bylineSlotClearOfSubtitle(shapes []shapeXML, slot *shapeXML, spec SlideSpec) string {
	sub, text, isTitle := coverTextShape(shapes)
	if sub == nil || isTitle || sub == slot || slot.ShapeProperties.Transform == nil || sub.TextBody == nil {
		return ""
	}
	font := ctx.themeForLayout(spec.LayoutID).bodyFont
	subTop, subBottom := subtitleTextExtentFree(sub, text, font, 12)
	box := *slot.ShapeProperties.Transform
	sb := *sub.ShapeProperties.Transform
	if box.Offset.X >= sb.Offset.X+sb.Extent.CX || sb.Offset.X >= box.Offset.X+box.Extent.CX {
		return "" // side by side
	}
	if box.Offset.Y+box.Extent.CY/2 < subTop {
		return "" // the slot is above the subtitle
	}
	gap := int64(coverTextGapPt * types.EMUPerPoint)
	if box.Offset.Y >= subBottom+gap {
		return ""
	}
	box.Offset.Y = subBottom + gap
	r := ctx.bylineClearOfArtwork(pptx.RectEmu{X: box.Offset.X, Y: box.Offset.Y, CX: box.Extent.CX, CY: box.Extent.CY}, spec.LayoutID)
	if r.Y+r.CY > ctx.slideHeight-ctx.slideHeight/20 {
		return "cover byline overprints the subtitle: the layout's byline slot has no room to move below it"
	}
	box.Offset.X, box.Offset.Y, box.Extent.CX = r.X, r.Y, r.CX
	slot.ShapeProperties.Transform = &box
	return ""
}

// bylineClearOfSiblings moves a byline textbox below any other text placeholder
// of the slide it would overprint, nil when it then no longer fits above the
// bottom margin (go-slide-creator-4gpoz).
func (ctx *singlePassContext) bylineClearOfSiblings(shapes []shapeXML, b *coverByline) *coverByline {
	anchor, _, _ := coverTextShape(shapes)
	gap := int64(coverTextGapPt * types.EMUPerPoint)
	for range shapes {
		moved := false
		for i := range shapes {
			s := &shapes[i]
			t := s.ShapeProperties.Transform
			ph := s.NonVisualProperties.NvPr.Placeholder
			if s == anchor || t == nil || ph == nil || s.TextBody == nil || isTitleShape(s) || shapePlainText(s) == "" {
				continue
			}
			switch ph.Type {
			case "dt", "ftr", "sldNum", "pic":
				continue
			}
			ox := min(b.rect.X+b.rect.CX, t.Offset.X+t.Extent.CX) - max(b.rect.X, t.Offset.X)
			oy := min(b.rect.Y+b.rect.CY, t.Offset.Y+t.Extent.CY) - max(b.rect.Y, t.Offset.Y)
			if ox <= chromeCrossTolerance || oy <= chromeCrossTolerance {
				continue
			}
			b.rect.Y = t.Offset.Y + t.Extent.CY + gap
			moved = true
		}
		if !moved {
			break
		}
	}
	if b.rect.Y+b.rect.CY > ctx.slideHeight-ctx.slideHeight/20 {
		return nil
	}
	return b
}

// writeBylineSlot sets the byline as the only paragraph of the placeholder,
// keeping the alignment the layout gave it.
func writeBylineSlot(shape *shapeXML, byline string) {
	align := ""
	if len(shape.TextBody.Paragraphs) > 0 && shape.TextBody.Paragraphs[0].Properties != nil {
		align = shape.TextBody.Paragraphs[0].Properties.Algn
	}
	shape.textPlanned = true
	shape.TextBody.Paragraphs = []paragraphXML{{
		Properties: &paragraphPropertiesXML{Algn: align, Inner: `<a:buNone/>`},
		Runs:       []runXML{{Text: byline, RunProperties: &runPropertiesXML{Lang: "en-US"}}},
	}}
}

// coverTextShape is the populated shape the byline stacks under: the subtitle
// when it holds text, else the title.
func coverTextShape(shapes []shapeXML) (shape *shapeXML, text string, isTitle bool) {
	var title *shapeXML
	for i := range shapes {
		s := &shapes[i]
		if s.ShapeProperties.Transform == nil || s.TextBody == nil || s.NonVisualProperties.NvPr.Placeholder == nil {
			continue
		}
		if isTitleShape(s) {
			if title == nil {
				title = s
			}
			continue
		}
		switch s.NonVisualProperties.NvPr.Placeholder.Type {
		case "dt", "ftr", "sldNum", "pic":
			continue
		}
		if t := shapePlainText(s); t != "" && shape == nil {
			shape, text = s, t
		}
	}
	if shape != nil {
		return shape, text, false
	}
	return title, "", true
}

// shapePlainText is the shape's paragraphs joined by newlines.
func shapePlainText(s *shapeXML) string {
	var parts []string
	for _, p := range s.TextBody.Paragraphs {
		var b strings.Builder
		for _, r := range p.Runs {
			b.WriteString(r.Text)
		}
		if t := strings.TrimSpace(b.String()); t != "" {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, "\n")
}

// bylineBelowSubtitle places the byline in the line under the subtitle text,
// in the subtitle's width and alignment. ok is false when the slide has no
// room for it above the bottom margin.
func (ctx *singlePassContext) bylineBelowSubtitle(shapes []shapeXML, spec SlideSpec) (*coverByline, bool) {
	anchor, text, isTitle := coverTextShape(shapes)
	if anchor == nil {
		return nil, false
	}
	size := framedHPt(1600, ctx.slideFrameScale())
	font := ctx.themeForLayout(spec.LayoutID).bodyFont
	box := *anchor.ShapeProperties.Transform
	textBottom := box.Offset.Y + box.Extent.CY
	if !isTitle {
		textBottom = subtitleTextBottom(anchor, text, font)
	}
	// A subtitle slot narrower than the title would wrap the line: it takes the
	// title's span, as the subtitle itself does.
	for i := range shapes {
		t := shapes[i].ShapeProperties.Transform
		if !isTitleShape(&shapes[i]) || t == nil {
			continue
		}
		if t.Extent.CX > box.Extent.CX {
			box.Offset.X, box.Extent.CX = t.Offset.X, t.Extent.CX
		}
		// A title set below its subtitle ends the cover's text: the line goes
		// under the title, not across it.
		if !isTitle && t.Offset.Y >= textBottom && shapes[i].TextBody != nil {
			_, titleBottom := subtitleTextExtent(&shapes[i], shapePlainText(&shapes[i]), ctx.themeForLayout(spec.LayoutID).bodyFont, 11)
			textBottom = max(textBottom, titleBottom)
		}
	}
	byline := keepDatesTogether(spec.Byline)
	lIns, rIns := int64(91440), int64(91440)
	if bp := anchor.TextBody.BodyProperties; bp != nil {
		if bp.LIns != nil {
			lIns = *bp.LIns
		}
		if bp.RIns != nil {
			rIns = *bp.RIns
		}
	}
	lines := 1
	if m, err := textfit.MeasureRun(byline, font, float64(size)/100, box.Extent.CX-lIns-rIns, 0); err == nil && m.Lines > 1 {
		lines = m.Lines
	}
	h := int64(lines)*int64(size)*127*12/10 + 2*45720
	y := textBottom + 10*types.EMUPerPoint
	if y+h > ctx.slideHeight-ctx.slideHeight/20 {
		return nil, false
	}
	color := ""
	if hex := ctx.chromeTextColorForLayout(spec.LayoutID, 0); hex != "" {
		color = strings.TrimPrefix(hex, "#")
	}
	return &coverByline{
		rect:    pptx.RectEmu{X: box.Offset.X, Y: y, CX: box.Extent.CX, CY: h},
		text:    byline,
		sizeHPt: size, colorHex: color, insetL: lIns, insetR: rIns,
		align: eyebrowAlignment(anchor, ctx.masterXMLForLayout(spec.LayoutID)),
	}, true
}

// subtitleTextBottom is where the subtitle's text ends in its box, from the
// measured line count, the font size and the box's vertical anchor.
func subtitleTextBottom(shape *shapeXML, text, font string) int64 {
	_, bottom := subtitleTextExtent(shape, text, font, 12)
	if _, free := subtitleTextExtentFree(shape, text, font, 12); free > bottom {
		return free // wrapped text that outgrows its box ends where it ends
	}
	return bottom
}

// subtitleTextExtent is the top and bottom of shape's text in its box, from the
// measured line count, the font size and the box's vertical anchor; lineTenths
// is the line height in tenths of the font size (12 for body text, 11 for the
// tighter leading a title is set with).
func subtitleTextExtent(shape *shapeXML, text, font string, lineTenths int64) (top, bottom int64) {
	top, bottom = subtitleTextExtentFree(shape, text, font, lineTenths)
	if boxBottom := shape.ShapeProperties.Transform.Offset.Y + shape.ShapeProperties.Transform.Extent.CY; bottom > boxBottom && shape.anchoredTop() {
		bottom = boxBottom
	}
	return top, bottom
}

// anchoredTop reports a text box whose text starts at the top and so grows
// downward out of the box when it wraps long.
func (s *shapeXML) anchoredTop() bool {
	if s.TextBody == nil || s.TextBody.BodyProperties == nil {
		return true
	}
	return s.TextBody.BodyProperties.Anchor != "b" && s.TextBody.BodyProperties.Anchor != "ctr"
}

// subtitleTextExtentFree is subtitleTextExtent without the box as a limit: the
// text of a top-anchored box may end below it.
func subtitleTextExtentFree(shape *shapeXML, text, font string, lineTenths int64) (top, bottom int64) {
	size := extractFontSizeFromShape(shape)
	if size <= 0 {
		size = 2400
	}
	lines := 0
	for _, line := range strings.Split(text, "\n") {
		lines += max(1, subtitleLines(shape, line, font))
	}
	textH := int64(lines) * int64(size) * 127 * lineTenths / 10
	box := shape.ShapeProperties.Transform
	var tIns int64 = 45720
	anchor := ""
	if bp := shape.TextBody.BodyProperties; bp != nil {
		anchor = bp.Anchor
		if bp.TIns != nil {
			tIns = *bp.TIns
		}
	}
	boxBottom := box.Offset.Y + box.Extent.CY
	switch anchor {
	case "b":
		return boxBottom - textH, boxBottom
	case "ctr":
		top = box.Offset.Y + (box.Extent.CY-textH)/2
		return top, top + textH
	}
	top = box.Offset.Y + tIns
	return top, top + textH
}

// coverRulePt is the rule's thickness; coverRuleMinGapPt the least air it needs
// between the title's text and the subtitle's text, beside the rule itself.
const (
	coverRulePt       = 3.0
	coverRuleMinGapPt = 12.0
	// coverRuleMaxShiftPt is the most the subtitle moves down to make room.
	coverRuleMaxShiftPt = 14.0
)

// coverRuleRect is the short accent rule between a plain cover's title and its
// subtitle: a quarter of the title's width, in the title's alignment, centred in
// the gap the two texts leave. nil when the layout's artwork covers the ceiling
// (a branded cover), the slide carries a picture or background, there is no
// title and subtitle to separate, or the gap cannot hold the rule.
func (ctx *singlePassContext) coverRuleRect(shapes []shapeXML, spec SlideSpec) *pptx.RectEmu {
	if spec.Background != nil || ctx.layoutArtShare(spec.LayoutID) >= coverArtCeiling {
		return nil
	}
	for _, c := range spec.Content {
		if c.Type == ContentImage {
			return nil
		}
	}
	var title *shapeXML
	for i := range shapes {
		if isTitleShape(&shapes[i]) && shapes[i].ShapeProperties.Transform != nil && shapes[i].TextBody != nil {
			title = &shapes[i]
			break
		}
	}
	sub, subText, isTitle := coverTextShape(shapes)
	if title == nil || isTitle || sub == nil {
		return nil
	}
	font := ctx.themeForLayout(spec.LayoutID).bodyFont
	_, titleBottom := subtitleTextExtent(title, shapePlainText(title), font, 11)
	subTop, _ := subtitleTextExtent(sub, subText, font, 12)
	thick := int64(coverRulePt * types.EMUPerPoint)
	// The subtitle gives way for air: its box moves down by what the gap lacks,
	// when it can without leaving the slide's bottom margin.
	if lack := thick + int64(coverRuleMinGapPt*types.EMUPerPoint) - (subTop - titleBottom); lack > 0 {
		t := *sub.ShapeProperties.Transform
		if lack > int64(coverRuleMaxShiftPt*types.EMUPerPoint) || t.Offset.Y+t.Extent.CY+lack > ctx.slideHeight-ctx.slideHeight/20 {
			return nil
		}
		t.Offset.Y += lack
		sub.ShapeProperties.Transform = &t
		subTop += lack
	}
	box := *title.ShapeProperties.Transform
	width := box.Extent.CX / 4
	x := box.Offset.X + 91440
	switch eyebrowAlignment(title, ctx.masterXMLForLayout(spec.LayoutID)) {
	case "ctr":
		x = box.Offset.X + (box.Extent.CX-width)/2
	case "r":
		x = box.Offset.X + box.Extent.CX - 91440 - width
	}
	return &pptx.RectEmu{X: x, Y: titleBottom + (subTop-titleBottom-thick)/2, CX: width, CY: thick}
}

// coverAccentRect is the accent band for a plain cover, nil when the layout
// has artwork of its own, the slide has a picture or background, or neither
// edge is clear of the placeholders.
func (ctx *singlePassContext) coverAccentRect(shapes []shapeXML, spec SlideSpec) *pptx.RectEmu {
	if spec.Background != nil {
		return nil
	}
	for _, c := range spec.Content {
		if c.Type == ContentImage {
			return nil
		}
	}
	if ctx.layoutArtShare(spec.LayoutID) >= coverArtCeiling {
		return nil
	}
	w, h := ctx.slideWidth, ctx.slideHeight
	band := min(w*3/100, types.EMUPerInch*2/5)
	minX, maxY := w, int64(0)
	for i := range shapes {
		t := shapes[i].ShapeProperties.Transform
		if t == nil || shapes[i].NonVisualProperties.NvPr.Placeholder == nil {
			continue
		}
		minX = min(minX, t.Offset.X)
		maxY = max(maxY, t.Offset.Y+t.Extent.CY)
	}
	if minX >= band+types.EMUPerInch/4 {
		return &pptx.RectEmu{X: 0, Y: 0, CX: band, CY: h}
	}
	bar := min(h*3/100, types.EMUPerInch*2/5)
	if maxY <= h-bar-types.EMUPerInch/10 {
		return &pptx.RectEmu{X: 0, Y: h - bar, CX: w, CY: bar}
	}
	return nil
}

// layoutArtShare is the share of the slide the layout's own artwork (and its
// master's) covers.
func (ctx *singlePassContext) layoutArtShare(layoutID string) float64 {
	layoutData, err := ctx.readLayoutFile(layoutID)
	if err != nil {
		return 0
	}
	read := func(p string) ([]byte, error) { return utils.ReadFileFromZipIndex(ctx.templateIndex, p) }
	art := template.NewLayoutArt(layoutData, ctx.masterXMLForLayout(layoutID), LayoutPath(layoutID), ctx.masterPathForLayout(layoutID), read, ctx.themeForLayout(layoutID).colors, ctx.slideWidth, ctx.slideHeight)
	return art.PaintedFraction(ctx.slideWidth, ctx.slideHeight)
}

// insertCoverFurniture draws the planned accent band and byline into the
// marshalled slide, behind the placeholders.
func (ctx *singlePassContext) insertCoverFurniture(slideNum int, slideData []byte) ([]byte, error) {
	plan := ctx.coverPlans[slideNum]
	if plan == nil {
		return slideData, nil
	}
	alloc := pptx.NewShapeIDAllocator(slideData)
	var parts [][]byte
	if plan.rule != nil {
		xml, err := pptx.GenerateShape(pptx.ShapeOptions{ID: alloc.Alloc(), Name: "Cover Rule", Bounds: *plan.rule, Geometry: pptx.GeomRect, Fill: pptx.SchemeFill("accent1")})
		if err != nil {
			return nil, fmt.Errorf("slide %d: cover rule: %w", slideNum, err)
		}
		parts = append(parts, xml)
	}
	if plan.accent != nil {
		xml, err := pptx.GenerateShape(pptx.ShapeOptions{ID: alloc.Alloc(), Name: "Cover Accent", Bounds: *plan.accent, Geometry: pptx.GeomRect, Fill: pptx.SchemeFill("accent1")})
		if err != nil {
			return nil, fmt.Errorf("slide %d: cover accent: %w", slideNum, err)
		}
		parts = append(parts, xml)
	}
	if b := plan.byline; b != nil {
		b.rect = ctx.bylineClearOfArtwork(b.rect, ctx.slideContentMap[slideNum].LayoutID)
		color := pptx.SchemeFill("tx1")
		if b.colorHex != "" {
			color = pptx.SolidFill(b.colorHex)
		}
		name := b.name
		if name == "" {
			name = "Cover Byline"
		}
		xml, err := pptx.GenerateShape(pptx.ShapeOptions{
			ID: alloc.Alloc(), Name: name, Bounds: b.rect, Geometry: pptx.GeomRect, TxBox: true,
			Text: &pptx.TextBody{Wrap: "square", Anchor: "t", Insets: [4]int64{b.insetL, 45720, b.insetR, 45720}, Paragraphs: []pptx.Paragraph{{
				Align: b.align,
				Runs:  pptx.SplitInlineTags(pptx.Run{Text: b.text, FontSize: b.sizeHPt, Color: color, Lang: "en-US", FontFamily: "+mn-lt"}),
			}}},
		})
		if err != nil {
			return nil, fmt.Errorf("slide %d: cover byline: %w", slideNum, err)
		}
		parts = append(parts, xml)
	}
	return insertRawShapes(slideData, parts)
}

// bylineClearOfArtwork keeps a cover byline or section line off the artwork the
// layout draws (go-slide-creator-qoirm): a rect that crosses a picture or panel
// stops short of it on the side the artwork is on, else moves under it. The rect
// is returned unchanged when it clears the artwork already or no way of
// clearing it leaves a usable line.
func (ctx *singlePassContext) bylineClearOfArtwork(r pptx.RectEmu, layoutID string) pptx.RectEmu {
	minW := ctx.slideWidth / 5
	for _, a := range withoutFooterRules(ctx.footerObstaclesForLayout(layoutID)) {
		a.box = uprightBox(a.box)
		if a.kind == footerArtFill && a.box.Extent.CX*a.box.Extent.CY*3 > ctx.slideWidth*ctx.slideHeight {
			continue // the page's own colour
		}
		ax0, ay0 := a.box.Offset.X, a.box.Offset.Y
		ax1, ay1 := ax0+a.box.Extent.CX, ay0+a.box.Extent.CY
		if len(a.outline) > 0 {
			ax0, ay0 = int64(a.outline[0].x), int64(a.outline[0].y)
			ax1, ay1 = ax0, ay0
			for _, pt := range a.outline {
				ax0, ay0, ax1, ay1 = min(ax0, int64(pt.x)), min(ay0, int64(pt.y)), max(ax1, int64(pt.x)), max(ay1, int64(pt.y))
			}
		}
		ox := min(r.X+r.CX, ax1) - max(r.X, ax0)
		oy := min(r.Y+r.CY, ay1) - max(r.Y, ay0)
		if ox <= chromeCrossTolerance || oy <= chromeCrossTolerance {
			continue
		}
		leftFree, rightFree := ax0-footerArtGap-r.X, r.X+r.CX-(ax1+footerArtGap)
		switch {
		case leftFree >= minW && leftFree >= rightFree:
			r.CX = leftFree
		case rightFree >= minW:
			r.CX, r.X = rightFree, ax1+footerArtGap
		case ay1+footerArtGap+r.CY <= ctx.slideHeight-ctx.slideHeight/20:
			r.Y = ay1 + footerArtGap
		}
	}
	return r
}
