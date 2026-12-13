package generator

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/types"
)

func lightTheme() []types.ThemeColor {
	return []types.ThemeColor{
		{Name: "dk1", RGB: "#000000"}, {Name: "lt1", RGB: "#FFFFFF"},
		{Name: "dk2", RGB: "#1F3A5F"}, {Name: "lt2", RGB: "#E8F0F8"},
		{Name: "accent1", RGB: "#1F3A5F"}, {Name: "accent2", RGB: "#C8472B"},
	}
}

// An authored cell colour that cannot be read on the page ships kept, with a
// finding (go-slide-creator-afk4r).
func TestTableAuthoredInkIsContrastChecked(t *testing.T) {
	cell := func(content, ink string) types.TableCell {
		return types.TableCell{Content: content, TextColor: ink, ColSpan: 1, RowSpan: 1}
	}
	table := &types.TableSpec{
		Headers: []string{"A", "B"},
		Rows: [][]types.TableCell{
			{cell("white ink", "lt1"), cell("accent ink", "accent2")},
			{cell("x", ""), cell("y", "")},
		},
	}
	res, err := GenerateTableXML(table, TableRenderConfig{
		Bounds: types.BoundingBox{X: 500000, Y: 1500000, Width: 9000000, Height: 3000000},
		Theme:  &types.ThemeInfo{Colors: lightTheme()},
	})
	if err != nil {
		t.Fatal(err)
	}
	var got []patterns.FitFinding
	for _, f := range res.Findings {
		if f.Code == patterns.ErrCodeTableTextLowContrast {
			got = append(got, f)
		}
	}
	if len(got) != 1 {
		t.Fatalf("want one table_text_low_contrast finding, got %d in %+v", len(got), res.Findings)
	}
	if got[0].Action != "review" || got[0].Message == "" {
		t.Errorf("finding = %+v", got[0])
	}

	// A cell with no authored colour never draws the finding.
	plain := &types.TableSpec{Headers: []string{"A"}, Rows: [][]types.TableCell{{cell("x", "")}}}
	res, err = GenerateTableXML(plain, TableRenderConfig{
		Bounds: types.BoundingBox{X: 500000, Y: 1500000, Width: 9000000, Height: 3000000},
		Theme:  &types.ThemeInfo{Colors: lightTheme()},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range res.Findings {
		if f.Code == patterns.ErrCodeTableTextLowContrast {
			t.Errorf("unauthored ink flagged: %+v", f)
		}
	}
}
