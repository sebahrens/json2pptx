package template

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A big numeral on a content layout is a fillable stat slot; only a divider's
// lone large slot, or one named so, is the section number
// (go-slide-creator-7gekr).
func TestClassifyPlaceholderRole_StatVersusSectionNumber(t *testing.T) {
	num := func(id string, x int64) types.PlaceholderInfo {
		return types.PlaceholderInfo{ID: id, Type: types.PlaceholderBody, FontSize: 15000, MaxChars: 3, Bounds: box(x, 900000, 1500000, 1500000)}
	}
	desc := func(id string, x int64) types.PlaceholderInfo {
		return types.PlaceholderInfo{ID: id, Type: types.PlaceholderBody, FontSize: 1400, MaxChars: 160, Bounds: box(x, 3000000, 3000000, 2000000)}
	}
	title := types.PlaceholderInfo{ID: "Title", Type: types.PlaceholderTitle, MaxChars: 80, Bounds: box(600000, 300000, 11000000, 800000)}
	cases := []struct {
		name string
		l    types.LayoutMetadata
		ph   string
		want types.PlaceholderRole
	}{
		{"stat beside a text body", types.LayoutMetadata{Name: "Big Data", Placeholders: []types.PlaceholderInfo{title, num("Text Placeholder 5", 600000), desc("Text Placeholder 6", 600000)}}, "Text Placeholder 5", types.PlaceholderRoleStat},
		{"six figures with captions", types.LayoutMetadata{Name: "Six Numbers", Placeholders: []types.PlaceholderInfo{title, num("n1", 600000), num("n2", 4000000), desc("d1", 600000), desc("d2", 4000000)}}, "n2", types.PlaceholderRoleStat},
		{"divider keeps its number", types.LayoutMetadata{Name: "Divider", Placeholders: []types.PlaceholderInfo{title, num("Text Placeholder 7", 600000)}}, "Text Placeholder 7", types.PlaceholderRoleSectionNumber},
		{"named section number stays", types.LayoutMetadata{Name: "Odd", Placeholders: []types.PlaceholderInfo{title, num("Section Number", 600000), desc("d1", 600000)}}, "Section Number", types.PlaceholderRoleSectionNumber},
	}
	for _, tc := range cases {
		for i := range tc.l.Placeholders {
			if tc.l.Placeholders[i].ID != tc.ph {
				continue
			}
			if got, _ := ClassifyPlaceholderRole(tc.l.Placeholders[i], &tc.l); got != tc.want {
				t.Errorf("%s: role %q, want %q", tc.name, got, tc.want)
			}
		}
	}
}
