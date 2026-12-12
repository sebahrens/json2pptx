package generator

import (
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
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
					Color:           pptx.SchemeFill(patterns.SourceNoteScheme, pptx.LumMod(patterns.SourceNoteLumMod), pptx.LumOff(patterns.SourceNoteLumOff)),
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
	return insertLinkedSourceNoteAt(slideData, sourceText, bounds, relID, slideJump, sourceNoteFontSize)
}

func insertLinkedSourceNoteAt(slideData []byte, sourceText string, bounds pptx.RectEmu, relID string, slideJump bool, fontHPt int) ([]byte, error) {
	// Allocate a slide-unique ID above any existing shape (including shapes
	// injected earlier on this slide, which are already present in slideData).
	shapeXML := generateLinkedSourceNoteShapeAt(sourceText, findMaxShapeID(slideData)+1, bounds, relID, slideJump, fontHPt)
	return pptx.InsertIntoSpTree(slideData, []byte(shapeXML), pptx.InsertAtEnd)
}
