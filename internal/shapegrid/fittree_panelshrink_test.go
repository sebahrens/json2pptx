package shapegrid

import (
	"encoding/json"
	"testing"

	"github.com/sebahrens/json2pptx/internal/pptx"
)

func panelTree(cy int64) *FitNode {
	cell := ResolvedCell{
		Kind:       CellKindShape,
		CellBounds: pptx.RectEmu{CY: cy},
		ShapeSpec: &ShapeSpec{
			Fill: json.RawMessage(`"accent1"`),
			Text: json.RawMessage(`"words"`),
		},
	}
	return &FitNode{Res: &ResolveResult{Cells: []ResolvedCell{cell}}}
}

func TestPanelBlocksShrink(t *testing.T) {
	legacy := panelTree(1000)
	if panelBlocksShrink(legacy, panelTree(950)) {
		t.Error("a 5% shorter panel is within tolerance")
	}
	if !panelBlocksShrink(legacy, panelTree(800)) {
		t.Error("a panel 20% shorter than legacy is a block shrink")
	}
	if panelBlocksShrink(panelTree(0), panelTree(0)) {
		t.Error("no panels, no shrink")
	}
}
