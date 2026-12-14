package generator

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func growTestTable(rows int) *types.TableSpec {
	t := &types.TableSpec{Headers: []string{"Option", "Cost", "Risk"}}
	for i := 0; i < rows; i++ {
		t.Rows = append(t.Rows, []types.TableCell{
			{Content: "Option row", ColSpan: 1, RowSpan: 1},
			{Content: "$1.2M", ColSpan: 1, RowSpan: 1},
			{Content: "Low", ColSpan: 1, RowSpan: 1},
		})
	}
	return t
}

func growTestConfig(maxFont int) TableRenderConfig {
	return TableRenderConfig{
		Bounds:      types.BoundingBox{X: 500000, Y: 1500000, Width: 8000000, Height: 4400000},
		GrowMaxFont: maxFont,
	}
}

func TestShortTableGrowsTypeAndRowPitchInItsCell(t *testing.T) {
	flat, err := GenerateTableXML(growTestTable(4), growTestConfig(0))
	if err != nil {
		t.Fatal(err)
	}
	grown, err := GenerateTableXML(growTestTable(4), growTestConfig(TableGrowCeiling("comfortable")))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(flat.XML, `sz="1200"`) || strings.Contains(flat.XML, `sz="1400"`) {
		t.Fatalf("base table should stay at 12pt")
	}
	if !strings.Contains(grown.XML, `sz="1400"`) {
		t.Errorf("short table did not step up to 14pt under comfortable")
	}
	if grown.Height <= flat.Height {
		t.Errorf("row pitch did not grow: %d <= %d", grown.Height, flat.Height)
	}
	cell := growTestConfig(0).Bounds.Height
	if float64(grown.Height) < 0.6*float64(cell) || grown.Height > cell {
		t.Errorf("grown height %d should fill 60-100%% of the %d cell", grown.Height, cell)
	}
	if grown.OffsetY <= 0 || grown.OffsetY+grown.Height > cell {
		t.Errorf("optical offset %d out of the cell", grown.OffsetY)
	}
	pres, err := GenerateTableXML(growTestTable(4), growTestConfig(TableGrowCeiling("presentation")))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(pres.XML, `sz="1600"`) {
		t.Errorf("presentation should reach 16pt")
	}
}

func TestFullTableDoesNotGrow(t *testing.T) {
	flat, err := GenerateTableXML(growTestTable(10), growTestConfig(0))
	if err != nil {
		t.Fatal(err)
	}
	if float64(flat.Height) < tableGrowBelowFill*4400000 {
		t.Fatalf("fixture must fill the grow threshold of its cell, got %d", flat.Height)
	}
	grown, err := GenerateTableXML(growTestTable(10), growTestConfig(1600))
	if err != nil {
		t.Fatal(err)
	}
	if grown.XML != flat.XML {
		t.Errorf("a table filling %d of its cell must not grow", flat.Height)
	}
}

func TestPlaceholderTableGrowsTowardsPlaceholderTextAndHangsFromTop(t *testing.T) {
	ph := types.PlaceholderInfo{ID: "body", Bounds: types.BoundingBox{X: 500000, Y: 1500000, Width: 8000000, Height: 4400000}}
	flat, err := PopulateTableInShape(growTestTable(5), ph, nil, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	// The ceiling follows the template's own body size up to the 20pt step
	// (go-slide-creator-jbugk): 20pt placeholder text allows 20pt tables, and a
	// larger placeholder size is held to that step.
	ceiling := placeholderTableGrowCeiling(2000, "")
	if ceiling != 2000 || placeholderTableGrowCeiling(2800, "") != 2400 {
		t.Fatalf("20pt placeholder text should allow 20pt tables (and 28pt text the 24pt top), got %d / %d", ceiling, placeholderTableGrowCeiling(2800, ""))
	}
	grown, err := PopulateTableInShape(growTestTable(5), ph, nil, nil, false, ceiling)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(grown.XML, `sz="2000"`) && !strings.Contains(grown.XML, `sz="1800"`) && !strings.Contains(grown.XML, `sz="1600"`) {
		t.Errorf("placeholder table did not grow type towards 20pt text")
	}
	if grown.Height <= flat.Height || grown.OffsetY != 0 {
		t.Errorf("placeholder table: height %d vs %d, offset %d (want taller, from the top)", grown.Height, flat.Height, grown.OffsetY)
	}
}

func TestTableGrowRespectsCompactScale(t *testing.T) {
	if TableGrowCeiling("compact") != 0 || TableGrowCeiling("") != 0 {
		t.Fatal("compact and unset scales must not grow tables")
	}
}

func TestTableGrowStaysInsideItsCellWhenTextWraps(t *testing.T) {
	tbl := &types.TableSpec{Headers: []string{"A", "B"}, Rows: [][]types.TableCell{
		{{Content: "a deliberately long label that fills the first column and just about wraps once", ColSpan: 1, RowSpan: 1}, {Content: "x", ColSpan: 1, RowSpan: 1}},
	}}
	cfg := TableRenderConfig{Bounds: types.BoundingBox{Width: 3200000, Height: 4400000}, GrowMaxFont: 1800}
	res, err := GenerateTableXML(tbl, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if res.OffsetY+res.Height > cfg.Bounds.Height {
		t.Errorf("grown table overflows its cell: %d+%d", res.OffsetY, res.Height)
	}
}
