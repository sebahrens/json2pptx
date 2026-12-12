package slides

import (
	"strings"
	"testing"
)

// TestKPIDegradeReasonNamesEveryBreakUnderAuthoredFields (go-slide-creator-zlrli):
// the budgets that broke are reported together, under the field names the
// author wrote (kpis[0].delta), not the pattern's own (values[0].sub), so one
// validate round fixes them all.
func TestKPIDegradeReasonNamesEveryBreakUnderAuthoredFields(t *testing.T) {
	body := map[string]any{"kpis": []any{
		map[string]any{"value": "41%", "label": "Suppliers covered", "delta": "+12 points vs last year"},
		map[string]any{"value": "1.2k", "label": "Audits"},
		map[string]any{"value": "88", "label": "Score"},
		map[string]any{"value": "9", "label": strings.Repeat("a long label ", 5), "delta": "+3 points vs last year"},
	}}
	reason := KPIDegradeReason(body)
	for _, want := range []string{"kpis[0].delta", "kpis[3].label", "kpis[3].delta"} {
		if !strings.Contains(reason, want) {
			t.Errorf("reason %q does not name %s", reason, want)
		}
	}
	if strings.Contains(reason, "values[") {
		t.Errorf("reason %q leaks the pattern's own field names", reason)
	}
}
