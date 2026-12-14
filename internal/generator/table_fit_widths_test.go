package generator

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func fitCell(s string) types.TableCell { return types.TableCell{Content: s, ColSpan: 1, RowSpan: 1} }

// A year column, four short figures and one long header no longer split the
// width by character count: the prose-free columns stay close to their text.
func TestContentFitColumnWidths_NumericColumnsStayNearTheirText(t *testing.T) {
	headers := []string{"Year", "Revenue", "Gross margin", "Opex", "EBIT"}
	rows := [][]types.TableCell{
		{fitCell("2027"), fitCell("4.2"), fitCell("1.6"), fitCell("3.9"), fitCell("-2.3")},
		{fitCell("2028"), fitCell("11.8"), fitCell("4.7"), fitCell("4.6"), fitCell("0.1")},
	}
	widths, _ := calculateColumnWidthsWithDiag(5, 10000000, headers, rows, 1400)
	var sum, lo, hi int64 = 0, widths[0], widths[0]
	for _, w := range widths {
		sum += w
		lo, hi = min(lo, w), max(hi, w)
	}
	if sum != 10000000 {
		t.Fatalf("widths sum to %d, want 10000000", sum)
	}
	if hi > 2*lo {
		t.Errorf("short columns differ by more than 2x: %v", widths)
	}
}

// Prose columns take the spare width and the label/number columns keep a
// single line; the longest cell must not wrap at the fitted width.
func TestContentFitColumnWidths_ProseColumnGetsTheSpare(t *testing.T) {
	headers := []string{"Risk", "Assessment", "Mitigation"}
	rows := [][]types.TableCell{
		{fitCell("Tender loss in 2027"), fitCell("Probability medium"), fitCell("Fall back to private home-care providers, 30% of the market")},
		{fitCell("Currency"), fitCell("70% of revenue in SEK, NOK and DKK"), fitCell("Hedge 12 months forward")},
	}
	widths, deficit := calculateColumnWidthsWithDiag(3, 10119600, headers, rows, 1400)
	if deficit {
		t.Fatal("unexpected width deficit")
	}
	cfg := TableRenderConfig{DefaultSize: 1400, DefaultFont: "Calibri"}
	spec := &types.TableSpec{Headers: headers, Rows: rows}
	plan := planTableRowsAt(spec, widths, cfg, false)
	for i, h := range plan.RowHeights {
		if h > contentRowHeight(1400)+1 {
			t.Errorf("row %d wraps at 14pt in widths %v (height %d)", i, widths, h)
		}
	}
}

// A numeric column beside text columns is right-aligned, header included,
// without the author asking for it; a text column and an explicit choice stay.
func TestApplyTableRenderDefaults_RightAlignsNumericColumnBesideText(t *testing.T) {
	table := &types.TableSpec{
		Headers: []string{"Option", "Cost", "Note"},
		Rows: [][]types.TableCell{
			{fitCell("A"), fitCell("1.2"), fitCell("fine")},
			{fitCell("B"), fitCell("12%"), fitCell("later")},
		},
	}
	res, err := GenerateTableXML(table, TableRenderConfig{Bounds: types.BoundingBox{Width: 8000000, Height: 3000000}})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(res.XML, `algn="r"`); got != 3 {
		t.Errorf("right-aligned paragraphs = %d, want 3 (Cost header and two figures)", got)
	}
}

// Three rows in a tall cell fill most of it: the pitch grows past the old
// 1.6x cap.
func TestShortTableFillsMostOfItsCell(t *testing.T) {
	tbl := &types.TableSpec{Headers: []string{"Risk", "Assessment", "Mitigation"}, Rows: [][]types.TableCell{
		{fitCell("Tender loss in 2027"), fitCell("Probability medium"), fitCell("Fall back to private home-care providers, 30% of the market")},
		{fitCell("Service quality during ramp-up"), fitCell("Gap in technicians today"), fitCell("Partner with a technician agency for the first 18 months")},
		{fitCell("Currency"), fitCell("70% of revenue in SEK, NOK and DKK"), fitCell("Hedge 12 months forward")},
	}}
	cell := int64(4200000)
	res, err := GenerateTableXML(tbl, TableRenderConfig{Bounds: types.BoundingBox{Width: 10119600, Height: cell}, GrowMaxFont: 1600, growFromTop: true})
	if err != nil {
		t.Fatal(err)
	}
	if float64(res.Height) < 0.65*float64(cell) {
		t.Errorf("table fills %.0f%% of its cell, want at least 65%%", 100*float64(res.Height)/float64(cell))
	}
	// Wave 19 rule (type grows into the room it was given, go-slide-creator-1hdn1):
	// a row may gain a line at the larger size, so the table may pass 14pt.
	if !strings.Contains(res.XML, `sz="1600"`) && !strings.Contains(res.XML, `sz="1400"`) {
		t.Error("table did not reach 14pt")
	}
}
