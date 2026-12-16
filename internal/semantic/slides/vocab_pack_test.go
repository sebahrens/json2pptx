package slides

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// header_groups reach the compiled table as a group row (go-slide-creator-v2vu8).
func TestTableHeaderGroupsCompile(t *testing.T) {
	body := segmentTable(map[string]any{
		"header_groups": []any{map[string]any{"label": ""}, map[string]any{"label": "Revenue", "span": 2}},
	})
	table := compiledTable(t, body)
	if table == nil {
		t.Fatal("table not compiled")
	}
	if len(table.HeaderGroups) != 2 || table.HeaderGroups[1].Label != "Revenue" || table.HeaderGroups[1].Span != 2 {
		t.Fatalf("header groups = %+v", table.HeaderGroups)
	}
	spec := table.ToTableSpec()
	if len(spec.HeaderGroups) != len(table.Headers) {
		t.Errorf("group cells = %d, want one per column (%d)", len(spec.HeaderGroups), len(table.Headers))
	}
	// A bare label spans one column, and an alias is read.
	alias := compiledTable(t, segmentTable(map[string]any{"column_groups": []any{"A", "B", "C"}}))
	if alias == nil || len(alias.HeaderGroups) != 3 || alias.HeaderGroups[2].Span != 1 {
		t.Errorf("column_groups alias: %+v", alias)
	}
}

// Milestones with a phase or an end date are gantt rows: up to 14 of them, and
// the phase reaches the pattern (go-slide-creator-v2vu8).
func TestTimelineGanttPhasesAndFourteenRows(t *testing.T) {
	var stops []any
	for i := 0; i < 14; i++ {
		stops = append(stops, map[string]any{
			"label": fmt.Sprintf("Task %d", i+1), "date": "2027-01", "end_date": "2027-03",
			"phase": fmt.Sprintf("Phase %d", i/5+1),
		})
	}
	body := timelineBody(stops...)
	if got := TimelinePattern(body); got != "timeline-horizontal" {
		t.Fatalf("14 gantt rows: TimelinePattern = %q (over: %q)", got, TimelineOverBudget(body))
	}
	slide, _, err := CompileTimeline(Input{Body: body})
	if err != nil {
		t.Fatal(err)
	}
	if slide.Pattern == nil || !strings.Contains(string(slide.Pattern.Overrides), "gantt") {
		t.Fatalf("a phased timeline must select the gantt style: %+v", slide.Pattern)
	}
	var values []timelineStop
	if err := json.Unmarshal(slide.Pattern.Values, &values); err != nil {
		t.Fatal(err)
	}
	if values[0].Phase != "Phase 1" || values[13].Phase != "Phase 3" {
		t.Errorf("phases not carried: %q ... %q", values[0].Phase, values[13].Phase)
	}

	// A phase alone (no end dates) still makes it a gantt, 15 rows do not fit,
	// and eleven plain dated stops are still too many for a line of dots.
	over := timelineBody(append(stops, map[string]any{"label": "One more", "date": "2027-04", "end_date": "2027-05"})...)
	if got := TimelinePattern(over); got != "" {
		t.Errorf("15 gantt rows: TimelinePattern = %q, want the bullet fallback", got)
	}
	var plain []any
	for i := 0; i < 11; i++ {
		plain = append(plain, milestone(fmt.Sprintf("Stop %d", i), "2027-01", ""))
	}
	if got := TimelinePattern(timelineBody(plain...)); got != "" {
		t.Errorf("11 dots stops: TimelinePattern = %q, want the bullet fallback", got)
	}
}
