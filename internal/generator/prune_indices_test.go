package generator

import (
	"errors"
	"strings"
	"testing"
)

// A sticker the layout has no room for (title starts at the top edge and is
// too short to give up the band) is reported as errStickerNoFit and leaves
// the title untouched, so the slide preparation can drop it with a finding
// instead of failing the deck (go-slide-creator-8vuc3).
func TestPlaceStickerNoRoomLeavesTitleAndShapes(t *testing.T) {
	ctx := &singlePassContext{SlideContext: SlideContext{slideWidth: 12192000, slideHeight: 6858000}}
	title := columnShape("title", 600000)
	title.NonVisualProperties.NvPr.Placeholder = &placeholderXML{Type: "title"}
	title.ShapeProperties.Transform.Offset.Y = 0
	title.ShapeProperties.Transform.Extent.CY = 300000
	slide := &slideXML{}
	slide.CommonSlideData.ShapeTree.Shapes = []shapeXML{title}
	err := ctx.placeSticker(slide, "Preliminary", "")
	if !errors.Is(err, errStickerNoFit) {
		t.Fatalf("err = %v, want errStickerNoFit", err)
	}
	shapes := slide.CommonSlideData.ShapeTree.Shapes
	if len(shapes) != 1 || shapes[0].ShapeProperties.Transform.Offset.Y != 0 || shapes[0].ShapeProperties.Transform.Extent.CY != 300000 {
		t.Errorf("a dropped sticker moved or added shapes: %+v", shapes)
	}
}

// Table frames keep the authored placeholder id as their name, and unplaced
// tables get distinct "Table <n>" names (go-slide-creator-b1my8).
func TestInsertTableFramesNamesFrames(t *testing.T) {
	slide := []byte(`<p:sld><p:cSld><p:spTree></p:spTree></p:cSld></p:sld>`)
	frame := `<p:graphicFrame><p:nvGraphicFramePr><p:cNvPr id="4" name="Table 1"/></p:nvGraphicFramePr></p:graphicFrame>`
	got, err := insertTableFrames(slide, []tableInsert{{graphicFrameXML: frame, name: "table"}, {graphicFrameXML: frame, name: "table_2"}, {graphicFrameXML: frame}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`name="table"`, `name="table_2"`, `name="Table 3"`} {
		if !strings.Contains(string(got), want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
}

// TestPruneSlideRemovalsUseUnfilteredIndices: tables, pictures, native SVG and
// panels each record the index of their placeholder in the unfiltered shape
// list; a slide with a table frame and pictures must lose exactly those
// placeholders and keep every populated one (go-slide-creator-ue9tg).
func TestPruneSlideRemovalsUseUnfilteredIndices(t *testing.T) {
	ph := func(name, typ, text string) shapeXML {
		s := shapeXML{NonVisualProperties: nonVisualPropertiesXML{NvPr: nvPrXML{Placeholder: &placeholderXML{Type: typ}}}}
		s.NonVisualProperties.ConnectionNonVisual.Name = name
		if text != "" {
			s.TextBody = &textBodyXML{Paragraphs: []paragraphXML{{Runs: []runXML{{Text: text}}}}}
		}
		return s
	}
	slide := &slideXML{}
	slide.CommonSlideData.ShapeTree.Shapes = []shapeXML{
		ph("title", "title", "MARK_title"),
		ph("image", "pic", ""),
		ph("body", "body", ""), // replaced by a table
		ph("image_2", "pic", ""),
		ph("body_2", "body", "MARK_body_2"),
	}
	ctx := newSinglePassContext("", nil, nil, false, nil)
	ctx.tableInserts[1] = []tableInsert{{placeholderIdx: 2}}
	ctx.slideRelUpdates[1] = []mediaRel{{placeholderIdx: 1}, {placeholderIdx: 3}}

	got, _ := ctx.pruneSlide(1, slide)
	var names []string
	for _, s := range got.CommonSlideData.ShapeTree.Shapes {
		names = append(names, s.NonVisualProperties.ConnectionNonVisual.Name)
	}
	if len(names) != 2 || names[0] != "title" || names[1] != "body_2" {
		t.Errorf("surviving shapes = %v, want [title body_2]", names)
	}
}
