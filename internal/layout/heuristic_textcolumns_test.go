package layout

import (
	"fmt"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func columnsLayout(id string, tags []string, n int) types.LayoutMetadata {
	var panes []types.PlaceholderInfo
	w := int64(11000000) / int64(n)
	for i := 0; i < n; i++ {
		panes = append(panes, body(fmt.Sprintf("b%d", i+1), 500000+int64(i)*w, 1400000, w-100000, 4500000))
	}
	return titleAboveLayout(id, "Layout "+id, tags, panes...)
}

func selectOne(t *testing.T, layouts []types.LayoutMetadata, slide types.SlideDefinition) string {
	t.Helper()
	res, err := SelectLayout(SelectionRequest{Slide: slide, Layouts: layouts})
	if err != nil {
		t.Fatal(err)
	}
	return res.LayoutID
}

// A one-paragraph or table content slide never lands on a layout with
// unused text columns while a one-body layout exists (go-slide-creator-dg9k3).
func TestHeuristic_ContentSlideAvoidsUnfilledTextColumns(t *testing.T) {
	one := columnsLayout("slideLayout19", []string{"content"}, 1)
	three := columnsLayout("slideLayout26", []string{"content", "two-column", "columns-3"}, 3)
	layouts := []types.LayoutMetadata{three, one}
	for _, slide := range []types.SlideDefinition{
		{Type: types.SlideTypeContent, Title: "T", Content: types.SlideContent{Body: "One paragraph."}},
		{Type: types.SlideTypeContent, Title: "T", Content: types.SlideContent{TableRaw: "| a | b |\n|---|---|\n| 1 | 2 |"}},
	} {
		for i := 0; i < 3; i++ {
			if got := selectOne(t, layouts, slide); got != "slideLayout19" {
				t.Fatalf("content slide got %s, want slideLayout19", got)
			}
		}
	}
}

// Two-column and comparison slides do not take an agenda or an image matrix.
func TestHeuristic_TwoColumnAndComparisonRefuseAgendaAndImageGrid(t *testing.T) {
	agenda := columnsLayout("slideLayout18", []string{"two-column", "comparison", "agenda"}, 2)
	grid := columnsLayout("slideLayout25", []string{"two-column", "comparison", "image-grid"}, 2)
	grid.Placeholders = append(grid.Placeholders, phAt("p", types.PlaceholderImage, 500000, 1400000, 100000, 100000))
	two := columnsLayout("slideLayout21", []string{"two-column", "comparison", "content"}, 2)
	layouts := []types.LayoutMetadata{agenda, grid, two}
	for _, typ := range []types.SlideType{types.SlideTypeTwoColumn, types.SlideTypeComparison} {
		slide := types.SlideDefinition{Type: typ, Title: "T", Content: types.SlideContent{Bullets: []string{"a", "b"}}}
		if got := selectOne(t, layouts, slide); got != "slideLayout21" {
			t.Fatalf("%s slide got %s, want slideLayout21", typ, got)
		}
	}
}
