package main

import (
	"encoding/json"
	"testing"

	"github.com/sebahrens/json2pptx/internal/gridgeom"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
)

// A pattern's content-sized box (bounds relative to the content area, shorter
// than it) is fitted in the slide's free zone: the grid carries the content
// area as its FitZone, in generation (prepareShapeGrid) and in preflight
// (structural grid) alike. A user-placed block (vertical_align stretch) and a
// block with no box keep their own bounds as the zone (go-slide-creator-3871a).
func TestContentSizedBoxFitsInTheFreeZone(t *testing.T) {
	zone := shapegrid.ContentZone{
		TitleBottom: 1_500_000, FooterTop: 6_500_000, LeftMargin: 600_000, RightEdge: 11_000_000,
		SlideWidth: shapegrid.DefaultSlideWidthEMU, SlideHeight: shapegrid.DefaultSlideHeightEMU,
	}
	content := shapegrid.DefaultBoundsFromZone(zone, gridChromeGapPt)
	rows := func() []GridRowInput {
		return []GridRowInput{{Cells: []*GridCellInput{{Shape: &ShapeSpecInput{Geometry: "rect", Text: json.RawMessage(`"Step"`)}}}}}
	}
	box := func(h float64, align string) *ShapeGridInput {
		return &ShapeGridInput{Columns: json.RawMessage(`1`), Rows: rows(), Bounds: &GridBoundsInput{Width: 100, Height: h}, BoundsRelativeToContentArea: true, VerticalAlign: align}
	}
	cases := []struct {
		name  string
		input *ShapeGridInput
		want  bool
	}{
		{"pattern box", box(40, "auto"), true},
		{"pattern box, centred", box(40, "center"), true},
		{"user placed (stretch)", box(40, "stretch"), false},
		{"box as tall as the area", box(100, "auto"), false},
		{"unset alignment is stretch", box(40, ""), false},
		{"no box", &ShapeGridInput{Columns: json.RawMessage(`1`), Rows: rows()}, false},
	}
	for _, c := range cases {
		p, err := prepareShapeGrid(c.input, nil, &zone, shapegrid.DefaultSlideWidthEMU, shapegrid.DefaultSlideHeightEMU, nil, true)
		if err != nil || p == nil {
			t.Fatalf("%s: prepare: %v", c.name, err)
		}
		if got := p.grid.FitFrame().CY > p.grid.Bounds.CY; got != c.want {
			t.Errorf("%s: fit zone taller than the box = %v, want %v", c.name, got, c.want)
		}
		if c.want && (p.grid.FitFrame().Y != content.Y || p.grid.FitFrame().CY != content.CY) {
			t.Errorf("%s: fit zone %+v, want the content area %+v", c.name, p.grid.FitFrame(), content)
		}
		sg := gridgeom.StructuralGrid(c.input, nil, &zone, shapegrid.DefaultSlideWidthEMU, shapegrid.DefaultSlideHeightEMU)
		if sg == nil || sg.FitFrame() != p.grid.FitFrame() {
			t.Errorf("%s: preflight and generation fit in different zones", c.name)
		}
	}
}
