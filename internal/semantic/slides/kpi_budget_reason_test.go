package slides

import (
	"strings"
	"testing"
)

// A caption past 40 characters wraps in its card at the row's step instead of
// turning the slide into bullets; only past the hard maximum does it degrade,
// and the reason states the maximum and the caption's own length
// (go-slide-creator-qqaeu).
func TestKPILongLabelWrapsBeforeTheSlideDegrades(t *testing.T) {
	kpis := func(label string) map[string]any {
		return map[string]any{"kpis": []any{
			map[string]any{"value": "41%", "label": label},
			map[string]any{"value": "12%", "label": label},
			map[string]any{"value": "9%", "label": label},
		}}
	}
	long := "Share of regional claims settled within the SLA" // 47 characters
	if got := KPIPattern(kpis(long)); got != "kpi-3up" {
		t.Errorf("a 47-character label degraded: pattern %q, reason %q", got, KPIDegradeReason(kpis(long)))
	}
	tooLong := strings.Repeat("claims settled ", 6) // 89 characters
	reason := KPIDegradeReason(kpis(tooLong))
	for _, want := range []string{"maxLength 80", "(89 chars)"} {
		if !strings.Contains(reason, want) {
			t.Errorf("reason %q lacks %q", reason, want)
		}
	}
}

// TestKPIDegradeReasonNamesEveryBreakUnderAuthoredFields (go-slide-creator-zlrli):
// the budgets that broke are reported together, under the field names the
// author wrote (kpis[0].delta), not the pattern's own (values[0].sub), so one
// validate round fixes them all.
func TestKPIDegradeReasonNamesEveryBreakUnderAuthoredFields(t *testing.T) {
	body := map[string]any{"kpis": []any{
		map[string]any{"value": "41%", "label": "Suppliers covered", "delta": "+12 points versus the same quarter last year, restated"},
		map[string]any{"value": "1.2k", "label": "Audits"},
		map[string]any{"value": "88", "label": "Score"},
		map[string]any{"value": "9", "label": strings.Repeat("a long label ", 7), "delta": "+3 points versus the same quarter last year, restated"},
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
