package shapegrid

import (
	"encoding/json"
	"testing"
)

// openRow is a row of unpainted, top-anchored value + caption cells (an open
// KPI strip): the shape the fill step has to grow into the zone.
func openRow(n int) Row {
	var cells []Cell
	for i := 0; i < n; i++ {
		raw, _ := json.Marshal(map[string]any{
			"vertical_align": "t", "align": "ctr",
			"paragraphs": []map[string]any{
				{"content": "91%", "size": 44, "bold": true, "figure": true},
				{"content": "On-time dispatch", "size": 18},
			},
		})
		cells = append(cells, Cell{Shape: &ShapeSpec{Geometry: "rect", Fill: json.RawMessage(`"none"`), Text: raw}})
	}
	return Row{MaxHeight: 110, Cells: cells}
}

// A short strip fills the zone by growing its rows (geometry) as well as its
// type, and its text hangs where the block is centred in the grown row: the
// rule that replaces grownLoneRow (fitdesign.md, section 3).
func TestFitTreeShortStripFillsTheZoneAndCentresItsText(t *testing.T) {
	g := fitGrid([]float64{33.3, 33.3, 33.4}, openRow(3))
	root := buildTree(t, g, nil)
	res := fitAndCheck(t, root)
	if !res.Accepted {
		t.Fatalf("not fitted: %+v", res)
	}
	zone := float64(fitZone().CY)
	if res.Fill < 0.75 {
		t.Errorf("strip fills %.2f of the zone, want at least 0.75", res.Fill)
	}
	c := root.Res.Cells[0]
	if float64(c.Bounds.CY)/zone < 0.7 {
		t.Errorf("tile is %.2f of the zone tall, want the row grown", float64(c.Bounds.CY)/zone)
	}
	tb, err := ResolveTextInput(c.ShapeSpec.Text)
	if err != nil || tb == nil {
		t.Fatal(err)
	}
	if tb.Insets[1] < PtToEMU(20) {
		t.Errorf("text top inset %d EMU: the block hangs at the top of a tall tile", tb.Insets[1])
	}
}

// A figure already at or over the cap stays as it is and does not hold the
// rest of the tree back (the body text may still step up).
func TestFitTreeFigureAtTheCapDoesNotHoldBodyBack(t *testing.T) {
	row := Row{Cells: []Cell{
		plain(fitText(para("92%", 88, "figure"))),
		plain(fitText(para("Demand reached next day", 14))),
	}}
	g := fitGrid([]float64{50, 50}, row)
	root := buildTree(t, g, nil)
	res := fitAndCheck(t, root)
	if !res.Accepted || res.Scale <= 1 {
		t.Fatalf("a body beside an over-cap figure must still grow: %+v", res)
	}
	sizes := sizesOfTree(root)
	if sizes[0] != 88 || sizes[1] <= 14 {
		t.Errorf("sizes %v: want the figure kept at 88 and the body stepped up", sizes)
	}
}

// A body that cannot grow asks nothing of its heading: a heading is only
// raised to the 1.25x hierarchy when the body it sits over actually grew.
func TestFitTreeHeadingStaysWhenBodyStays(t *testing.T) {
	lv := &fitLevels{words: []float64{12, 14}, body: map[float64]bool{12: true}, pairs: [][2]float64{{12, 14}}, steps: []float64{12, 14, 18, 24}}
	out, ok := lv.sizeMap(1.1, 24) // 12*1.1 and 14*1.1 snap back onto 12 and 14
	if !ok || out[12] != 12 || out[14] != 14 {
		t.Errorf("sizes %v ok=%v: a scale that moves no level must leave the heading alone", out, ok)
	}
}
