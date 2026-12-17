package slides

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCompileNextStepsPattern(t *testing.T) {
	body := map[string]any{
		"title": "Three actions start the pilot in October",
		"actions": []any{
			map[string]any{"action": "Confirm pilot scope", "owner": "COO", "date": "15 Oct"},
			map[string]any{"title": "Hire the pod", "who": "VP Customer", "due": "31 Oct"},
			"Report the first read-out",
		},
		"decisions": []any{"Approve the €1.2M budget"},
	}
	slide, links, err := CompileNextSteps(Input{Title: "Three actions start the pilot in October", Body: body})
	if err != nil {
		t.Fatal(err)
	}
	if slide.Pattern == nil || slide.Pattern.Name != "next-steps" || slide.LayoutID != "blank-title" {
		t.Fatalf("slide = %+v, want the next-steps pattern", slide)
	}
	var v nextStepsValues
	if err := json.Unmarshal(slide.Pattern.Values, &v); err != nil {
		t.Fatal(err)
	}
	if len(v.Actions) != 3 || v.Actions[1] != (nextStepsAction{Action: "Hire the pod", Owner: "VP Customer", Date: "31 Oct"}) {
		t.Errorf("actions = %+v", v.Actions)
	}
	if len(v.Decisions) != 1 || v.Decisions[0] != "Approve the €1.2M budget" {
		t.Errorf("decisions = %+v", v.Decisions)
	}
	if len(links) < 3 {
		t.Errorf("links = %+v, want title, actions and decisions", links)
	}
}

// Outside the pattern's bounds nothing is lost: actions keep owner and date
// and decisions stay labelled in the bullet fallback.
func TestCompileNextStepsFallback(t *testing.T) {
	body := map[string]any{
		"actions": []any{map[string]any{"action": "Only one", "owner": "COO", "date": "Oct"}},
	}
	if NextStepsPattern(body) != "" || NextStepsDegradeReason(body) == "" {
		t.Fatal("a single action must degrade with a reason")
	}
	slide, _, err := CompileNextSteps(Input{Title: "Next steps", Body: body})
	if err != nil {
		t.Fatal(err)
	}
	if slide.Pattern != nil {
		t.Fatalf("pattern = %+v, want a bullet fallback", slide.Pattern)
	}
	var all []string
	for _, c := range slide.Content {
		if c.BulletsValue != nil {
			all = append(all, *c.BulletsValue...)
		}
	}
	joined := strings.Join(all, "|")
	if !strings.Contains(joined, "Only one — COO, Oct") {
		t.Errorf("fallback bullets = %q", joined)
	}
}

// Four asks, no owners or dates: the decisions are the slide (the numbered
// rows, each a title over a supporting line) and nothing is invented
// (go-slide-creator-dlwn6, v1yc5).
func TestCompileNextStepsDecisionLed(t *testing.T) {
	body := map[string]any{
		"decisions": []any{
			"Approve the operating model — one accountable owner per service line",
			map[string]any{"title": "Fund the Milton Keynes hub", "description": "Phase one, ahead of the January board"},
			"Appoint the programme lead",
			"Confirm the risk appetite statement",
		},
		"actions": []any{"Circulate the paper", "Book the board slot"},
	}
	if !NextStepsDecisionLed(body) || NextStepsPattern(body) != "next-steps" {
		t.Fatalf("four decisions must lead: led=%v reason=%q", NextStepsDecisionLed(body), NextStepsDegradeReason(body))
	}
	slide, _, err := CompileNextSteps(Input{Title: "Four decisions", Body: body})
	if err != nil {
		t.Fatal(err)
	}
	if slide.Pattern == nil || !strings.Contains(string(slide.Pattern.Overrides), `"lead":"decisions"`) {
		t.Fatalf("pattern = %+v, want lead decisions", slide.Pattern)
	}
	var v nextStepsValues
	if err := json.Unmarshal(slide.Pattern.Values, &v); err != nil {
		t.Fatal(err)
	}
	if len(v.Decisions) != 4 || v.Decisions[0] != "Approve the operating model" || v.DecisionDetails[0] != "one accountable owner per service line" ||
		v.DecisionDetails[1] != "Phase one, ahead of the January board" || v.DecisionDetails[2] != "" {
		t.Errorf("decisions = %q details = %q", v.Decisions, v.DecisionDetails)
	}
	for _, a := range v.Actions {
		if a.Owner != "" || a.Date != "" {
			t.Errorf("invented owner or date: %+v", a)
		}
	}
	// Decisions alone, five of them, still make a slide; actions-led stays
	// available on request.
	five := map[string]any{"decisions": []any{"a", "b", "c", "d", "e"}}
	if NextStepsPattern(five) != "next-steps" {
		t.Errorf("five decisions alone: %q", NextStepsDegradeReason(five))
	}
	three := map[string]any{"lead": "actions", "decisions": []any{"a", "b"}, "actions": []any{"x", "y", "z"}}
	if NextStepsDecisionLed(three) {
		t.Error("lead: actions must keep the actions-led slide")
	}
}

func TestKPISnapshotCarriesComparator(t *testing.T) {
	body := map[string]any{"kpis": []any{
		map[string]any{"value": "38%", "label": "Gross margin", "comparator": "vs plan +4 pts"},
		map[string]any{"value": "$12M", "label": "Free cash flow", "vs": "vs PY -2%"},
	}}
	slide, _, err := CompileKPISnapshot(Input{Title: "Margin beat plan", Body: body})
	if err != nil {
		t.Fatal(err)
	}
	if slide.Pattern == nil || !strings.Contains(string(slide.Pattern.Values), `"comparator":"vs plan +4 pts"`) || !strings.Contains(string(slide.Pattern.Values), `"comparator":"vs PY -2%"`) {
		t.Fatalf("pattern values = %s", slide.Pattern.Values)
	}
}

// A big statement's context is a plain line under it: a pull-quote would draw
// quotation marks and an em dash, as if a person said it
// (go-slide-creator-2ux8b).
func TestCompileBigStatementContextIsNotAnAttribution(t *testing.T) {
	body := map[string]any{
		"statement": "Every function keeps its own register, its own scale and its own forum.",
		"context":   "The board cannot see risk on one page, and nobody owns the gap between the registers.",
	}
	if BigStatementPattern(body) != "" {
		t.Fatalf("pattern = %q, want none", BigStatementPattern(body))
	}
	if over := BigStatementOverBudget(body); over != "" {
		t.Fatalf("a context past the old 60-character cap must fit: %s", over)
	}
	slide, _, err := CompileBigStatement(Input{Body: body})
	if err != nil {
		t.Fatal(err)
	}
	if slide.Pattern != nil || slide.ShapeGrid == nil {
		t.Fatalf("slide = %+v, want a one-cell block, not a pull-quote", slide)
	}
	text := string(slide.ShapeGrid.Rows[0].Cells[0].Shape.Text)
	if !strings.Contains(text, "nobody owns the gap") || !strings.Contains(text, "Every function keeps") {
		t.Errorf("text = %s, want statement and context", text)
	}
}

// A big statement is display type sized to fill, the context a smaller plain
// line (go-slide-creator-ybbjd): short sentences take 40pt, the 220-character
// maximum still takes at least 28pt.
func TestCompileBigStatementSetsDisplayType(t *testing.T) {
	for _, tc := range []struct {
		name, statement string
		min, max        float64
	}{
		{"short", "Risk appetite is a business decision.", 40, 40},
		{"long", strings.Repeat("Every principal risk has exactly one accountable owner. ", 4)[:218], 28, 32},
	} {
		t.Run(tc.name, func(t *testing.T) {
			slide, _, err := CompileBigStatement(Input{Body: map[string]any{"statement": tc.statement, "context": "Principle one"}})
			if err != nil {
				t.Fatal(err)
			}
			var text struct {
				Paragraphs []struct {
					Size float64 `json:"size"`
				} `json:"paragraphs"`
				VerticalAlign string `json:"vertical_align"`
			}
			if err := json.Unmarshal(slide.ShapeGrid.Rows[0].Cells[0].Shape.Text, &text); err != nil {
				t.Fatal(err)
			}
			if got := text.Paragraphs[0].Size; got < tc.min || got > tc.max {
				t.Errorf("statement size = %.0fpt, want %.0f-%.0f", got, tc.min, tc.max)
			}
			if ctx := text.Paragraphs[1].Size; ctx >= text.Paragraphs[0].Size || ctx < 18 {
				t.Errorf("context size = %.0fpt, want a plain line of 18pt or more under the statement", ctx)
			}
			if text.VerticalAlign != "ctr" {
				t.Errorf("vertical_align = %q, want the valid OOXML anchor ctr", text.VerticalAlign)
			}
		})
	}
}

func TestCompileNextStepsSingleApprovalKeepsStructuredAction(t *testing.T) {
	title := "Approve the pilot expansion"
	slide, _, err := CompileNextSteps(Input{Title: title, Body: map[string]any{
		"decisions": []any{"Approve expansion to two sites"},
		"actions":   []any{map[string]any{"action": "Run the next pilot", "owner": "Jordan Lee", "date": "15 March"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if slide.Pattern == nil || string(slide.Pattern.Overrides) != `{"lead":"decisions"}` {
		t.Fatalf("expected a decision-led pattern without the two-zone override: %+v", slide.Pattern)
	}
	var v nextStepsValues
	if err := json.Unmarshal(slide.Pattern.Values, &v); err != nil {
		t.Fatal(err)
	}
	if len(v.Actions) != 1 || v.Actions[0] != (nextStepsAction{Action: "Run the next pilot", Owner: "Jordan Lee", Date: "15 March"}) {
		t.Errorf("structured action was changed: %+v", v.Actions)
	}
}
