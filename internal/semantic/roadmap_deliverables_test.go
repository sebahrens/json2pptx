package semantic

import "testing"

// One-liner roadmap phases are drawn as a light strip; validate says that the
// box design needs deliverables, with a patch that adds `items`.
func TestRoadmapOneLinersGetADeliverablesFinding(t *testing.T) {
	phase := func(name, desc string) any { return map[string]any{"name": name, "description": desc} }
	slide := SlideSpec{Kind: KindRoadmap, Body: map[string]any{"title": "Four phases take it to planning", "phases": []any{
		phase("Foundation", "Approve framework"), phase("Embed", "One register per division"),
		phase("Assure", "Second-line challenge"), phase("Mature", "Risk data used in planning"),
	}}}
	got := exhibitFindings(t, slide, StrictnessWarn)
	if len(got) != 1 {
		t.Fatalf("want one finding, got %d: %+v", len(got), got)
	}
	d := got[0]
	if d.Severity != "info" || d.Fix == nil || d.Fix.Kind != "provide_value" {
		t.Fatalf("want an info finding with a provide_value fix, got %+v", d)
	}
	value, _ := d.Fix.Params["value"].([]any)
	if len(value) != 4 {
		t.Fatalf("fix value has %d phases, want 4", len(value))
	}
	if items, _ := value[0].(map[string]any)["items"].([]any); len(items) < 2 {
		t.Errorf("patched phase carries %d items, want 2 or more", len(items))
	}

	// With deliverables there is nothing to say.
	slide.Body["phases"] = []any{
		map[string]any{"name": "A", "items": []any{"x", "y"}},
		map[string]any{"name": "B", "items": []any{"x", "y"}},
		map[string]any{"name": "C", "items": []any{"x", "y"}},
	}
	if got := exhibitFindings(t, slide, StrictnessWarn); len(got) != 0 {
		t.Errorf("phases with items still draw a finding: %+v", got)
	}
}
