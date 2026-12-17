package semantic

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
)

// The examples use fuller payloads than the pattern exemplars. Check the
// published slide, after those substitutions, against the claim in its title.
func TestExampleClaims(t *testing.T) {
	for _, tc := range []struct {
		kind         SlideKind
		field, claim string
		count        int
	}{
		{KindSources, "entries", "Ten sources", 10},
		{KindPyramid, "tiers", "Five levels", 5},
		{KindTimelineVertical, "stops", "Four milestones", 4},
		{KindBulletChart, "rows", "Six KPIs remain below target", 6},
		{KindStatusBoard, "rows", "Delivery is at risk across all six workstreams", 6},
		{KindShareBars, "bars", "People account for 70%", 3},
	} {
		t.Run(string(tc.kind), func(t *testing.T) {
			ex := KindExample(tc.kind)
			title, _ := ex["title"].(string)
			rows, _ := ex[tc.field].([]any)
			if !strings.HasPrefix(title, tc.claim) || len(rows) != tc.count {
				t.Fatalf("%q with %d %s", title, len(rows), tc.field)
			}
			for _, item := range rows {
				row, _ := item.(map[string]any)
				switch tc.kind {
				case KindBulletChart:
					if row["actual"].(float64) >= row["target"].(float64) {
						t.Fatalf("not below target: %v", row)
					}
				case KindStatusBoard:
					if ex["columns"].([]any)[1] != "Delivery" || row["statuses"].([]any)[1] != "amber" {
						t.Fatalf("unexpected delivery status: %v", row)
					}
				}
			}
			if tc.kind == KindShareBars {
				shares := map[string]float64{}
				for _, item := range rows {
					bar := item.(map[string]any)
					shares[bar["label"].(string)] = bar["value"].(float64)
				}
				if shares["People"] != 70 || shares["Algorithms"]+shares["Technology"] != 30 || ex["unit"] != "%" {
					t.Fatal(shares)
				}
			}
		})
	}
}
func TestChartInsightTrend(t *testing.T) {
	data, err := json.Marshal(KindExample(KindChartInsight))
	if err != nil {
		t.Fatal(err)
	}
	var slide struct {
		Title    string
		Insights []string
		Chart    struct {
			Data struct {
				Series      []struct{ Values []float64 }
				Annotations []struct {
					Kind, X string
					Y       float64
				}
			}
		}
	}
	if err := json.Unmarshal(data, &slide); err != nil {
		t.Fatal(err)
	}
	v := slide.Chart.Data.Series[0].Values
	if len(slide.Chart.Data.Annotations) != 1 {
		t.Fatal("expected a single Q4 plan point")
	}
	plan := slide.Chart.Data.Annotations[0]
	if plan.Kind != "callout" || plan.X != "Q4" || plan.Y != 42 || !strings.Contains(slide.Insights[0], "Q1 to Q4") {
		t.Fatalf("wrong comparison period or plan scope: %+v", slide)
	}
	if slide.Title != "Revenue rose every quarter" || len(v) != 4 || !(v[0] < v[1] && v[1] < v[2] && v[2] < v[3]) {
		t.Fatalf("%q: %v", slide.Title, v)
	}
	if math.Round(100*(v[3]/v[0]-1)) != 41 || !strings.Contains(slide.Insights[0], "41%") || v[3]-plan.Y != 6 || !strings.Contains(slide.Insights[1], "$6M") {
		t.Fatal(slide.Insights)
	}
}

func TestHandoverDecisionPrecedesImplementation(t *testing.T) {
	ex := KindExample(KindNextSteps)
	decisions := ex["decisions"].([]any)
	actions := ex["actions"].([]any)
	if len(decisions) != 1 || decisions[0] != "Approve the handover policy for cases reopened after the original team goes offline" || len(actions) != 1 {
		t.Fatalf("council must decide before implementation: %v", ex)
	}
	action := actions[0].(map[string]any)
	if action["action"] != "Publish the rota for out-of-hours handovers after council approval" || action["owner"] != "Service lead" || action["date"] != nil {
		t.Fatalf("unexpected follow-up or invented deadline: %v", action)
	}
}
