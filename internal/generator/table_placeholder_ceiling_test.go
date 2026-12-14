package generator

import (
	"archive/zip"
	"context"
	"io"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// The placeholder grow ceiling follows the text size the placeholder sets or
// inherits, held to the 14-20pt steps, and never sits below the ceiling a
// drawn grid takes under the same type scale (go-slide-creator-k9xyl).
func TestPlaceholderTableGrowCeiling(t *testing.T) {
	cases := []struct {
		name  string
		size  int
		scale string
		want  int
	}{
		{"explicit 18pt", 1800, "", 1800},
		{"explicit 20pt", 2000, "", 2000},
		{"larger than the steps is held to 24pt", 2800, "", 2400},
		{"smaller than the steps is held to 14pt", 1200, "", 1400},
		{"no size declared is the 14pt floor", 0, "", 1400},
		{"presentation scale matches the drawn grid", 1500, "presentation", TableGrowCeilingFor("presentation", 15)},
		{"comfortable scale keeps the larger size", 1800, "comfortable", 1800},
	}
	for _, c := range cases {
		if got := placeholderTableGrowCeiling(c.size, c.scale); got != c.want {
			t.Errorf("%s: placeholderTableGrowCeiling(%d, %q) = %d, want %d", c.name, c.size, c.scale, got, c.want)
		}
	}
}

// A table in a body placeholder that declares no size of its own takes the
// size the master gives body text (midnight-blue: 20pt), not the 14pt floor.
func TestPlaceholderTableUsesInheritedBodySize(t *testing.T) {
	out := filepath.Join(t.TempDir(), "o.pptx")
	table := &types.TableSpec{Headers: []string{"Site", "Region", "Cost"}}
	for _, r := range []string{"Lyon", "Zurich", "Austin", "Singapore"} {
		table.Rows = append(table.Rows, []types.TableCell{{Content: r, ColSpan: 1, RowSpan: 1}, {Content: "EMEA", ColSpan: 1, RowSpan: 1}, {Content: "1.08", ColSpan: 1, RowSpan: 1}})
	}
	_, err := Generate(context.Background(), GenerationRequest{
		TemplatePath: "../../templates/midnight-blue.pptx", OutputPath: out, ExcludeTemplateSlides: true,
		Slides: []SlideSpec{{LayoutID: "slideLayout2", Content: []ContentItem{
			{PlaceholderID: "title", Type: ContentText, Value: "Costs"},
			{PlaceholderID: "body", Type: ContentTable, Value: table},
		}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(out)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.Name != "ppt/slides/slide1.xml" {
			continue
		}
		rc, _ := f.Open()
		data, _ := io.ReadAll(rc)
		rc.Close()
		var sizes []int
		for _, m := range regexp.MustCompile(`<a:tc>.*?</a:tc>`).FindAllString(string(data), -1) {
			if s := regexp.MustCompile(` sz="(\d+)"`).FindStringSubmatch(m); s != nil {
				v, _ := strconv.Atoi(s[1])
				sizes = append(sizes, v)
			}
		}
		if len(sizes) == 0 || slices.Max(sizes) < 2000 {
			t.Fatalf("table in the body placeholder was set at %v hundredths of a point, want the master's 20pt body size", sizes)
		}
		return
	}
	t.Fatal("slide1.xml not found")
}

// A short table in a placeholder reaches the type and height the same table
// takes drawn in a grid cell of the same size: the grid's ceiling for the
// template's body size and the placeholder's ceiling are one rule.
func TestPlaceholderTableReachesTheDrawnGridTypeAndHeight(t *testing.T) {
	bounds := types.BoundingBox{X: 500000, Y: 1500000, Width: 10500000, Height: 4350000}
	for _, rows := range []int{3, 5, 7} {
		drawn, err := GenerateTableXML(growTestTable(rows), TableRenderConfig{Bounds: bounds, GrowMaxFont: TableGrowCeilingFor("comfortable", 20)})
		if err != nil {
			t.Fatal(err)
		}
		ph := types.PlaceholderInfo{ID: "body", Bounds: bounds}
		native, err := PopulateTableInShape(growTestTable(rows), ph, nil, nil, false, placeholderTableGrowCeiling(2000, "comfortable"))
		if err != nil {
			t.Fatal(err)
		}
		// The placeholder owns its cell, so its rows may take a larger pitch
		// than a drawn grid's (go-slide-creator-bc3xs): never shorter, never
		// past the cell.
		if native.Height < drawn.Height-drawn.Height/33 || native.Height > bounds.Height {
			t.Errorf("%d rows: native %d vs drawn %d EMU tall (cell %d)", rows, native.Height, drawn.Height, bounds.Height)
		}
		sz := func(xml string) string { return regexp.MustCompile(` sz="(\d+)"`).FindString(xml) }
		if sz(native.XML) != sz(drawn.XML) {
			t.Errorf("%d rows: native type %s vs drawn %s", rows, sz(native.XML), sz(drawn.XML))
		}
	}
}
