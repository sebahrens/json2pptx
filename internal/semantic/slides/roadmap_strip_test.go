package slides

import "testing"

// A roadmap whose phases are one short sentence each is drawn as a light strip
// (timeline-horizontal), not as boxes that would stand empty; phases with
// deliverables, dates, milestones or tracks keep the chevron-and-box design.

func roadmapBody(phases ...any) map[string]any {
	return map[string]any{"phases": phases}
}

func TestRoadmapOneLinersAreDrawnAsAStrip(t *testing.T) {
	body := roadmapBody(
		map[string]any{"name": "Foundation", "description": "Approve framework and appoint risk owners"},
		map[string]any{"name": "Embed", "description": "One register per division; training"},
		map[string]any{"name": "Assure", "description": "Second-line challenge running"},
		map[string]any{"name": "Mature", "description": "Risk information used in planning"},
	)
	slide, _, err := CompileRoadmap(Input{Title: "Four phases", Body: body})
	if err != nil {
		t.Fatal(err)
	}
	if slide.Pattern == nil || slide.Pattern.Name != "timeline-horizontal" {
		t.Fatalf("one-liner phases compile to %+v, want the timeline-horizontal strip", slide.Pattern)
	}
	if !RoadmapDrawnAsStrip(body) {
		t.Error("RoadmapDrawnAsStrip = false for one-liner phases")
	}
}

func TestRoadmapWithDeliverablesKeepsTheBoxes(t *testing.T) {
	for name, body := range map[string]map[string]any{
		"items": roadmapBody(
			map[string]any{"name": "A", "items": []any{"one", "two"}},
			map[string]any{"name": "B", "items": []any{"one", "two"}},
			map[string]any{"name": "C", "items": []any{"one", "two"}}),
		"dates": roadmapBody(
			map[string]any{"name": "A", "date_label": "Q1", "description": "x"},
			map[string]any{"name": "B", "date_label": "Q2", "description": "x"},
			map[string]any{"name": "C", "date_label": "Q3", "description": "x"}),
		"milestone": roadmapBody(
			map[string]any{"name": "A", "description": "x", "milestone": "m"},
			map[string]any{"name": "B", "description": "x"},
			map[string]any{"name": "C", "description": "x"}),
		"two lines": roadmapBody(
			map[string]any{"name": "A", "description": "x\n- y"},
			map[string]any{"name": "B", "description": "x"},
			map[string]any{"name": "C", "description": "x"}),
	} {
		slide, _, err := CompileRoadmap(Input{Title: "t", Body: body})
		if err != nil {
			t.Fatal(err)
		}
		if slide.Pattern == nil || slide.Pattern.Name != "phase-roadmap" {
			t.Errorf("%s: compiles to %+v, want phase-roadmap boxes", name, slide.Pattern)
		}
	}
}
