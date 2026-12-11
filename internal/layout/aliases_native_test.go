package layout

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func columnTestLayout(id string, tags []string, bodies int, extra ...types.PlaceholderType) types.LayoutMetadata {
	l := types.LayoutMetadata{ID: id, Name: id, Tags: tags}
	l.Placeholders = append(l.Placeholders, types.PlaceholderInfo{ID: "title", Type: types.PlaceholderTitle})
	for i := 0; i < bodies; i++ {
		l.Placeholders = append(l.Placeholders, types.PlaceholderInfo{
			ID: "body", Type: types.PlaceholderBody,
			Bounds: types.BoundingBox{X: int64(i) * 1000, Y: 2000, Width: 900, Height: 3000},
		})
	}
	for _, typ := range extra {
		l.Placeholders = append(l.Placeholders, types.PlaceholderInfo{ID: "x", Type: typ})
	}
	return l
}

func TestResolveCanonicalLayoutID_ColumnAliasesReachNativeLayouts(t *testing.T) {
	layouts := []types.LayoutMetadata{
		columnTestLayout("slideLayout2", []string{"content"}, 1),
		columnTestLayout("slideLayout3", []string{"content", "two-column"}, 2),
		// Picture-and-text grid: four bodies plus four pictures must not match.
		columnTestLayout("slideLayout4", []string{"content"}, 4, types.PlaceholderImage),
		columnTestLayout("slideLayout5", []string{"content", "multi-column"}, 3),
		columnTestLayout("slideLayout6", []string{"content", "multi-column"}, 4),
	}
	for name, want := range map[string]string{
		"three-column": "slideLayout5", "3-col": "slideLayout5",
		"four-column": "slideLayout6", "4col": "slideLayout6",
	} {
		got, ok := ResolveCanonicalLayoutID(name, layouts)
		if !ok || got != want {
			t.Errorf("%s resolved to %q (%v), want %q", name, got, ok, want)
		}
	}
	if got, ok := ResolveCanonicalLayoutID("five-column", layouts); ok {
		t.Errorf("five-column resolved to %q without a native host", got)
	}
}

func TestResolveCanonicalLayoutID_ColumnTagWins(t *testing.T) {
	layouts := []types.LayoutMetadata{
		columnTestLayout("slideLayout5", []string{"content"}, 3),
		columnTestLayout("slideLayout9", []string{"content", "columns-3"}, 6),
	}
	if got, ok := ResolveCanonicalLayoutID("three-column", layouts); !ok || got != "slideLayout9" {
		t.Errorf("three-column = %q (%v), want the columns-3 tagged layout", got, ok)
	}
}
