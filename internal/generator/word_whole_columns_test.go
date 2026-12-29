package generator

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Renderers pad a cell by the tcPr default (0.1in a side), so a column sized to
// its longest word with half that broke it: "Mediu / m" in a Severity column,
// "Managem / ent" in the label column of a table of figures
// (go-slide-creator-vb65n).
func TestTableColumnsHoldTheirLongestWordInsideCellPadding(t *testing.T) {
	cells := func(s ...string) []types.TableCell {
		out := make([]types.TableCell, len(s))
		for i := range s {
			out[i] = types.TableCell{Content: s[i], ColSpan: 1, RowSpan: 1}
		}
		return out
	}
	room := func(width int64, word string) {
		t.Helper()
		need, err := textfit.MeasureLineWidth(word, "Poppins", 12)
		if err != nil {
			t.Skip("no measurement font")
		}
		if width-2*tableCellSideInset < need {
			t.Errorf("column %d leaves %d for %q, needs %d", width, width-2*tableCellSideInset, word, need)
		}
	}
	findings, _ := calculateColumnWidthsWithDiag(4, 6061374, []string{"Finding", "Severity", "Owner", "Due date"}, [][]types.TableCell{
		cells("Privileged access not recertified for 3 of 9 applications", "Medium", "Head of Application Delivery", "31 Dec 2026"),
		cells("Cloud provider SOC 2 reports not reviewed for 2 of 4 providers", "High", "Head of Third-Party Risk", "31 Dec 2026"),
	}, 1200, "Poppins")
	room(findings[1], "Medium")

	figures, _ := calculateColumnWidthsWithDiag(6, 8418576, []string{"Domain", "Key controls", "Samples tested", "Applications", "Exceptions", "Exception rate"}, [][]types.TableCell{
		cells("Access management", "14", "420", "9", "3", "0.7%"),
		cells("Change management", "11", "310", "9", "1", "0.3%"),
	}, 1200, "Poppins")
	room(figures[0], "management")
}
