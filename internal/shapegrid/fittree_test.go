package shapegrid

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/pptx"
)

func TestFitTreeStubIsNoOp(t *testing.T) {
	zone := pptx.RectEmu{X: 0, Y: 0, CX: 9000000, CY: 4000000}
	bounds := pptx.RectEmu{X: 0, Y: 0, CX: 1000, CY: 2000000}
	res := &ResolveResult{Cells: []ResolvedCell{{Bounds: bounds}}}
	root := &FitNode{Grid: &Grid{}, Res: res}
	got, err := FitTree(root, DefaultFitParams(zone))
	if err != nil {
		t.Fatal(err)
	}
	if got.Scale != 1 || got.Accepted || got.Fill != 0.5 {
		t.Fatalf("got %+v, want Scale 1, Accepted false, Fill 0.5", got)
	}
	if res.Cells[0].Bounds != bounds {
		t.Fatal("stub changed the tree")
	}
	if (Grid{}).FitPolicy != FitFull || (Grid{}).FitTree {
		t.Fatal("zero Grid must be FitFull with FitTree off")
	}
	if _, err := FitTree(nil, DefaultFitParams(zone)); err != nil {
		t.Fatal(err)
	}
}
