package generator

import (
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

// sourceNoteFontSize is the source attribution size in hundredths of a point,
// shared with every pattern that draws a source line. The note's geometry
// comes from the chrome frame's source band.
//
// It was 800 (8pt) in a raw #888888, right-aligned, while the patterns drew
// their own sources at 9-10pt dk1 on the left: one deck showed sources in
// three sizes and two corners depending on which pattern owned the slide
// (go-slide-creator-7eib). Pattern sources now lift into this zone, so it is
// the one place a generated slide shows attribution (go-slide-creator-cuszt).
const sourceNoteFontSize = int(patterns.SourceNoteSizePt * 100)

func generateLinkedSourceNoteShapeInBounds(sourceText string, shapeID uint32, bounds pptx.RectEmu, relID string, slideJump bool) string {
	return generateLinkedSourceNoteShapeAt(sourceText, shapeID, bounds, relID, slideJump, sourceNoteFontSize)
}

// generateLinkedSourceNoteShapeAt is the source note set in fontHPt hundredths
// of a point: the engine's 9pt scaled by the slide's frame scale on a poster or
// an oversize canvas (go-slide-creator-8gvch).
func generateLinkedSourceNoteShapeAt(sourceText string, shapeID uint32, bounds pptx.RectEmu, relID string, slideJump bool, fontHPt int) string {
	return generateLinkedSourceNoteShapeInk(sourceText, shapeID, bounds, relID, slideJump, fontHPt, "")
}

// generateLinkedSourceNoteShapeInk is the source note in a pinned ink: inkHex
// is a theme colour that reads on the page, "" keeps the engine's tx1 60/40
// (go-slide-creator-tp7cd).
func generateLinkedSourceNoteShapeInk(sourceText string, shapeID uint32, bounds pptx.RectEmu, relID string, slideJump bool, fontHPt int, inkHex string) string {
	ink := pptx.SchemeFill(patterns.SourceNoteScheme, pptx.LumMod(patterns.SourceNoteLumMod), pptx.LumOff(patterns.SourceNoteLumOff))
	if inkHex != "" {
		ink = pptx.SolidFill(strings.TrimPrefix(inkHex, "#"))
	}
	action := ""
	if slideJump {
		action = "ppaction://hlinksldjump"
	}
	b, err := pptx.GenerateShape(pptx.ShapeOptions{
		ID:       shapeID,
		Name:     "Source Note",
		Bounds:   bounds,
		Geometry: pptx.GeomRect,
		Fill:     pptx.NoFill(),
		TxBox:    true,
		Text: &pptx.TextBody{
			Wrap:   "square",
			Anchor: "t",
			// The same 0.1in left inset as the title and footer text boxes, so
			// the attribution's first glyph lines up with theirs on the grid.
			Insets: [4]int64{91440, 0, 0, 0},
			Paragraphs: []pptx.Paragraph{{
				Align: patterns.SourceNoteAlign,
				Runs: []pptx.Run{{
					Text:            sourceNoteText(sourceText),
					Lang:            "en-US",
					FontSize:        fontHPt,
					Italic:          true,
					Dirty:           true,
					Color:           ink,
					HyperlinkRelID:  relID,
					HyperlinkAction: action,
				}},
			}},
		},
	})
	if err != nil {
		return ""
	}
	return string(b)
}

// sourceNoteText labels a source line, without stuttering when the author
// already wrote the label. The rule lives in internal/patterns so the slide
// band and the patterns cannot disagree about it (go-slide-creator-xg48 found
// the stutter; go-slide-creator-7eib unified the surfaces).
func sourceNoteText(sourceText string) string {
	return patterns.SourceNoteText(sourceText)
}

func insertLinkedSourceNote(slideData []byte, sourceText string, bounds pptx.RectEmu, relID string, slideJump bool) ([]byte, error) {
	return insertLinkedSourceNoteAt(slideData, sourceText, bounds, relID, slideJump, sourceNoteFontSize, "")
}

func insertLinkedSourceNoteAt(slideData []byte, sourceText string, bounds pptx.RectEmu, relID string, slideJump bool, fontHPt int, inkHex string) ([]byte, error) {
	// Allocate a slide-unique ID above any existing shape (including shapes
	// injected earlier on this slide, which are already present in slideData).
	shapeXML := generateLinkedSourceNoteShapeInk(sourceText, findMaxShapeID(slideData)+1, bounds, relID, slideJump, fontHPt, inkHex)
	return pptx.InsertIntoSpTree(slideData, []byte(shapeXML), pptx.InsertAtEnd)
}

// sourceNoteInkForSlide returns "" when the source line's own ink (tx1 at
// 60/40, read through the layout's colour map) reads on the page under it, or
// the theme colour that does. The page is the layout's solid background or
// the slide's body panel; a gradient or picture page is judged from the tones
// measured under the band (go-slide-creator-tp7cd).
func (ctx *singlePassContext) sourceNoteInkForSlide(slideNum int, layoutID string) string {
	if layoutID == "" || !patterns.DarkPageRulesEnabled() {
		return ""
	}
	bgHex, ok := ctx.slideCanvasHex(slideNum, layoutID)
	if !ok {
		return ""
	}
	colors := ctx.themeForLayout(layoutID).colors
	if bgHex == "" {
		return ctx.takeawayInkOverBands(layoutID, colors)
	}
	return sourceNoteInkOn(bgHex, colors, ctx.colorMapForLayout(layoutID))
}

// sourceNoteInkOn is sourceNoteInkForSlide against a solid page colour.
func sourceNoteInkOn(bgHex string, colors []types.ThemeColor, colorMap map[string]string) string {
	tx1, _ := types.ThemeColorHex(patterns.SourceNoteScheme, colors, colorMap)
	c, err := svggen.ParseColor(tx1)
	if err != nil {
		return ""
	}
	h, sat, l := c.HSL()
	l = min(1, max(0, l*float64(patterns.SourceNoteLumMod)/100000+float64(patterns.SourceNoteLumOff)/100000))
	return chromeColorVerdict(bgHex, svggen.ColorFromHSL(h, sat, l).Hex(), colors, 0).hex
}
