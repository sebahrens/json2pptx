package slides

import (
	"encoding/json"
	"fmt"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/jsonschema"
)

// A case study on a picture layout with one text placeholder
// (go-slide-creator-qcxei). Folding the kicker, heading, caption and result
// figures into that one placeholder flattened the story into a list. Instead
// the picture stays in the layout's own picture placeholder, with the caption
// set under it, and the text column is drawn in the text placeholder's frame:
// kicker, heading, body, bullets and the results as large figures.

const (
	imageCaseColumnEyebrowPt = 12
	imageCaseColumnHeadingPt = 18
	imageCaseColumnBodyPt    = 14
	imageCaseColumnFigurePt  = 28
	imageCaseColumnLabelPt   = 12
	// imageCaseColumnFigureRowPt holds a figure over its label.
	imageCaseColumnFigureRowPt = 72
)

type columnPara struct {
	Content    string  `json:"content"`
	Size       float64 `json:"size"`
	Bold       bool    `json:"bold,omitempty"`
	Color      string  `json:"color,omitempty"`
	SpaceAfter float64 `json:"space_after,omitempty"`
	Bullet     bool    `json:"bullet,omitempty"`
}

func columnCell(paras []columnPara) *deckinput.GridCellInput {
	// The column starts on the picture's top edge and the frame's left edge.
	text, _ := json.Marshal(struct {
		Paragraphs    []columnPara `json:"paragraphs"`
		Align         string       `json:"align"`
		VerticalAlign string       `json:"vertical_align"`
		InsetTop      float64      `json:"inset_top"`
		InsetBottom   float64      `json:"inset_bottom"`
	}{Paragraphs: paras, Align: "l", VerticalAlign: "t"})
	return &deckinput.GridCellInput{Shape: &deckinput.ShapeSpecInput{Geometry: "rect", Fill: json.RawMessage(`"none"`), Text: text}}
}

// composeImageCase builds the slide described above. ok is false for any other
// kind, when the layout has a slot of its own for every part of the story (the
// placeholders then carry it), or when its frames are not known.
func composeImageCase(kind string, in Input, l KindLayout) (*deckinput.SlideInput, []SourceLink, bool) {
	box, measured := l.Boxes["body"]
	if kind != "image_case" || !measured || l.SlideW <= 0 || l.SlideH <= 0 || !l.hasSlot("image") {
		return nil, nil, false
	}
	v := imageCaseFrom(in.Body)
	if v.Image == nil || !(v.Heading != "" && !l.hasSlot("heading") || v.Eyebrow != "" && !l.hasSlot("eyebrow") ||
		v.Caption != "" && !l.hasSlot("caption") || len(v.Metrics) > 0 && !l.hasSlot("metrics")) {
		return nil, nil, false
	}

	slide := &deckinput.SlideInput{SlideType: "content", LayoutID: l.LayoutID, OptionalPictureSlots: l.Implicit}
	var links []SourceLink
	if in.Title != "" {
		links = append(links, appendSlotField(slide, in, l, slotField{Slot: "title", Sem: ".title", Text: in.Title})...)
	}
	links = append(links, appendSlotField(slide, in, l, slotField{Slot: "image", Sem: ".image", Image: v.Image, Text: firstNonEmpty(v.Caption, v.ImageLabel, v.Heading)})...)
	slide.Content[len(slide.Content)-1].ImageValue.Caption = v.Caption

	var paras []columnPara
	if v.Eyebrow != "" {
		paras = append(paras, columnPara{Content: v.Eyebrow, Size: imageCaseColumnEyebrowPt, Bold: true, Color: "accent1", SpaceAfter: 4})
	}
	if v.Heading != "" {
		paras = append(paras, columnPara{Content: v.Heading, Size: imageCaseColumnHeadingPt, Bold: true, Color: "dk2", SpaceAfter: 6})
	}
	if v.Body != "" {
		paras = append(paras, columnPara{Content: v.Body, Size: imageCaseColumnBodyPt, Color: "dk1", SpaceAfter: 6})
	}
	for _, b := range v.Bullets {
		paras = append(paras, columnPara{Content: b, Size: imageCaseColumnBodyPt, Color: "dk1", SpaceAfter: 4, Bullet: true})
	}

	story := columnCell(paras)
	columns := max(len(v.Metrics), 1)
	story.ColSpan = columns
	grid := &deckinput.ShapeGridInput{
		Columns: json.RawMessage(fmt.Sprintf("%d", columns)),
		Bounds: &jsonschema.GridBoundsInput{
			X:      100 * float64(box.XEMU) / float64(l.SlideW),
			Y:      100 * float64(box.YEMU) / float64(l.SlideH),
			Width:  100 * float64(box.WidthEMU) / float64(l.SlideW),
			Height: 100 * float64(box.HeightEMU) / float64(l.SlideH),
		},
		Rows: []deckinput.GridRowInput{{Cells: []*deckinput.GridCellInput{story}}},
	}
	if len(v.Metrics) > 0 {
		cells := make([]*deckinput.GridCellInput, len(v.Metrics))
		for i, m := range v.Metrics {
			cells[i] = columnCell([]columnPara{
				{Content: m.Value, Size: imageCaseColumnFigurePt, Bold: true, Color: "accent1"},
				{Content: m.Label, Size: imageCaseColumnLabelPt, Color: "dk1"},
			})
		}
		grid.Rows = append(grid.Rows, deckinput.GridRowInput{MinHeight: imageCaseColumnFigureRowPt, MaxHeight: imageCaseColumnFigureRowPt, Cells: cells})
	}
	slide.ShapeGrid = grid
	links = append(links, SourceLink{RawPath: in.rawSlide() + ".shape_grid", SemanticPath: in.semSlide() + ".body"})
	links = append(links, applyTakeaway(slide, in)...)
	return slide, links, true
}
