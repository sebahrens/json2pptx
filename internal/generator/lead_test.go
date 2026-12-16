package generator

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/types"
)

func leadTestShape(phType string, y, cy int64) shapeXML {
	var s shapeXML
	s.NonVisualProperties.NvPr.Placeholder = &placeholderXML{Type: phType}
	s.ShapeProperties.Transform = &transformXML{Offset: offsetXML{X: 600000, Y: y}, Extent: extentXML{CX: 10900000, CY: cy}}
	return s
}

// placeLead plans the drawn line and moves a body that starts above its bottom
// edge down, leaving the title and the footer alone (go-slide-creator-f99vp).
func TestPlaceLeadClearsTheBody(t *testing.T) {
	var slide slideXML
	slide.CommonSlideData.ShapeTree.Shapes = []shapeXML{
		leadTestShape("title", 400000, 900000),
		leadTestShape("body", 1400000, 4400000),
		leadTestShape("ftr", 6300000, 300000),
	}
	rect := pptx.RectEmu{X: 690000, Y: 1250000, CX: 10800000, CY: 264160}
	ctx := &singlePassContext{}
	ctx.placeLead(&slide, SlideSpec{Lead: "Group revenue by quarter", LeadRect: &rect}, 1)

	shapes := slide.CommonSlideData.ShapeTree.Shapes
	clear := rect.Y + rect.CY + int64(leadGapPt*types.EMUPerPoint)
	body := shapes[1].ShapeProperties.Transform
	if body.Offset.Y != clear {
		t.Errorf("body top = %d, want %d", body.Offset.Y, clear)
	}
	if bottom := body.Offset.Y + body.Extent.CY; bottom != 1400000+4400000 {
		t.Errorf("body bottom moved to %d", bottom)
	}
	if shapes[0].ShapeProperties.Transform.Offset.Y != 400000 || shapes[2].ShapeProperties.Transform.Offset.Y != 6300000 {
		t.Errorf("title or footer moved")
	}
	plan := ctx.coverPlans[1]
	if plan == nil || plan.byline == nil || plan.byline.name != "Lead Line" || plan.byline.text != "Group revenue by quarter" {
		t.Fatalf("no lead line planned: %+v", plan)
	}
}
