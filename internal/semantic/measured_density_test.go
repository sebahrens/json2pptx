package semantic

import (
	"strings"
	"testing"
)

// go-slide-creator-3o5om: regions and option_matrix slides are counted by the
// words they ask an audience to read, not as heavy by kind.
func TestMeasuredDensityRegionsAndOptionMatrix(t *testing.T) {
	small := SlideSpec{Kind: KindRegions, Body: map[string]any{"regions": []any{
		map[string]any{"kind": "stat", "value": "12%", "label": "margin"},
		map[string]any{"kind": "text", "text": "Short note"},
	}}}
	if got := measuredDensity(small, DensityHeavy); got != DensityMedium {
		t.Errorf("sparse regions = %s, want medium", got)
	}
	big := SlideSpec{Kind: KindRegions, Body: map[string]any{"regions": []any{
		map[string]any{"kind": "text", "text": strings.Repeat("word ", 90)},
	}}}
	if got := measuredDensity(big, DensityHeavy); got != DensityHeavy {
		t.Errorf("wordy regions = %s, want heavy", got)
	}
	om := SlideSpec{Kind: KindOptionMatrix, Body: map[string]any{
		"criteria": []any{"Cost", "Risk"},
		"options":  []any{map[string]any{"name": "A"}, map[string]any{"name": "B"}},
	}}
	if got := measuredDensity(om, DensityHeavy); got != DensityMedium {
		t.Errorf("small option_matrix = %s, want medium", got)
	}
}
