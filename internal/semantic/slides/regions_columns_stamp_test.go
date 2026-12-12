package slides

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
)

// A columns slide whose shares nobody authored carries the stamp the engine
// reads to re-split the width by what its text and table regions measure
// (go-slide-creator-2kee4); an authored size_pct keeps the compiler's split.
func TestRegionsColumnsStampLetsTheEngineMeasureTheWidth(t *testing.T) {
	chart := map[string]any{"kind": RegionChart, "chart": map[string]any{"type": "bar_chart", "data": map[string]any{
		"categories": []any{"Q1", "Q2"}, "series": []any{map[string]any{"name": "Revenue", "values": []any{1.0, 2.0}}}}}}
	text := map[string]any{"kind": RegionText, "bullets": []any{"Revenue up 75%", "Q4 strongest"}}
	compile := func(regions ...map[string]any) string {
		slide, _, err := CompileRegions(Input{Body: policyBody(ArrangeColumns, regions...)})
		if err != nil {
			t.Fatal(err)
		}
		return slide.ShapeGrid.Source
	}
	if got := compile(chart, text); got != jsonschema.CompilerRegionsColumnsSource {
		t.Errorf("source = %q, want the columns stamp", got)
	}
	authored := map[string]any{"kind": RegionText, "size_pct": 40.0, "bullets": []any{"Revenue up 75%"}}
	if got := compile(chart, authored); got == jsonschema.CompilerRegionsColumnsSource {
		t.Errorf("source = %q: an authored share must keep the compiler's split", got)
	}
}
