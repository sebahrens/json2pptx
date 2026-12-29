package generator

import (
	"encoding/xml"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/sebahrens/json2pptx/internal/textfit"

	"github.com/sebahrens/json2pptx/internal/types"
)

// The title's own placeholder may inherit letter spacing, size and color from
// its layout. A separate textbox lets the eyebrow retain a distinct visual
// role even in heavily customized templates.
const eyebrowGapEMU int64 = 6 * types.EMUPerPoint

var eyebrowListAlignmentRE = regexp.MustCompile(`<(?:(?:a:)?lvl1pPr)\b[^>]*\balgn="(l|ctr|r|just)"`)

func (ctx *singlePassContext) placeTitleEyebrow(slide *slideXML, eyebrow, layoutID string) error {
	fontSize := eyebrowFontSize(slide)
	return ctx.placeTitleBand(slide, eyebrow, layoutID, fontSize, eyebrowParagraph(eyebrow, fontSize, "l"), "Eyebrow", true)
}

// Section tracker typography (go-slide-creator-r3gsw): 10pt with +8%
// letter-spacing in accent1, set 6pt above the title.
const (
	trackerFontSizeHPt = 1000
	// trackerSpacingHPt is +8% of the 10pt size, in hundredths of a point.
	trackerSpacingHPt = 80
)

// placeTitleTracker renders chrome.tracker's running section name in the band
// above the title — the same slot an eyebrow uses, with the tracker's smaller,
// letter-spaced type. A slide with an authored eyebrow never reaches here. A
// title too short to give up the band keeps its full height and the tracker is
// skipped: it is optional chrome, and folding it into the title would change
// the title's own measured fit.
func (ctx *singlePassContext) placeTitleTracker(slide *slideXML, section, layoutID string) error {
	k := ctx.slideFrameScale()
	return ctx.placeTitleBand(slide, section, layoutID, framedHPt(trackerFontSizeHPt, k), trackerParagraphAt(section, "l", k), "Section Tracker", false)
}

func trackerParagraph(section string, alignment string) paragraphXML {
	return trackerParagraphAt(section, alignment, 1)
}

// trackerParagraphAt is the tracker label, its size and letter spacing scaled
// by the slide's frame scale k (1 within the reference size's tolerance).
func trackerParagraphAt(section string, alignment string, k float64) paragraphXML {
	return paragraphXML{
		Properties: &paragraphPropertiesXML{Algn: alignment, Inner: `<a:buNone/>`},
		Runs: []runXML{{
			Text: section,
			RunProperties: &runPropertiesXML{
				Lang:     "en-US",
				FontSize: fmt.Sprintf("%d", framedHPt(trackerFontSizeHPt, k)),
				Caps:     "none",
				Spacing:  fmt.Sprintf("%d", framedHPt(trackerSpacingHPt, k)),
				Inner:    `<a:solidFill><a:schemeClr val="accent1"/></a:solidFill><a:latin typeface="+mn-lt"/>`,
			},
		}},
	}
}

// placeTitleBand places a one-line label in its own textbox directly above the
// title placeholder, shortening the title from the top by the label height plus
// eyebrowGapEMU. A template-authored eyebrow slot takes precedence. When
// foldIntoTitle is set, a title without room keeps the label as a leading
// paragraph (the eyebrow's historical behaviour); otherwise the label is
// dropped.
func (ctx *singlePassContext) placeTitleBand(slide *slideXML, label, layoutID string, fontSize int, paragraph paragraphXML, shapeName string, foldIntoTitle bool) error {
	shapes := &slide.CommonSlideData.ShapeTree.Shapes
	eyebrow := label
	titleCount := 0
	for i := range *shapes {
		if isTitleShape(&(*shapes)[i]) {
			titleCount++
		}
	}

	// A template-authored eyebrow slot takes precedence over synthesized chrome.
	for i := range *shapes {
		shape := &(*shapes)[i]
		if !strings.Contains(strings.ToLower(shape.NonVisualProperties.ConnectionNonVisual.Name), "eyebrow") ||
			shape.ShapeProperties.Transform == nil || shape.NonVisualProperties.NvPr.Placeholder == nil ||
			(isTitleShape(shape) && titleCount == 1) {
			continue
		}
		paragraph.Properties.Algn = eyebrowAlignment(shape, ctx.masterXMLForLayout(layoutID))
		if !foldIntoTitle && !ctx.titleTrackerFits(label, layoutID, fontSize, paragraph.Properties.Algn, *shape.ShapeProperties.Transform, shape.TextBody) {
			return nil
		}
		if shape.TextBody == nil {
			shape.TextBody = &textBodyXML{}
		}
		shape.TextBody.Paragraphs = []paragraphXML{paragraph}
		if isTitleShape(shape) {
			// Keep the dedicated slot's authored geometry but remove its title
			// placeholder identity so subsequent "title" content resolves to
			// the actual main title instead of overwriting the eyebrow.
			shape.NonVisualProperties.NvPr.Placeholder = nil
			shape.NonVisualProperties.NonVisualShape.TxBox = true
		}
		return nil
	}

	for i := range *shapes {
		title := &(*shapes)[i]
		if !isTitleShape(title) {
			continue
		}
		if title.ShapeProperties.Transform == nil {
			if !foldIntoTitle {
				return nil
			}
			prependEyebrowParagraph(title, eyebrow, fontSize)
			return fmt.Errorf("title placeholder has no resolved bounds for a separate eyebrow textbox")
		}
		xfrm := title.ShapeProperties.Transform
		fontHeight := int64(fontSize) * 127 // hundredths of a point -> EMU
		// The label keeps 4pt under artwork at the top of the title box (a
		// master's bar): it moves down with the title (go-slide-creator-32fzf).
		drop := ctx.labelDrop(layoutID, *xfrm, fontHeight)
		reserve := drop + fontHeight + eyebrowGapEMU
		if xfrm.Extent.CY < reserve+fontHeight {
			// Preserve authored copy on unusually short custom layouts, while
			// reporting that the independent band could not be made safely.
			if !foldIntoTitle {
				return nil
			}
			prependEyebrowParagraph(title, eyebrow, fontSize)
			return fmt.Errorf("title placeholder is too short for a separate eyebrow textbox")
		}
		paragraph.Properties.Algn = eyebrowAlignment(title, ctx.masterXMLForLayout(layoutID))
		band := transformXML{Offset: xfrm.Offset, Extent: extentXML{CX: xfrm.Extent.CX, CY: fontHeight}}
		band.Offset.Y += drop
		if !foldIntoTitle && !ctx.titleTrackerFits(label, layoutID, fontSize, paragraph.Properties.Algn, band, nil) {
			return nil
		}
		nextID := titleBandShapeID(*shapes)
		eyebrowShape := shapeXML{
			NonVisualProperties: nonVisualPropertiesXML{
				ConnectionNonVisual: connectionNonVisualXML{ID: nextID, Name: shapeName},
				NonVisualShape:      nonVisualShapeXML{TxBox: true},
			},
			ShapeProperties: shapePropertiesXML{Transform: &band},
			TextBody: &textBodyXML{
				BodyProperties: &bodyPropertiesXML{Wrap: "none", Anchor: "ctr"},
				Paragraphs:     []paragraphXML{paragraph},
			},
		}
		xfrm.Offset.Y += reserve
		xfrm.Extent.CY -= reserve
		*shapes = append(*shapes, eyebrowShape)
		return nil
	}
	if !foldIntoTitle {
		return nil
	}
	return fmt.Errorf("eyebrow %q has no title placeholder", eyebrow)
}

// labelClearEMU is the air a running label keeps under artwork above it.
const labelClearEMU int64 = 4 * types.EMUPerPoint

// labelDrop is how far a one-line label set at the top of the title box must
// move down so its line starts labelClearEMU under the artwork the layout draws
// there: a bar across the top, or a mark behind the box's upper edge.
func (ctx *singlePassContext) labelDrop(layoutID string, title transformXML, fontHeight int64) int64 {
	l := ctx.profile.Layout(layoutID)
	if l == nil {
		return 0
	}
	y := title.Offset.Y
	// A line of text is about 1.2 times its size, centred in a box of the size.
	lineTop := y - fontHeight/10
	drop := int64(0)
	for _, d := range l.DecorRegions {
		end := d.Y + d.Height
		if d.Y > y || end > y+fontHeight || d.X >= title.Offset.X+title.Extent.CX || d.X+d.Width <= title.Offset.X {
			continue
		}
		drop = max(drop, end+labelClearEMU-lineTop)
	}
	return max(drop, 0)
}

// A no-wrap text box can paint past its extent. Reserve room for character
// spacing and renderer font substitution before adding the optional band.
func (ctx *singlePassContext) titleTrackerFits(label, layoutID string, fontSize int, alignment string, band transformXML, body *textBodyXML) bool {
	if strings.ContainsAny(label, "\r\n\t") {
		return false
	}
	const defaultInset = 91440
	left, right := int64(defaultInset), int64(defaultInset)
	if body != nil && body.BodyProperties != nil {
		if body.BodyProperties.LIns != nil {
			left = *body.BodyProperties.LIns
		}
		if body.BodyProperties.RIns != nil {
			right = *body.BodyProperties.RIns
		}
	}
	width, err := textfit.MeasureLineWidth(label, ctx.themeForLayout(layoutID).bodyFont, float64(fontSize)/100)
	spacing := int64(framedHPt(trackerSpacingHPt, ctx.slideFrameScale())) * 127
	width += width/10 + spacing*int64(utf8.RuneCountInString(label))
	available := band.Extent.CX - left - right
	if err != nil || width > available {
		return false
	}
	ink := band
	ink.Extent.CX = width
	ink.Offset.X += left
	switch alignment {
	case "ctr":
		ink.Offset.X += (available - width) / 2
	case "r":
		ink.Offset.X += available - width
	}
	// Leave breathing room for ascenders, descenders and glyph overhang.
	ink.Offset.X -= footerArtGap
	ink.Offset.Y -= footerArtGap
	ink.Extent.CX += 2 * footerArtGap
	ink.Extent.CY += 2 * footerArtGap
	for _, art := range ctx.footerObstaclesForLayout(layoutID) {
		if art.kind == footerArtFill && art.box.Extent.CX*art.box.Extent.CY*3 > ctx.slideWidth*ctx.slideHeight {
			continue // Background panel.
		}
		if footerBoxesOverlap(ink, uprightBox(art.box)) {
			return false
		}
	}
	return true
}

func eyebrowParagraph(eyebrow string, fontSize int, alignment string) paragraphXML {
	return paragraphXML{
		Properties: &paragraphPropertiesXML{Algn: alignment, Inner: `<a:buNone/>`},
		Runs: []runXML{{
			Text: eyebrow,
			RunProperties: &runPropertiesXML{
				Lang:     "en-US",
				FontSize: fmt.Sprintf("%d", fontSize),
				Bold:     "1",
				Caps:     "none",
				Inner:    `<a:solidFill><a:schemeClr val="accent1"/></a:solidFill><a:latin typeface="+mn-lt"/>`,
			},
		}},
	}
}

func eyebrowAlignment(title *shapeXML, master []byte) string {
	if title.TextBody != nil {
		for _, p := range title.TextBody.Paragraphs {
			if p.Properties != nil && p.Properties.Algn != "" {
				return p.Properties.Algn
			}
		}
		if title.TextBody.ListStyle != nil {
			if m := eyebrowListAlignmentRE.FindStringSubmatch(title.TextBody.ListStyle.Inner); len(m) == 2 {
				return m[1]
			}
		}
	}
	var doc struct {
		Styles struct {
			Title struct {
				Level struct {
					Alignment string `xml:"algn,attr"`
				} `xml:"lvl1pPr"`
			} `xml:"titleStyle"`
		} `xml:"txStyles"`
	}
	if err := xml.Unmarshal(master, &doc); err == nil && doc.Styles.Title.Level.Alignment != "" {
		return doc.Styles.Title.Level.Alignment
	}
	return "l"
}

func titleBandShapeID(shapes []shapeXML) uint32 {
	var nextID uint32
	for j := range shapes {
		if id := shapes[j].NonVisualProperties.ConnectionNonVisual.ID; id >= nextID {
			nextID = id + 1
		}
	}
	if nextID == 0 {
		nextID = 1
	}
	return nextID
}
