package generator

import (
	"fmt"
	"math"
	"unicode/utf8"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A picture caption (image_value.caption) is one italic line or two set under
// the picture, inside the frame the picture would have filled, so it stays
// attached to it (go-slide-creator-qcxei).

const (
	pictureCaptionHPt     = 1200
	pictureCaptionGapEMU  = int64(4 * 12700)
	pictureCaptionPadEMU  = int64(2 * 12700)
	pictureCaptionMaxRows = 3
)

type pictureCaption struct {
	text   string
	bounds pptx.RectEmu
}

// reservePictureCaption shortens the picture frame by the caption's height and
// records the caption for the strip that frees.
func (ctx *singlePassContext) reservePictureCaption(slideNum int, frame types.BoundingBox, text string) types.BoundingBox {
	hpt := framedHPt(pictureCaptionHPt, ctx.slideFrameScale())
	pt := float64(hpt) / 100
	// An italic glyph averages about half the type size.
	rows := math.Ceil(float64(utf8.RuneCountInString(text)) * pt * 0.5 * 12700 / math.Max(float64(frame.Width), 1))
	rows = math.Min(math.Max(rows, 1), pictureCaptionMaxRows)
	height := int64(rows*pt*1.2*12700) + 2*pictureCaptionPadEMU
	if height+pictureCaptionGapEMU >= frame.Height/2 {
		ctx.warnings = append(ctx.warnings, fmt.Sprintf("slide %d: picture frame too small for its caption; caption not drawn: %q", slideNum, text))
		return frame
	}
	frame.Height -= height + pictureCaptionGapEMU
	ctx.slideCaptions[slideNum] = append(ctx.slideCaptions[slideNum], pictureCaption{
		text:   text,
		bounds: pptx.RectEmu{X: frame.X, Y: frame.Y + frame.Height + pictureCaptionGapEMU, CX: frame.Width, CY: height},
	})
	return frame
}

// insertPictureCaptions writes the slide's picture captions.
func (ctx *singlePassContext) insertPictureCaptions(slideNum int, slideData []byte) ([]byte, error) {
	for _, c := range ctx.slideCaptions[slideNum] {
		run := pptx.Run{Text: c.text, FontSize: framedHPt(pictureCaptionHPt, ctx.slideFrameScale()), Italic: true}
		if ink := ctx.takeawayInkForSlide(slideNum, ctx.slideContentMap[slideNum].LayoutID); ink != "" {
			run.Color = pptx.SolidFill(ink)
		}
		shape, err := pptx.GenerateShape(pptx.ShapeOptions{
			ID:       findMaxShapeID(slideData) + 1,
			Name:     "Picture Caption",
			Bounds:   c.bounds,
			Geometry: pptx.GeomRect,
			Fill:     pptx.NoFill(),
			Line:     pptx.NoLine(),
			TxBox:    true,
			Text: &pptx.TextBody{
				Wrap: "square", Anchor: "t",
				Insets:     [4]int64{0, pictureCaptionPadEMU, 0, pictureCaptionPadEMU},
				Paragraphs: []pptx.Paragraph{{Runs: []pptx.Run{run}}},
			},
		})
		if err != nil {
			return nil, err
		}
		if slideData, err = pptx.InsertIntoSpTree(slideData, shape, pptx.InsertAtEnd); err != nil {
			return nil, err
		}
	}
	return slideData, nil
}
