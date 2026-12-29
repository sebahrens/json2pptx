package shapegrid

import (
	"encoding/json"
	"testing"

	"github.com/sebahrens/json2pptx/internal/pptx"
)

func openKPICell(value string, divider bool) Cell {
	c := Cell{ColSpan: 1, RowSpan: 1, Shape: &ShapeSpec{
		Geometry: "rect", Fill: json.RawMessage(`"none"`),
		Text: json.RawMessage(`{"vertical_align":"ctr","paragraphs":[{"content":"` + value + `","size":40},{"content":"Caption","size":14},{"content":" ","size":11}]}`),
	}}
	if divider {
		c.AccentBar = &AccentBarSpec{Position: "left", Color: "dk1", Width: 0.75}
	}
	return c
}

// The hairline between two open KPI cells runs the height of their figure and
// caption, not of the cell (go-slide-creator-223p7).
func TestOpenDividersHugTheRowText(t *testing.T) {
	const cellH = 4000000
	res, err := Resolve(&Grid{
		Bounds:  pptx.RectEmu{CX: 10000000, CY: cellH},
		Columns: []float64{50, 50},
		Rows:    []Row{{Cells: []Cell{openKPICell("11,800", false), openKPICell("14%", true)}}},
	}, pptx.NewShapeIDAllocator(nil))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.AccentBars) != 1 {
		t.Fatalf("accent bars = %d, want 1", len(res.AccentBars))
	}
	bar := res.AccentBars[0].Bounds
	// 40pt + 14pt lines and 12pt of overshoot each end are under 100pt.
	if bar.CY >= PtToEMU(100) || bar.CY <= PtToEMU(60) {
		t.Errorf("divider height = %d EMU in a %d EMU cell, want the text's height", bar.CY, cellH)
	}
	if mid := bar.Y + bar.CY/2; mid < cellH/2-PtToEMU(10) || mid > cellH/2+PtToEMU(10) {
		t.Errorf("divider centred at %d, want the middle of the centred text", mid)
	}
}

// Two text panels side by side are two nested grids; their text takes one
// centring inset, so it starts on one line (go-slide-creator-56991).
func TestCenterOpenRowsSharesTheInsetAcrossPanels(t *testing.T) {
	panel := func(x int64, text string) *FitNode {
		g := &Grid{
			Bounds:  pptx.RectEmu{X: x, CX: 4000000, CY: 2000000},
			Columns: []float64{100},
			Rows: []Row{{Cells: []Cell{{ColSpan: 1, RowSpan: 1, Shape: &ShapeSpec{
				Geometry: "rect", Fill: json.RawMessage(`"none"`),
				Text: json.RawMessage(`{"vertical_align":"t","paragraphs":[` + text + `]}`),
			}}}}},
		}
		res, err := Resolve(g, pptx.NewShapeIDAllocator(nil))
		if err != nil {
			t.Fatal(err)
		}
		return &FitNode{Grid: g, Res: res}
	}
	left := panel(0, `{"content":"One line","size":14}`)
	right := panel(5000000, `{"content":"One line","size":14},{"content":"Two","size":14},{"content":"Three","size":14}`)
	centerOpenRows(&FitNode{Res: &ResolveResult{}, Children: map[int]*FitNode{0: left, 1: right}})
	l, r := string(left.Res.Cells[0].ShapeSpec.Text), string(right.Res.Cells[0].ShapeSpec.Text)
	inset := func(s string) float64 {
		var v struct {
			InsetTop float64 `json:"inset_top"`
		}
		_ = json.Unmarshal([]byte(s), &v)
		return v.InsetTop
	}
	if inset(l) == 0 || inset(l) != inset(r) {
		t.Errorf("top insets = %v and %v, want one shared inset", inset(l), inset(r))
	}
}
