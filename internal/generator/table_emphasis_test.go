package generator

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// go-slide-creator-lz9rz: a bold cell, an emphasised cell and a highlighted
// row render as bold runs with a tint instead of being dropped.
func TestGenerateTableXML_RowHighlightBoldAndEmphasis(t *testing.T) {
	cell := func(s string) types.TableCell { return types.TableCell{Content: s, ColSpan: 1, RowSpan: 1} }
	bad := cell("Late")
	bad.Emphasis = "bad"
	bold := cell("Bolded")
	bold.Bold = true
	style := types.DefaultTableStyle
	style.HighlightRows = []int{2}
	table := &types.TableSpec{
		Headers: []string{"A", "B"},
		Rows:    [][]types.TableCell{{cell("plain1"), bold}, {cell("hot1"), bad}, {cell("plain2"), cell("plain3")}},
		Style:   style,
	}
	cfg := TableRenderConfig{Bounds: types.BoundingBox{X: 914400, Y: 914400, Width: 8229600, Height: 4572000}, Style: style}
	res, err := GenerateTableXML(table, cfg)
	if err != nil {
		t.Fatal(err)
	}
	runProps := func(text string) string {
		i := strings.Index(res.XML, "<a:t>"+text+"</a:t>")
		if i < 0 {
			t.Fatalf("cell %q missing", text)
		}
		return res.XML[strings.LastIndex(res.XML[:i], "<a:rPr"):i]
	}
	if !strings.Contains(runProps("Bolded"), `b="1"`) {
		t.Error("cell.Bold did not render bold")
	}
	if !strings.Contains(runProps("Late"), `b="1"`) || !strings.Contains(runProps("hot1"), `b="1"`) {
		t.Error("an emphasised cell and a highlighted row must render bold")
	}
	if strings.Contains(runProps("plain3"), `b="1"`) {
		t.Error("an unhighlighted cell rendered bold")
	}
	// The highlighted row's plain cell is an accent tint; the emphasised cell
	// carries its own status tint (a resolved red-ish hex), not a theme tint.
	if got := strings.Count(res.XML, `<a:lumMod val="20000"/>`); got != 1 {
		t.Errorf("accent-tinted cells = %d, want 1 (the highlighted row's plain cell)", got)
	}
	if want := emphasisTintHex("bad", nil); !strings.Contains(res.XML, `<a:srgbClr val="`+strings.TrimPrefix(want, "#")+`"/>`) {
		t.Errorf("emphasised cell lacks its status tint %s", want)
	}
}
