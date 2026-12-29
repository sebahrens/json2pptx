package patterns

import (
	"encoding/json"
	"testing"
)

// Heatmap values and column headers are centred in their cells; row labels
// stay left (go-slide-creator-lhfc0).
func TestNumericHeatmapCentresValuesAndHeaders(t *testing.T) {
	p, ok := Default().Get("numeric-heatmap")
	if !ok {
		t.Fatal("numeric-heatmap not registered")
	}
	payload := `{"row_labels":["North","South"],"col_labels":["Q1","Q2"],"values":[[2,4],[3,5]]}`
	values := p.NewValues()
	if err := json.Unmarshal([]byte(payload), values); err != nil {
		t.Fatal(err)
	}
	grid, err := p.Expand(themeCtx(), values, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(grid)
	if err != nil {
		t.Fatal(err)
	}
	var tree any
	if err := json.Unmarshal(out, &tree); err != nil {
		t.Fatal(err)
	}
	aligns := map[string]string{}
	var walk func(any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			if ps, ok := x["paragraphs"].([]any); ok {
				for _, raw := range ps {
					m, _ := raw.(map[string]any)
					s, _ := m["content"].(string)
					a, _ := x["align"].(string)
					aligns[s] = a
				}
			}
			for _, c := range x {
				walk(c)
			}
		case []any:
			for _, c := range x {
				walk(c)
			}
		}
	}
	walk(tree)
	for text, want := range map[string]string{"Q1": "ctr", "5": "ctr", "North": "l"} {
		if aligns[text] != want {
			t.Errorf("%q is aligned %q, want %q (%v)", text, aligns[text], want, aligns)
		}
	}
}
