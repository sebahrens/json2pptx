package slides

import (
	"encoding/json"
	"strings"
	"testing"
)

func describedSteps(n int, description string) []any {
	labels := []string{"Scope", "Plan", "Walk through", "Test", "Evaluate", "Report"}
	steps := make([]any, n)
	for i := range steps {
		steps[i] = map[string]any{"label": labels[i], "description": description}
	}
	return steps
}

// go-slide-creator-fqzaz / b0nc2: five or six described steps are numbered rows
// that run the width; a column under a chevron is under 100pt wide at that
// count and wraps a description into fragments (TEXT_WRAPS_NARROW), so the
// chevron strip is for three or four short ones.
func TestCompileProcess_FiveAndSixDescribedStepsAreRows(t *testing.T) {
	for _, n := range []int{5, 6} {
		slide, _, err := CompileProcess(Input{Title: "Process", Body: map[string]any{"steps": describedSteps(n, "Agree the control population with the committee")}})
		if err != nil {
			t.Fatal(err)
		}
		if slide.Pattern == nil || slide.Pattern.Name != "numbered-step-strip" {
			t.Fatalf("%d steps: pattern %+v", n, slide.Pattern)
		}
		var vals struct {
			Style string `json:"style"`
		}
		if err := json.Unmarshal(slide.Pattern.Values, &vals); err != nil {
			t.Fatal(err)
		}
		if vals.Style != "stacked-box" {
			t.Errorf("%d described steps: style %q, want stacked-box rows", n, vals.Style)
		}
	}
}

// go-slide-creator-0tpoe: lanes named up front are drawn even when no step is
// theirs, in the order given.
func TestCompileProcess_DeclaredLanesDrawEmptyLane(t *testing.T) {
	body := map[string]any{
		"lanes": []any{"Requester", "Manager", "HR business partner"},
		"steps": []any{
			map[string]any{"label": "Request", "lane": "Requester"},
			map[string]any{"label": "Approve", "lane": "Manager"},
			map[string]any{"label": "Confirm", "lane": "Requester"},
		},
	}
	if got := ProcessPattern(body); got != "swimlane" {
		t.Fatalf("pattern = %q, want swimlane", got)
	}
	slide, _, err := CompileProcess(Input{Title: "Hand-off", Body: body})
	if err != nil {
		t.Fatal(err)
	}
	var vals struct {
		Lanes []struct {
			Actor string   `json:"actor"`
			Steps []string `json:"steps"`
		} `json:"lanes"`
	}
	if err := json.Unmarshal(slide.Pattern.Values, &vals); err != nil {
		t.Fatal(err)
	}
	if len(vals.Lanes) != 3 || vals.Lanes[2].Actor != "HR business partner" {
		t.Fatalf("lanes = %+v", vals.Lanes)
	}
	if got := strings.Join(vals.Lanes[2].Steps, "|"); got != "||" {
		t.Errorf("supporting lane holds %q, want three empty columns", got)
	}
	// A lane a step names but the list omits is still drawn, after the declared ones.
	body["steps"] = append(body["steps"].([]any), map[string]any{"label": "Audit", "lane": "Compliance"})
	if got := processLanes(ProcessStepDetails(body), processDeclaredLanes(body)); len(got) != 4 || got[3] != "Compliance" {
		t.Errorf("lanes = %v", got)
	}
}

// go-slide-creator-9qd5b: pros and cons are a row each behind a tick or a cross,
// and a pair whose pros / cons differ in number is two lists, not a table read
// across.
func TestComparison_ProsConsRowsAndBalance(t *testing.T) {
	cols := []any{
		map[string]any{"header": "Build", "pros": []any{"Control", "Fit"}, "cons": []any{"Cost", "Time", "Risk"}},
		map[string]any{"header": "Buy", "pros": []any{"Speed"}, "cons": []any{"Lock-in"}},
	}
	body := map[string]any{"columns": cols}
	if got := ComparisonPattern(body); got != "stylish-panels" {
		t.Fatalf("unequal pros / cons: pattern %q, want stylish-panels", got)
	}
	slide, _, err := CompileComparison(Input{Title: "Build or buy", Body: body})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(slide.Pattern.Values), "✓ Control") || !strings.Contains(string(slide.Pattern.Values), "✗ Cost") {
		t.Errorf("panels lost the marks: %s", slide.Pattern.Values)
	}
	if strings.Contains(string(slide.Pattern.Values), "Cons:") {
		t.Errorf("cons still joined into one line: %s", slide.Pattern.Values)
	}
}

// A balanced pair of plain items is still comparison-2col; an unbalanced one is
// two bullet lists, never items joined with a middle dot.
func TestComparison_UnbalancedPairIsTwoLists(t *testing.T) {
	body := map[string]any{"columns": []any{
		map[string]any{"header": "A", "items": []any{"One", "Two", "Three"}},
		map[string]any{"header": "B", "items": []any{"One", "Two", "Three", "Four", "Five", "Six"}},
	}}
	slide, _, err := CompileComparison(Input{Title: "Three versus six", Body: body})
	if err != nil {
		t.Fatal(err)
	}
	if slide.Pattern == nil || slide.Pattern.Name != "stylish-panels" {
		t.Fatalf("pattern %+v", slide.Pattern)
	}
	if strings.Contains(string(slide.Pattern.Values), " · ") {
		t.Errorf("items joined into one paragraph: %s", slide.Pattern.Values)
	}
}

// Six bare labels alone on a slide draw as two rows of three chevrons, not as
// one thin band; any other count of bare labels keeps the compact band
// (go-slide-creator-nealj).
func TestCompileProcess_SixBareLabelsAreTwoRowsOfChevrons(t *testing.T) {
	steps := func(labels ...string) map[string]any {
		var raw []any
		for _, l := range labels {
			raw = append(raw, map[string]any{"label": l})
		}
		return map[string]any{"steps": raw}
	}
	slide, _, err := CompileProcess(Input{Title: "Six stages", Body: steps("Request", "Approve", "Attract", "Select", "Offer", "Onboard")})
	if err != nil {
		t.Fatal(err)
	}
	if slide.Pattern == nil || slide.Pattern.Name != "process-flow" || string(slide.Pattern.Overrides) != `{"rows":2}` {
		t.Fatalf("six bare labels: want process-flow with two rows, got %+v", slide.Pattern)
	}
	var vals processFlowValues
	decodePattern(t, slide.Pattern.Values, &vals)
	for i, st := range vals.Steps {
		if st.Type != "chevron" {
			t.Errorf("step %d type = %q, want chevron", i, st.Type)
		}
	}
	five, _, err := CompileProcess(Input{Title: "Five", Body: steps("A", "B", "C", "D", "E")})
	if err != nil || five.Pattern.Name != "process-flow-compact" {
		t.Fatalf("five bare labels keep the compact band, got %+v (%v)", five.Pattern, err)
	}
}
