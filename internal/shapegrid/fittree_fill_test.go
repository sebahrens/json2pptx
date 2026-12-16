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

// A short strip fills the frame by larger type, not by padding: its figures
// and captions scale, and the tile stays as tall as its text needs (fillZone
// is off, fitPadsGeometry). The block hangs from the body line at its content
// height instead of becoming tall empty tiles.
func TestFitTreeShortStripGrowsTypeNotPadding(t *testing.T) {
	g := fitGrid([]float64{33.3, 33.3, 33.4}, openRow(3))
	root := buildTree(t, g, nil)
	res := fitAndCheck(t, root)
	if !res.Accepted || res.Scale <= 1 {
		t.Fatalf("type not scaled: %+v", res)
	}
	zone := float64(fitZone().CY)
	c := root.Res.Cells[0]
	if tall := float64(c.Bounds.CY) / zone; tall > 0.5 {
		t.Errorf("tile is %.2f of the zone tall: the row was padded, want content-sized", tall)
	}
	if sizes := sizesOfTree(root); sizes[0] <= 44 {
		t.Errorf("sizes %v: want the figure scaled above its 44pt start", sizes)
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
