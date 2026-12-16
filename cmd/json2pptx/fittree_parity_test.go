package main

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/sebahrens/json2pptx/internal/gridgeom"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
)

// fitTreeParityGrid is a slide block of three columns, each hosting a nested
// grid of text shapes and one hosting a grid of its own: a tree three levels
// deep, so ids, peers and bounds all have to survive the split into resolve,
// fit and write.
func fitTreeParityGrid(t *testing.T) *ShapeGridInput {
	t.Helper()
	cell := func(text string) string {
		return `{"shape":{"geometry":"rect","fill":"accent1","text":"` + text + `"}}`
	}
	nested := func(a, b string) string {
		return `{"grid":{"rows":[{"cells":[` + cell(a) + `]},{"cells":[` + cell(b) + `]}]}}`
	}
	deep := `{"grid":{"rows":[{"cells":[` + nested("Deep one", "Deep two") + `]},{"cells":[` + cell("Under the deep grid") + `]}]}}`
	raw := `{"rows":[{"cells":[` + nested("First column heading", "A longer line of supporting text for the first column") + `,` +
		nested("Second", "Short") + `,` + deep + `]}]}`
	var in ShapeGridInput
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		t.Fatal(err)
	}
	return &in
}

func fitTreeParityZone() *shapegrid.ContentZone {
	return &shapegrid.ContentZone{TitleBottom: 1500000, FooterTop: 6300000, LeftMargin: 600000, RightEdge: 11592000, SlideWidth: 12192000, SlideHeight: 6858000, BodyPt: 18}
}

// nudgeNested stands in for a real fit pass: it moves every cell of every
// nested grid down, so the tree a pass writes into differs from the one the
// walkers would resolve afresh.
func nudgeNested(root *shapegrid.FitNode, _ shapegrid.FitParams) (shapegrid.FitResult, error) {
	const dy = 3 * 12700
	var walk func(n *shapegrid.FitNode, depth int)
	walk = func(n *shapegrid.FitNode, depth int) {
		if depth > 0 {
			for i := range n.Res.Cells {
				n.Res.Cells[i].Bounds.Y += dy
				n.Res.Cells[i].CellBounds.Y += dy
			}
		}
		for i := range n.Res.Cells {
			if c, ok := n.Children[i]; ok {
				walk(c, depth+1)
			}
		}
	}
	walk(root, 0)
	return shapegrid.FitResult{Scale: 1, Accepted: true}, nil
}

// structuralNested resolves the grid as the preflight walkers do and returns
// the cells of every nested grid, depth first, in the order they descend.
func structuralNested(in *ShapeGridInput, zone *shapegrid.ContentZone) [][]shapegrid.ResolvedCell {
	var nested [][]shapegrid.ResolvedCell
	var walk func(g *ShapeGridInput, res *shapegrid.ResolveResult)
	walk = func(g *ShapeGridInput, res *shapegrid.ResolveResult) {
		for _, rc := range res.Cells {
			if rc.Kind != shapegrid.CellKindSubGrid {
				continue
			}
			src := gridCellAtResolved(g, rc.RowIdx, rc.ColIdx)
			if src == nil || src.Grid == nil {
				continue
			}
			b := subGridBounds(rc.Bounds)
			sub := resolveGridForStructural(src.Grid, &b, nil, zone.SlideWidth, zone.SlideHeight, res.SubGridPeers)
			if sub == nil {
				continue
			}
			nested = append(nested, sub.Cells)
			walk(src.Grid, sub)
		}
	}
	walk(in, resolveGridForStructural(in, nil, zone, zone.SlideWidth, zone.SlideHeight))
	return nested
}

// generatedCells writes the grid as a slide block and returns the result: the
// parent's cells followed by each nested grid's, depth first.
func generatedCells(t *testing.T, in *ShapeGridInput, zone *shapegrid.ContentZone) *ShapeGridResult {
	t.Helper()
	out, err := resolveShapeGrid(in, pptx.NewShapeIDAllocator(nil), nil, zone, zone.SlideWidth, zone.SlideHeight, nil)
	if err != nil || out == nil {
		t.Fatalf("resolveShapeGrid: %v", err)
	}
	return out
}

func cellFrames(cells []shapegrid.ResolvedCell) [][4]int64 {
	var out [][4]int64
	for _, c := range cells {
		if c.Kind == shapegrid.CellKindSubGrid {
			continue
		}
		out = append(out, [4]int64{c.Bounds.X, c.Bounds.Y, c.Bounds.CX, c.Bounds.CY})
	}
	return out
}

// The post-layout fit pass runs on one tree whether the slide is being written
// or preflighted: what a pass leaves in a nested grid is what generation writes
// and what validate's walkers read (go-slide-creator-3871a).
func TestFitTreeValidateAndGenerateAgree(t *testing.T) {
	zone := fitTreeParityZone()

	t.Setenv(gridgeom.FitTreeEnvVar, "0")
	off := generatedCells(t, fitTreeParityGrid(t), zone)
	t.Setenv(gridgeom.FitTreeEnvVar, "1")

	// With a no-op pass the fitted flow writes what the unfitted one does (the
	// real pass changes the geometry on purpose).
	restore := gridgeom.SetFitTreeForTest(func(*shapegrid.FitNode, shapegrid.FitParams) (shapegrid.FitResult, error) {
		return shapegrid.FitResult{Scale: 1}, nil
	})
	on := generatedCells(t, fitTreeParityGrid(t), zone)
	restore()
	if got, want := cellFrames(on.Cells), cellFrames(off.Cells); !reflect.DeepEqual(got, want) {
		t.Fatalf("FitTree on with the no-op pass moved cells:\n got %v\nwant %v", got, want)
	}
	if !reflect.DeepEqual(on.Shapes, off.Shapes) {
		t.Fatal("FitTree on with the no-op pass changed the written shapes (ids or geometry)")
	}

	// A pass that edits the nested grids reaches the shapes and the walkers alike.
	defer gridgeom.SetFitTreeForTest(nudgeNested)()
	in := fitTreeParityGrid(t)
	fitted := generatedCells(t, in, zone)
	// FitBeatsLegacy decides whether the pass owns the slide. The stand-in pass
	// only moves cells, so it may be declined; either way validate and generate
	// must agree: accepted, the moved tree is what gets written; declined, the
	// legacy fit is written in both.
	moved := !reflect.DeepEqual(cellFrames(fitted.Cells), cellFrames(off.Cells))
	if moved {
		if reflect.DeepEqual(fitted.Shapes, off.Shapes) {
			t.Fatal("the pass moved cells but the written shapes did not follow")
		}
	} else {
		t.Log("FitBeatsLegacy declined the stand-in pass: generation keeps the legacy fit")
		if !reflect.DeepEqual(fitted.Shapes, off.Shapes) {
			t.Fatal("a declined fit changed the written shapes")
		}
	}
	var walked []shapegrid.ResolvedCell
	for _, n := range structuralNested(in, zone) {
		walked = append(walked, n...)
	}
	if len(walked) == 0 || len(walked) > len(fitted.Cells) {
		t.Fatalf("the walkers found %d nested cells, generation reports %d in all", len(walked), len(fitted.Cells))
	}
	tail := fitted.Cells[len(fitted.Cells)-len(walked):]
	if g, w := cellFrames(tail), cellFrames(walked); !reflect.DeepEqual(g, w) {
		t.Errorf("validate and generate disagree on nested cells:\n generate %v\n validate %v", g, w)
	}
}
