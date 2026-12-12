package patterns

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// overrides.so_what_lead puts the so-what at the head of the insights column,
// at the takeaway size, instead of under the insights (go-slide-creator-7m8fu).
func TestChartInsightsSplitSoWhatLead(t *testing.T) {
	p := &chartInsightsSplit{}
	values := func() *ChartInsightsSplitValues {
		return &ChartInsightsSplitValues{
			Chart: &types.DiagramSpec{Type: "bar_chart", Data: map[string]any{
				"categories": []any{"A", "B"},
				"series":     []any{map[string]any{"name": "x", "values": []any{1, 2}}},
			}},
			Insights: []string{"FIRSTINSIGHT held.", "Second insight."},
			SoWhat:   "LEADLINE first.",
		}
	}
	order := func(ovr *ChartInsightsSplitOverrides) (lead, insight int, encoded string) {
		t.Helper()
		raw, err := json.Marshal(mustExpandTyped(t, p, ExpandContext{}, values(), ovr))
		if err != nil {
			t.Fatal(err)
		}
		encoded = string(raw)
		return strings.Index(encoded, "LEADLINE"), strings.Index(encoded, "FIRSTINSIGHT"), encoded
	}

	lead, insight, encoded := order(nil)
	if lead < 0 || insight < 0 || lead < insight {
		t.Fatalf("default: so_what at %d, first insight at %d; the so-what closes the column\n%s", lead, insight, encoded)
	}
	lead, insight, encoded = order(&ChartInsightsSplitOverrides{SoWhatLead: true})
	if lead < 0 || insight < 0 || lead > insight {
		t.Fatalf("so_what_lead: so_what at %d, first insight at %d; the so-what must lead the column\n%s", lead, insight, encoded)
	}
}
