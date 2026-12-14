package generator

import (
	"regexp"
	"strconv"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// growProseTable is a risk-register shape: short label columns beside a prose
// column that wraps once its type steps up.
func growProseTable() *types.TableSpec {
	cell := func(s string) types.TableCell { return types.TableCell{Content: s, ColSpan: 1, RowSpan: 1} }
	return &types.TableSpec{
		Headers: []string{"Risk", "Likelihood", "Impact", "Mitigation"},
		Rows: [][]types.TableCell{
			{cell("Go-live slips into peak season"), cell("Medium"), cell("High"), cell("Hard freeze 1 October; fallback to manual zones")},
			{cell("Vendor delivery delay"), cell("Medium"), cell("Medium"), cell("Two shortlisted vendors; penalty clauses in both contracts")},
			{cell("Workforce transition: 310 roles change, 140 removed"), cell("High"), cell("Medium"), cell("Works council engaged since November; EUR 2.4m retraining")},
			{cell("Volume lower than plan"), cell("Low"), cell("High"), cell("Modular design; payback under 5 years at -15% volume")},
		},
	}
}

// TestTableTypeGrowsIntoRoomAndKeepsWordsWhole follows the Wave 19 rule that
// type grows into the room it was given (go-slide-creator-1hdn1): a short
// table in a tall cell steps its body past 12pt although a prose row gains a
// line, and no step breaks a word: the narrow label columns are widened to
// hold their longest word, with slack for the renderer's wider face.
func TestTableTypeGrowsIntoRoomAndKeepsWordsWhole(t *testing.T) {
	cfg := growTestConfig(TableGrowCeiling("comfortable"))
	cfg.Bounds.Width = 10515600
	cfg.Bounds.Height = 4133766
	grown, err := GenerateTableXML(growProseTable(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	sizes := regexp.MustCompile(`sz="(\d+)"`).FindAllStringSubmatch(grown.XML, -1)
	body := 0
	for _, m := range sizes {
		if n, _ := strconv.Atoi(m[1]); n > body {
			body = n
		}
	}
	if body < 1400 {
		t.Fatalf("body type stayed at %d hundredths of a point in a cell with room for more", body)
	}
	cols := regexp.MustCompile(`gridCol w="(\d+)"`).FindAllStringSubmatch(grown.XML, -1)
	table := growProseTable()
	_, minimum, _, ok := measureTableColumns(len(table.Headers), table.Headers, table.Rows, body, tableMeasureFont(nil))
	if !ok {
		t.Skip("text cannot be measured here")
	}
	for i, c := range cols {
		w, _ := strconv.ParseInt(c[1], 10, 64)
		if float64(w) < float64(minimum[i])*tableGrowWordSlack-1 {
			t.Errorf("column %d is %d EMU wide, under its longest word %d x %.1f", i, w, minimum[i], tableGrowWordSlack)
		}
	}
}
