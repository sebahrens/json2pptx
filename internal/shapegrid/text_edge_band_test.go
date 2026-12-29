package shapegrid

import (
	"encoding/json"
	"testing"

	"github.com/sebahrens/json2pptx/internal/pptx"
)

// A tinted table row keeps the left edge of the plain rows; a tinted card
// keeps its padding (go-slide-creator-4666k).
func TestAlignFirstColumnTextTintedRowSharesEdge(t *testing.T) {
	text := json.RawMessage(`{"align":"l","paragraphs":[{"content":"Cyber","align":"l"}]}`)
	cell := func(x, y int64, fill string) ResolvedCell {
		b := pptx.RectEmu{X: x, Y: y, CX: 1000000, CY: 300000}
		return ResolvedCell{
			Kind: CellKindShape, CellBounds: b, Bounds: b,
			ShapeSpec: &ShapeSpec{Fill: json.RawMessage(fill), Text: text},
		}
	}
	cells := []ResolvedCell{
		cell(0, 0, `"none"`),
		cell(0, 300000, `"dk1"`), cell(1000127, 300000, `"dk1"`),
		cell(0, 700000, `"dk1"`), cell(1100000, 700000, `"dk1"`), // cards: a gutter
	}
	alignFirstColumnText(cells, 0, 91440)
	if cells[1].TextInsets[0] != cells[0].TextInsets[0] || cells[0].TextInsets[0] == 0 {
		t.Errorf("tinted row inset %d, plain row %d", cells[1].TextInsets[0], cells[0].TextInsets[0])
	}
	if cells[3].TextInsets[0] != 0 {
		t.Errorf("card inset changed by %d", cells[3].TextInsets[0])
	}
}
