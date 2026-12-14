package generator

import "testing"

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
