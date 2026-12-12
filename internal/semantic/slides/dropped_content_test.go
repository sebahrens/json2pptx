package slides

import (
	"strings"
	"testing"
)

func TestRoadmapDroppedContent_ListMilestone(t *testing.T) {
	body := map[string]any{"phases": []any{
		map[string]any{"name": "Quick wins", "milestone": []any{"a", "b"}},
		map[string]any{"name": "Tooling", "milestone": "Live"},
	}}
	got := RoadmapDroppedContent(body)
	if len(got) != 1 || got[0].Field != "phases[0].milestone" || !strings.Contains(got[0].Message, "DROPPED") {
		t.Fatalf("want one finding at phases[0].milestone, got %+v", got)
	}
}

func TestTimelineDroppedContent_NoLabelAndListValue(t *testing.T) {
	body := map[string]any{"milestones": []any{
		map[string]any{"date": "Q1", "body": "no label here"},
		map[string]any{"label": "Pilot", "date": []any{"Q2"}},
		map[string]any{"label": "Rollout", "date": "Q3"},
	}}
	got := TimelineDroppedContent(body)
	if len(got) != 2 || got[0].Field != "milestones[0]" || got[1].Field != "milestones[1].date" {
		t.Fatalf("want findings at milestones[0] and milestones[1].date, got %+v", got)
	}
}
