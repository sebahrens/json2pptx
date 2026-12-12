package semantic

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

func processLaneSpec(steps []any) *DeckSpec {
	return &DeckSpec{Meta: DeckMeta{Title: "Handbook"}, Slides: []SlideSpec{{Kind: KindProcess, Body: map[string]any{"title": "Four teams hand an incident over", "steps": steps}}}}
}

// A lane (actor) on every step routes the process to the swimlane pattern, one
// column per step, in the order the actors first act (go-slide-creator-v7hba).
func TestProcessLanesRouteToSwimlane(t *testing.T) {
	steps := []any{
		map[string]any{"label": "Report incident", "lane": "Customer"},
		map[string]any{"label": "Classify and assign", "lane": "Service desk"},
		map[string]any{"label": "Diagnose the cause", "lane": "Engineering"},
		map[string]any{"label": "Confirm restored", "lane": "Customer"},
	}
	spec := processLaneSpec(steps)
	input, result, err := Compile(spec, CompileOptions{})
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	if hasCode(result.Diagnostics, diagnostics.CodeSemanticPatternDegraded) {
		t.Fatalf("degraded: %+v", result.Diagnostics)
	}
	p := input.Slides[0].Pattern
	if p == nil || p.Name != "swimlane" {
		t.Fatalf("pattern = %+v", p)
	}
	var values struct {
		Lanes []struct {
			Actor string
			Steps []string
		}
	}
	if err := json.Unmarshal(p.Values, &values); err != nil {
		t.Fatal(err)
	}
	if len(values.Lanes) != 3 || values.Lanes[0].Actor != "Customer" || values.Lanes[2].Actor != "Engineering" {
		t.Fatalf("lanes = %+v", values.Lanes)
	}
	if got := strings.Join(values.Lanes[0].Steps, "|"); got != "Report incident|||Confirm restored" {
		t.Fatalf("customer steps = %q", got)
	}
	if got := strings.Join(values.Lanes[2].Steps, "|"); got != "||Diagnose the cause|" {
		t.Fatalf("engineering steps = %q", got)
	}
}

// A step with no lane, or a lane count the swimlane cannot hold, keeps the
// ordinary flow with each actor in the step text, and says so.
func TestProcessLanesThatDoNotFitKeepTheActors(t *testing.T) {
	steps := []any{
		map[string]any{"label": "Report incident", "lane": "Customer"},
		map[string]any{"label": "Classify and assign", "lane": "Service desk"},
		map[string]any{"label": "Diagnose the cause"},
	}
	input, result, err := Compile(processLaneSpec(steps), CompileOptions{})
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	if p := input.Slides[0].Pattern; p == nil || p.Name == "swimlane" {
		t.Fatalf("pattern = %+v, want the flow", p)
	}
	if !hasCode(result.Diagnostics, diagnostics.CodeSemanticPatternDegraded) {
		t.Fatalf("no finding for the dropped lanes: %+v", result.Diagnostics)
	}
	if !strings.Contains(string(input.Slides[0].Pattern.Values), "Customer: Report incident") {
		t.Fatalf("actor lost from the flow: %s", input.Slides[0].Pattern.Values)
	}
}
