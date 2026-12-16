package slides

import (
	"strings"
	"testing"
)

// go-slide-creator-uczkh: a house over several limits says so in one issue.
func TestHouseBudgetsReportedAllAtOnce(t *testing.T) {
	long := strings.Repeat("x", 150)
	body := map[string]any{
		"objective":  long,
		"foundation": long,
		"pillars": []any{
			map[string]any{"title": "A", "body": []any{"one"}},
			map[string]any{"title": "B", "body": []any{"two"}},
			map[string]any{"title": strings.Repeat("t", 70), "body": []any{"three"}},
		},
	}
	r := resolvePillars(body)
	if !strings.Contains(r.problem, "limits exceeded") || strings.Count(r.problem, ";") < 2 {
		t.Fatalf("want all limits in one problem, got %q", r.problem)
	}
}
