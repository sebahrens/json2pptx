package examine

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// The report always carries unreached_layouts and draft_layout_map, empty when
// every content layout is reached, so the get_started step that says to read
// them has something to read (go-slide-creator-0jjmw).
func TestBuildReportKeepsEmptyUnreachedAndDraftKeys(t *testing.T) {
	const emu = 12700
	ph := func(id string, ty types.PlaceholderType, idx int, x, y, w, h int64) types.PlaceholderInfo {
		return types.PlaceholderInfo{ID: id, Type: ty, Index: idx, FontSize: 2000, FontFamily: "Arial", MaxChars: 600,
			Bounds: types.BoundingBox{X: x * emu, Y: y * emu, Width: w * emu, Height: h * emu}}
	}
	layouts := []types.LayoutMetadata{{ID: "slideLayout1", Name: "Two Content", Tags: []string{"content"}, Placeholders: []types.PlaceholderInfo{
		ph("title", types.PlaceholderTitle, 0, 40, 30, 880, 60),
		ph("a", types.PlaceholderBody, 1, 40, 110, 430, 360), ph("b", types.PlaceholderBody, 2, 490, 110, 430, 360)}}}
	raw, err := json.Marshal(BuildReport(Inputs{Template: "t", Layouts: layouts}))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"unreached_layouts":[]`, `"draft_layout_map":[]`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("report lacks %s", want)
		}
	}
}
