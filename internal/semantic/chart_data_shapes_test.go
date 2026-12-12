package semantic

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

// go-slide-creator-dm1j1: a pie fed one series and a waterfall fed categories
// compile to the shape the renderer reads; a repeated chart label is reported.
func TestChartEquivalentDataShapesCompile(t *testing.T) {
	cases := map[string]map[string]any{
		"pie":       {"categories": []any{"A", "B"}, "series": []any{map[string]any{"name": "Cost", "values": []any{60.0, 40.0}}}},
		"waterfall": {"categories": []any{"Start", "Gain", "End"}, "series": []any{map[string]any{"name": "Bridge", "values": []any{10.0, 5.0, 15.0}}}},
	}
	for ctype, data := range cases {
		chart := map[string]any{"type": ctype, "data": data}
		body := map[string]any{"title": "Costs", "insight": "Cost is concentrated", "chart": chart}
		spec := &DeckSpec{Meta: DeckMeta{Title: "Costs"}, Slides: []SlideSpec{{Kind: KindChartInsight, Body: body}}}
		input, result, err := Compile(spec, CompileOptions{})
		if err != nil {
			t.Fatalf("%s: %v: %+v", ctype, err, result.Diagnostics)
		}
		encoded, _ := json.Marshal(input)
		out := string(encoded)
		if !strings.Contains(out, `"values":[`) || strings.Contains(out, `"series":[`) {
			t.Errorf("%s data not normalised: %s", ctype, out)
		}
		if ctype == "waterfall" && (!strings.Contains(out, `"labels":[`) || strings.Contains(out, `"categories":[`)) {
			t.Errorf("waterfall categories not read as labels: %s", out)
		}
		if _, ok := data["series"]; !ok {
			t.Errorf("%s: authored data was mutated", ctype)
		}
	}
}

func TestRegionChartRepeatedLabelIsReported(t *testing.T) {
	chart := func(title string) map[string]any {
		return map[string]any{"type": "bar_chart", "title": title, "data": map[string]any{"categories": []any{"A", "B"}, "series": []any{map[string]any{"name": "x", "values": []any{1.0, 2.0}}}}}
	}
	for title, wantFinding := range map[string]bool{"Annual run cost, EUR M": true, "": false} {
		region := map[string]any{"kind": "chart", "heading": "Annual run cost", "unit": "EUR M", "chart": chart(title)}
		spec := &DeckSpec{Meta: DeckMeta{Title: "Cost"}, Slides: []SlideSpec{{Kind: KindRegions, Body: map[string]any{"title": "Cost", "regions": []any{region, map[string]any{"kind": "text", "body": "Run cost falls"}}}}}}
		found := false
		for _, d := range Validate(spec, StrictnessWarn) {
			if d.Code == diagnostics.CodeSemanticDuplicateCallout && strings.Contains(d.Path, "chart") {
				found = true
			}
		}
		if found != wantFinding {
			t.Errorf("title %q: finding=%v want %v", title, found, wantFinding)
		}
	}
	if containsWord("revenue", "m") {
		t.Error("unit m must not match inside a word")
	}
}
