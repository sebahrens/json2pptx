package template

import (
	"slices"
	"testing"

	layoutpkg "github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/types"
)

const catalogSlideW = 12192000

func catTitle() types.PlaceholderInfo {
	return types.PlaceholderInfo{ID: "Title 1", Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 500000, Y: 300000, Width: 11000000, Height: 900000}}
}

// catRow places n placeholders of typ side by side starting at y.
func catRow(typ types.PlaceholderType, n int, y int64) []types.PlaceholderInfo {
	w := int64(catalogSlideW-1000000) / int64(n)
	var out []types.PlaceholderInfo
	for i := 0; i < n; i++ {
		out = append(out, types.PlaceholderInfo{
			ID: "ph", Type: typ, Index: i + 1,
			Bounds:   types.BoundingBox{X: 500000 + int64(i)*w, Y: y, Width: w - 100000, Height: 1800000},
			MaxChars: 300,
		})
	}
	return out
}

func classifyCatalog(name string, phs ...[]types.PlaceholderInfo) *types.LayoutMetadata {
	layout := &types.LayoutMetadata{Name: name}
	for _, group := range phs {
		layout.Placeholders = append(layout.Placeholders, group...)
	}
	ClassifyLayout(layout)
	return layout
}

// Layouts of a large designer template that the structural classifier used to
// mis-tag (go-slide-creator-fx5b6).
func TestClassifyLayout_LargeTemplateCatalog(t *testing.T) {
	title := []types.PlaceholderInfo{catTitle()}
	table := []types.PlaceholderInfo{{ID: "Table Placeholder 2", Type: types.PlaceholderTable, Bounds: types.BoundingBox{X: 500000, Y: 1500000, Width: 11000000, Height: 4000000}}}

	for _, tc := range []struct {
		name    string
		layout  *types.LayoutMetadata
		want    []string
		notWant []string
	}{
		{"agenda with table", classifyCatalog("Agenda", title, table), []string{"agenda"}, []string{"title-slide"}},
		{"agenda 3", classifyCatalog("Agenda 3", title, table), []string{"agenda"}, []string{"title-slide"}},
		{"title only", classifyCatalog("Title Only", title), []string{"title-only", "blank-title"}, []string{"title-slide"}},
		{"four team images", classifyCatalog("Four Team Images", title, catRow(types.PlaceholderImage, 4, 1500000), catRow(types.PlaceholderBody, 4, 3600000)),
			[]string{"team", "image-grid", "columns-4"}, []string{"two-column", "comparison", "image-left", "image-right"}},
		{"four content four images matrix", classifyCatalog("Four Content Four Images Matrix", title, catRow(types.PlaceholderImage, 4, 1500000), catRow(types.PlaceholderBody, 4, 3600000)),
			[]string{"image-grid", "icon-grid"}, []string{"two-column", "image-left", "image-right"}},
		{"six content", classifyCatalog("Six Content", title, catRow(types.PlaceholderBody, 3, 1500000), catRow(types.PlaceholderBody, 3, 3800000)),
			[]string{"content", "columns-3"}, []string{"two-column", "comparison"}},
		{"four content", classifyCatalog("Four Content", title, catRow(types.PlaceholderBody, 4, 1800000)),
			[]string{"content", "columns-4"}, []string{"two-column", "comparison"}},
		{"three content", classifyCatalog("Three Content", title, catRow(types.PlaceholderBody, 3, 1800000)),
			[]string{"content", "columns-3"}, []string{"two-column", "comparison"}},
		{"two content stays two-column", classifyCatalog("Two Content", title, catRow(types.PlaceholderBody, 2, 1800000)),
			[]string{"content", "two-column", "comparison"}, []string{"columns-3"}},
		{"big data", classifyCatalog("Big Data 2", []types.PlaceholderInfo{{ID: "Title 1", Type: types.PlaceholderTitle, Bounds: types.BoundingBox{Y: -2000000, Width: 1000, Height: 1000}}}, catRow(types.PlaceholderBody, 1, 1800000)),
			[]string{"big-number"}, nil},
		{"mockup", classifyCatalog("Device Mockup", title), []string{"mockup"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, w := range tc.want {
				if !slices.Contains(tc.layout.Tags, w) {
					t.Errorf("tags = %v, want %q", tc.layout.Tags, w)
				}
			}
			for _, w := range tc.notWant {
				if slices.Contains(tc.layout.Tags, w) {
					t.Errorf("tags = %v, must not have %q", tc.layout.Tags, w)
				}
			}
		})
	}
}

// N side-by-side columns is not Two Content, in the canonical classifier too.
func TestClassifyCanonicalRole_ThreeColumnsIsNotTwoContent(t *testing.T) {
	layout := classifyCatalog("Three Content", []types.PlaceholderInfo{catTitle()}, catRow(types.PlaceholderBody, 3, 1800000))
	if role, _, _ := ClassifyCanonicalRole(layout); role == CanonicalRoleTwoContent {
		t.Errorf("canonical role = %q, want not Two Content", role)
	}
}

// layout_id "title" must never land on an agenda or Title Only layout.
func TestCanonicalTitleNeverResolvesToAgendaOrTitleOnly(t *testing.T) {
	title := []types.PlaceholderInfo{catTitle()}
	subtitle := []types.PlaceholderInfo{{ID: "Subtitle 2", Type: types.PlaceholderSubtitle, Index: 1, Bounds: types.BoundingBox{X: 500000, Y: 3000000, Width: 8000000, Height: 600000}}}
	table := []types.PlaceholderInfo{{ID: "Table Placeholder 2", Type: types.PlaceholderTable, Bounds: types.BoundingBox{X: 500000, Y: 1500000, Width: 11000000, Height: 4000000}}}
	layouts := []types.LayoutMetadata{
		*classifyCatalog("Agenda", title, table),
		*classifyCatalog("Title Only", title),
		*classifyCatalog("Cover", title, subtitle),
	}
	for i := range layouts {
		layouts[i].ID = []string{"slideLayout1", "slideLayout2", "slideLayout3"}[i]
	}
	id, ok := layoutpkg.ResolveAllCanonicalLayouts(layouts)["title"]
	if !ok || id != "slideLayout3" {
		t.Errorf("title resolves to %q (ok=%v), want the Cover layout slideLayout3", id, ok)
	}
}
