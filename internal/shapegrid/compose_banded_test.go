package shapegrid

import "testing"

// go-slide-creator-ddwvm: ruled items in two bands are recognised, so air growth is held back.
func TestBandedRuledGrid(t *testing.T) {
	cells := []Cell{{Shape: &ShapeSpec{}}}
	content := Row{Cells: cells}
	rule := Row{Cells: cells, MaxHeight: 1}
	spacer := Row{Cells: []Cell{{}}, MaxHeight: 18}
	if !bandedRuledGrid(&Grid{Rows: []Row{content, rule, content, spacer, content, rule, content}}) {
		t.Error("two ruled bands are banded")
	}
	if bandedRuledGrid(&Grid{Rows: []Row{content, rule, content}}) {
		t.Error("one band is not")
	}
}
