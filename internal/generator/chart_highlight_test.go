package generator

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A chart emphasises in the template's primary fill, the colour patterns and
// tables use, not in accent1 (go-slide-creator-2dy9q).
func TestChartHighlightIsThePrimaryFill(t *testing.T) {
	theme := []types.ThemeColor{
		{Name: "dk1", RGB: "#000000"}, {Name: "lt1", RGB: "#FFFFFF"},
		{Name: "accent1", RGB: "#E64A19"}, {Name: "accent2", RGB: "#5D4037"},
	}
	spec := &types.DiagramSpec{Type: "bar_chart", Data: map[string]any{}}
	if got := DiagramRenderRequest(spec, theme, "").Style.HighlightColor; got != "#5D4037" {
		t.Errorf("highlight = %q, want the primary fill #5D4037", got)
	}
	spec.Style = &types.DiagramStyle{Colors: []string{"accent1"}}
	if got := DiagramRenderRequest(spec, theme, "").Style.HighlightColor; got != "" {
		t.Errorf("authored colours: highlight = %q, want none", got)
	}
}
