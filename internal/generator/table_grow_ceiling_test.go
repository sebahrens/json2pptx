package generator

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func ceilingTestTable() *types.TableSpec {
	return &types.TableSpec{
		Headers: []string{"Segment", "Revenue", "Margin"},
		Rows:    [][]types.TableCell{{{Content: "Enterprise"}, {Content: "14"}, {Content: "36%"}}, {{Content: "SMB"}, {Content: "7"}, {Content: "24%"}}},
	}
}

// go-slide-creator-2kee4: a stack sizes a table pane for the height the grow
// plan draws it at, not the compact plan a measurement of the written size
// gives.
func TestTableGrownHeightExceedsTheWrittenSize(t *testing.T) {
	spec := ceilingTestTable()
	width := int64(8) * types.EMUPerInch
	written := MeasureTableHeight(spec, width, 0)
	grown := TableGrownHeight(spec, width, "comfortable", 0)
	if grown <= written {
		t.Errorf("grown height %d is not above the written size's %d", grown, written)
	}
	if cell := TableGrownCellHeight(grown); cell <= grown {
		t.Errorf("the cell %d must be taller than the table %d it holds", cell, grown)
	}
	if got := TableGrownHeight(spec, width, "", 0); got > written*2 {
		t.Errorf("without a type scale the table grew to %d from %d", got, written)
	}
}

// TableMinWidth is the narrowest width that breaks no word: a table of long
// words needs more than one of short ones, and any width below it falls back.
func TestTableMinWidthFollowsTheLongestWords(t *testing.T) {
	short := ceilingTestTable()
	long := &types.TableSpec{Headers: []string{"Segment", "Revenue"}, Rows: [][]types.TableCell{{{Content: "Internationalisation"}, {Content: "14"}}}}
	narrow, wide := TableMinWidth(short, 1400), TableMinWidth(long, 1400)
	if narrow <= 0 || wide <= narrow {
		t.Errorf("min widths = %d (short) / %d (long words), want the long words to need more", narrow, wide)
	}
	if _, deficit := tableSpecColumnWidths(long, wide, 1400); deficit {
		t.Errorf("the table still falls back at its own min width %d", wide)
	}
}
