package generator

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A layout can paint a dark background while keeping the light colour map
// (glasgow-39 "Text only uni blue bg white text": background tx1, bg1=lt1,
// tx1=dk1, dk1 = accent1 = 011451). These tests pin that the table, native
// chart and source line read on that page (go-slide-creator-njtks, sr2u7,
// tp7cd).

func navyTheme() []types.ThemeColor {
	return []types.ThemeColor{
		{Name: "dk1", RGB: "#011451"}, {Name: "lt1", RGB: "#FFFFFF"},
		{Name: "dk2", RGB: "#1A3A6E"}, {Name: "lt2", RGB: "#E8F0F8"},
		{Name: "accent1", RGB: "#011451"}, {Name: "accent2", RGB: "#F2D262"},
		{Name: "accent3", RGB: "#FFFFFF"},
	}
}

func TestTableOnDarkLayoutBackgroundUnderLightColourMap(t *testing.T) {
	theme := &types.ThemeInfo{Colors: navyTheme()}
	table := &types.TableSpec{
		Headers: []string{"Region", "Sales"},
		Rows:    [][]types.TableCell{{{Content: "North", ColSpan: 1, RowSpan: 1}, {Content: "10", ColSpan: 1, RowSpan: 1}}, {{Content: "South", ColSpan: 1, RowSpan: 1}, {Content: "15", ColSpan: 1, RowSpan: 1}}},
	}
	ph := types.PlaceholderInfo{ID: "body", Bounds: types.BoundingBox{X: 500000, Y: 1500000, Width: 9000000, Height: 3000000}}

	// Without the measured background the light map says "light page".
	res, err := populateTableOnCanvas(table, ph, theme, nil, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(res.XML, `<a:t>North</a:t>`) && !strings.Contains(res.XML, `val="lt1"`) && !strings.Contains(res.XML, `FFFFFF`) {
		t.Log("precondition: a light page leaves body ink to the table style")
	}

	canvas, ok := patterns.NewDarkCanvas(navyTheme(), nil, "#011451")
	if !ok {
		t.Fatal("a measured navy background is a dark page")
	}
	res, err = populateTableOnCanvas(table, ph, theme, canvas, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	i := strings.Index(res.XML, `<a:t>North</a:t>`)
	if i < 0 {
		t.Fatalf("body cell missing:\n%s", res.XML)
	}
	run := res.XML[strings.LastIndex(res.XML[:i], "<a:rPr"):i]
	if !strings.Contains(run, `<a:schemeClr val="lt1"/>`) && !strings.Contains(run, `<a:schemeClr val="accent3"/>`) {
		t.Errorf("body cell ink must be re-resolved to a light theme ink on the navy page, got run %q", run)
	}
}

func TestNativeChartDarkLooksReadOnNavyPage(t *testing.T) {
	canvas, ok := patterns.NewDarkCanvas(navyTheme(), nil, "#011451")
	if !ok {
		t.Fatal("navy is a dark page")
	}
	dark := nativeChartDark(canvas)
	if dark == nil || len(dark.Palette) != 6 {
		t.Fatalf("palette = %+v", dark)
	}
	if strings.Contains(dark.Palette[0], `accent1`) {
		t.Errorf("accent1 equals the page colour and must not be a series colour: %s", dark.Palette[0])
	}
	if !strings.Contains(dark.Palette[1], `accent2`) {
		t.Errorf("accent2 reads on the page and stays: %s", dark.Palette[1])
	}
	if nativeChartDark(nil) != nil {
		t.Error("a light page keeps the plain chart")
	}

	chart := &pptx.NativeChart{
		Type: pptx.NativeChartColumn, Title: "T", Categories: []string{"Q1", "Q2"},
		Series: []pptx.NativeChartSeries{{Name: "a", Values: []float64{1, 2}}, {Name: "b", Values: []float64{2, 3}}},
		Dark:   dark,
	}
	part, err := chart.PartXML()
	if err != nil {
		t.Fatal(err)
	}
	x := string(part)
	if strings.Contains(x, `<a:schemeClr val="tx1"`) {
		t.Error("dark chart text and rules must not use tx1, which is the page colour")
	}
	if strings.Contains(x, `<c:spPr><a:solidFill><a:schemeClr val="accent1"/>`) {
		t.Error("first series must not be navy on navy")
	}
	if !strings.Contains(x, `<a:schemeClr val="lt1">`) {
		t.Error("dark chart ink must be the light slot")
	}
}

func TestSourceNoteInkOnDarkPage(t *testing.T) {
	// tx1 = dk1 = navy on a navy page: the 60/40 tint of it does not read.
	if got := sourceNoteInkOn("#011451", navyTheme(), nil); got == "" {
		t.Error("navy source ink on a navy page must be replaced")
	}
	// Light page: untouched.
	if got := sourceNoteInkOn("#FFFFFF", navyTheme(), nil); got != "" {
		t.Errorf("source ink on a white page must stay, got %q", got)
	}
	// Dark colour map: tx1 is already light.
	if got := sourceNoteInkOn("#011451", navyTheme(), map[string]string{"bg1": "dk1", "tx1": "lt1"}); got != "" {
		t.Errorf("a dark colour map already maps tx1 to light, got %q", got)
	}
}
