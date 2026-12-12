package semantic

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A chart, table or picture layout on a secondary master is usable when that
// master is the primary's twin: same theme, same background, the title where
// the primary's body pages put it (go-slide-creator-ff73t, -fdjlj).
func TestSecondaryMasterTwinLayoutsAreAdmitted(t *testing.T) {
	theme := types.ThemeInfo{TitleFont: "Arial", BodyFont: "Arial", Colors: []types.ThemeColor{{Name: "accent1", RGB: "112233"}}}
	title := func(x, y, w, h int64) types.PlaceholderInfo {
		return types.PlaceholderInfo{ID: "title", Type: types.PlaceholderTitle, FontSize: 3200, Bounds: types.BoundingBox{X: x * emu, Y: y * emu, Width: w * emu, Height: h * emu}}
	}
	body := types.PlaceholderInfo{ID: "body", Type: types.PlaceholderBody, Index: 1, FontSize: 2000, MaxChars: 600, Bounds: types.BoundingBox{X: 40 * emu, Y: 110 * emu, Width: 880 * emu, Height: 360 * emu}}
	chart := types.PlaceholderInfo{ID: "chart_3", Type: types.PlaceholderChart, Index: 3, Bounds: types.BoundingBox{X: 40 * emu, Y: 110 * emu, Width: 880 * emu, Height: 360 * emu}}
	secondary := func(id, bg string, th types.ThemeInfo, ti types.PlaceholderInfo) types.LayoutMetadata {
		return types.LayoutMetadata{ID: id, Name: "Chart " + id, MasterPath: "ppt/slideMasters/slideMaster2.xml", ThemePath: "ppt/theme/theme2.xml", Theme: th,
			BackgroundHex: bg, Placeholders: []types.PlaceholderInfo{ti, chart}}
	}
	otherTheme := theme
	otherTheme.Colors = []types.ThemeColor{{Name: "accent1", RGB: "AA0000"}}
	a := &types.TemplateAnalysis{Theme: theme, Layouts: []types.LayoutMetadata{
		{ID: "slideLayout2", Name: "Title and Content", BackgroundHex: "#FFFFFF", Placeholders: []types.PlaceholderInfo{title(40, 30, 880, 60), body}},
		secondary("slideLayout20", "#FFFFFF", theme, title(40, 30, 880, 60)),      // twin
		secondary("slideLayout21", "#FFFFFF", theme, title(60, 50, 680, 90)),      // title set on a band
		secondary("slideLayout22", "#101010", theme, title(40, 30, 880, 60)),      // another background
		secondary("slideLayout23", "#FFFFFF", otherTheme, title(40, 30, 880, 60)), // another theme
	}}
	var got []string
	for _, l := range ImplicitKindCatalog(a)["chart_insight"] {
		got = append(got, l.LayoutID)
		if l.LayoutID == "slideLayout20" && !l.Variant {
			t.Errorf("the twin master's layout is not a variant: it must come after the primary's")
		}
	}
	found := map[string]bool{}
	for _, id := range got {
		found[id] = true
	}
	if !found["slideLayout20"] || found["slideLayout21"] || found["slideLayout22"] || found["slideLayout23"] {
		t.Fatalf("chart layouts = %v, want only the twin master's slideLayout20", got)
	}
}
