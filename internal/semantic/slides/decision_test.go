package slides

import (
	"encoding/json"
	"strings"
	"testing"
)

func option(label, detail string) map[string]any {
	m := map[string]any{"label": label}
	if detail != "" {
		m["detail"] = detail
	}
	return m
}

func decisionBody(options ...any) map[string]any {
	return map[string]any{
		"title":          "The H2 retention bet",
		"recommendation": "Stand up a dedicated SMB customer-success pod in Q3.",
		"options":        options,
	}
}

// The ask is the slide a board deck exists for and it compiled to the plainest
// page in the deck: a bold paragraph and a column of dashes
// (go-slide-creator-4ndv).
func TestCompileDecisionGivesTheAskAVisual(t *testing.T) {
	t.Run("three detailed options become side-by-side cards", func(t *testing.T) {
		body := decisionBody(
			option("Hold current coverage", "No new cost, and churn keeps climbing through the year while the whole segment grows."),
			option("Fund a success pod", "Four people from Q3; protects net retention and gives the segment a named owner."),
			option("Offshore support", "Cheapest per seat, but the escalation path gets longer and response times slip a lot."),
		)
		if got := DecisionPattern(body); got != "card-grid" {
			t.Fatalf("DecisionPattern = %q, want card-grid (the grey numbered rows belong to the plan, go-slide-creator-amj2v)", got)
		}
		slide, _, err := CompileDecision(Input{Body: body})
		if err != nil {
			t.Fatalf("compile: %v", err)
		}
		if slide.Pattern == nil || slide.Pattern.Name != "card-grid" {
			t.Fatalf("pattern = %+v", slide.Pattern)
		}
		var values decisionCardValues
		if err := json.Unmarshal(slide.Pattern.Values, &values); err != nil {
			t.Fatalf("values %s: %v", slide.Pattern.Values, err)
		}
		if len(values.Cells) != 3 || values.Cells[0].Body != "No new cost, and churn keeps climbing through the year while the whole segment grows." {
			t.Errorf("cells = %+v", values.Cells)
		}
		// The ask lands in the callout band, which is where it belongs.
		if slide.Pattern.Callout == nil || !strings.Contains(slide.Pattern.Callout.Text, "success pod") {
			t.Errorf("callout = %+v, want the recommendation", slide.Pattern.Callout)
		}
	})

	t.Run("five options become numbered boxes", func(t *testing.T) {
		body := decisionBody(
			option("Hold current coverage", "No new cost, and churn keeps climbing."),
			option("Fund a success pod", "Four people from Q3."),
			option("Offshore support", "Cheapest per seat."),
			option("Partner", "Shared cost."),
			option("Acquire", "Fast and costly."),
		)
		if got := DecisionPattern(body); got != "numbered-step-strip" {
			t.Fatalf("DecisionPattern = %q, want numbered-step-strip", got)
		}
		slide, _, err := CompileDecision(Input{Body: body})
		if err != nil {
			t.Fatalf("compile: %v", err)
		}
		if slide.Pattern == nil || slide.Pattern.Name != "numbered-step-strip" {
			t.Fatalf("pattern = %+v", slide.Pattern)
		}
		var values decisionStripValues
		if err := json.Unmarshal(slide.Pattern.Values, &values); err != nil {
			t.Fatalf("values %s: %v", slide.Pattern.Values, err)
		}
		if len(values.Steps) != 5 || values.Steps[0].Body != "No new cost, and churn keeps climbing." {
			t.Errorf("steps = %+v", values.Steps)
		}
	})

	t.Run("two detailed options become two cards", func(t *testing.T) {
		body := decisionBody(
			option("Build in house", "Full control, nine months before the first wave."),
			option("Buy the platform", "Live in three months on someone else's roadmap."),
		)
		if got := DecisionPattern(body); got != "card-grid" {
			t.Fatalf("DecisionPattern = %q, want card-grid", got)
		}
		slide, _, err := CompileDecision(Input{Body: body})
		if err != nil {
			t.Fatalf("compile: %v", err)
		}
		var values decisionCardValues
		if err := json.Unmarshal(slide.Pattern.Values, &values); err != nil {
			t.Fatalf("values %s: %v", slide.Pattern.Values, err)
		}
		if values.Columns != 2 || values.Rows != 1 || len(values.Cells) != 2 {
			t.Errorf("grid = %+v", values)
		}
		if slide.Pattern.Callout == nil {
			t.Error("the ask lost its callout band")
		}
	})
}

func TestDecisionKeepsTakeawayOutOfCallout(t *testing.T) {
	body := decisionBody(option("Build", "Full control."), option("Buy", "Fast launch."))
	body["takeaway"] = "Begin vendor diligence next week."
	slide, _, err := CompileDecision(Input{Body: body, Takeaway: body["takeaway"].(string)})
	if err != nil {
		t.Fatal(err)
	}
	// A distinct takeaway neither runs on into the recommendation callout
	// (go-slide-creator-8w4rb) nor stacks a second band under it: the slide
	// has one conclusion band and the takeaway goes to the speaker notes
	// (go-slide-creator-zvu7c).
	if slide.Takeaway != "" {
		t.Fatalf("takeaway band = %q, want none beside the recommendation", slide.Takeaway)
	}
	if !strings.Contains(slide.SpeakerNotes, body["takeaway"].(string)) {
		t.Fatalf("speaker notes = %q, want the dropped takeaway kept", slide.SpeakerNotes)
	}
	if want := body["recommendation"].(string); slide.Pattern.Callout.Text != want {
		t.Errorf("callout = %q, want %q", slide.Pattern.Callout.Text, want)
	}
}

func TestDecisionTakeawayWithoutRecommendationUsesCallout(t *testing.T) {
	body := decisionBody(option("Build", "Full control."), option("Buy", "Fast launch."))
	delete(body, "recommendation")
	body["takeaway"] = "Begin vendor diligence next week."
	slide, links, err := CompileDecision(Input{Body: body, Takeaway: body["takeaway"].(string)})
	if err != nil {
		t.Fatal(err)
	}
	if slide.Pattern == nil || slide.Pattern.Callout == nil || slide.Pattern.Callout.Text != body["takeaway"] || slide.Takeaway != "" {
		t.Fatalf("takeaway should occupy one callout: %+v", slide)
	}
	if got := links[len(links)-1].SemanticPath; !strings.HasSuffix(got, ".takeaway") {
		t.Errorf("callout source = %q, want takeaway", got)
	}
}

// Outside the visuals' bounds it keeps the content slide it has always
// produced, and the finding says why.
func TestDecisionDegradesWithAReason(t *testing.T) {
	cases := []struct {
		name   string
		body   map[string]any
		reason string
	}{
		{
			name:   "one option",
			body:   decisionBody(option("Fund the pod", "Four people from Q3.")),
			reason: "has one option",
		},
		{
			name:   "two options, one bare",
			body:   decisionBody(option("Build in house", "Full control."), option("Buy", "")),
			reason: "says only what it is called",
		},
		{
			name: "seven options",
			body: decisionBody(
				option("a", ""), option("b", ""), option("c", ""), option("d", ""),
				option("e", ""), option("f", ""), option("g", ""),
			),
			reason: "has 7 options",
		},
		{
			name: "a label written as a sentence",
			body: decisionBody(
				option(strings.Repeat("a", 70), ""), option("b", ""), option("c", ""),
			),
			reason: "label is 70 characters",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := DecisionPattern(c.body); got != "" {
				t.Errorf("DecisionPattern = %q, want the content slide", got)
			}
			if over := DecisionOverBudget(c.body); !strings.Contains(over, c.reason) {
				t.Errorf("DecisionOverBudget = %q, want it to mention %q", over, c.reason)
			}
			slide, _, err := CompileDecision(Input{Body: c.body})
			if err != nil {
				t.Fatalf("compile: %v", err)
			}
			if slide.Pattern != nil {
				t.Errorf("expected the content slide, got pattern %s", slide.Pattern.Name)
			}
			if len(slide.Content) == 0 {
				t.Error("the content slide lost everything")
			}
		})
	}
}

// go-slide-creator-0w4va: past the strip's six, options with details become
// cards, whatever the count — card-grid arranges seven as 4 + 3.
func TestDecisionManyOptionsBecomeCards(t *testing.T) {
	for _, n := range []int{7, 9, 12} {
		opts := make([]any, n)
		for i := range opts {
			opts[i] = option(string(rune('A'+i)), "What it means.")
		}
		body := decisionBody(opts...)
		if got := DecisionPattern(body); got != "card-grid" {
			t.Fatalf("%d options: DecisionPattern = %q, want card-grid", n, got)
		}
		slide, _, err := CompileDecision(Input{Body: body})
		if err != nil {
			t.Fatalf("%d options: %v", n, err)
		}
		var values decisionCardValues
		if err := json.Unmarshal(slide.Pattern.Values, &values); err != nil {
			t.Fatal(err)
		}
		if values.Columns != 0 || values.Rows != 0 || len(values.Cells) != n {
			t.Errorf("%d options: values = %+v, want %d cells and no stated grid", n, values, n)
		}
	}
	opts := make([]any, 13)
	for i := range opts {
		opts[i] = option(string(rune('A'+i)), "What it means.")
	}
	if got := DecisionPattern(decisionBody(opts...)); got != "" {
		t.Errorf("13 options: DecisionPattern = %q, want the content slide", got)
	}
}

// Three bare labels still fit the numbered boxes: the strip needs a label, not
// a detail. It is the two-card treatment that needs both.
func TestDecisionBareLabelsStillGetTheStrip(t *testing.T) {
	body := decisionBody("Hold coverage", "Fund the pod", "Offshore support")
	if got := DecisionPattern(body); got != "numbered-step-strip" {
		t.Errorf("DecisionPattern = %q, want numbered-step-strip", got)
	}
}

// The content slide keeps each detail with the option it belongs to.
func TestDecisionContentFallbackKeepsTheDetails(t *testing.T) {
	body := decisionBody(option("Fund the pod", "Four people from Q3."))
	slide, _, err := CompileDecision(Input{Body: body})
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	encoded, err := json.Marshal(slide.Content)
	if err != nil {
		t.Fatalf("marshal content: %v", err)
	}
	for _, want := range []string{"Stand up a dedicated SMB", "Fund the pod — Four people from Q3."} {
		if !strings.Contains(string(encoded), want) {
			t.Errorf("the content slide dropped %q: %s", want, encoded)
		}
	}
}

// The spellings an author reaches for all resolve, and an option written as one
// line keeps its detail.
func TestDecisionOptionForms(t *testing.T) {
	for _, field := range []string{"options", "choices", "alternatives"} {
		body := map[string]any{field: []any{"Hold", "Fund", "Offshore"}}
		if n := len(DecisionOptions(body)); n != 3 {
			t.Errorf("%s: resolved %d options, want 3", field, n)
		}
	}
	for _, sep := range []string{" | ", " — ", " - "} {
		body := map[string]any{"options": []any{"Fund the pod" + sep + "Four people from Q3."}}
		got := DecisionOptions(body)
		if len(got) != 1 || got[0].Label != "Fund the pod" || got[0].Detail != "Four people from Q3." {
			t.Errorf("%q: resolved %+v", sep, got)
		}
	}
	for _, key := range []string{"detail", "description", "body", "summary"} {
		body := map[string]any{"options": []any{map[string]any{"label": "Fund", key: "Four people."}}}
		got := DecisionOptions(body)
		if len(got) != 1 || got[0].Detail != "Four people." {
			t.Errorf("%s: resolved %+v", key, got)
		}
	}
	// An entry with no label is dropped rather than drawing a blank box.
	body := map[string]any{"options": []any{"Fund", map[string]any{"detail": "orphan"}}}
	if n := len(DecisionOptions(body)); n != 1 {
		t.Errorf("resolved %d options, want the 1 with a label", n)
	}
}

func TestDecisionRecommendedOptionSurvivesEveryLayout(t *testing.T) {
	for _, tc := range []struct {
		name        string
		options     []any
		wantPattern string
	}{
		{"strip", []any{option("Hold", "Wait"), map[string]any{"label": "Fund", "detail": "Act now", "recommended": true}, option("Outsource", "Delegate"), option("Partner", "Share"), option("Buy", "Own")}, "numbered-step-strip"},
		{"side-by-side", []any{option("Hold", "Wait and keep paying the current cost while churn keeps climbing every single quarter"), map[string]any{"label": "Fund", "detail": "Act now: four people from Q3 protect net retention in the segment this year and next", "recommended": true}, option("Outsource", "Delegate support to a partner; cheapest per seat but a longer escalation path for hard cases")}, "card-grid"},
		{"short details keep the strip", []any{option("Hold", "Wait"), map[string]any{"label": "Fund", "detail": "Act now", "recommended": true}, option("Outsource", "Delegate")}, "numbered-step-strip"},
		{"cards", []any{option("Build", "Slow"), map[string]any{"label": "Buy", "detail": "Fast", "recommended": true}}, "card-grid"},
		{"fallback", []any{map[string]any{"label": "Fund", "detail": "Act now", "recommended": true}}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			slide, _, err := CompileDecision(Input{Body: decisionBody(tc.options...)})
			if err != nil {
				t.Fatal(err)
			}
			if tc.wantPattern == "" {
				encoded, _ := json.Marshal(slide.Content)
				if !strings.Contains(string(encoded), "Recommended: Fund") {
					t.Fatalf("fallback lost selection: %s", encoded)
				}
				return
			}
			if slide.Pattern == nil || slide.Pattern.Name != tc.wantPattern {
				t.Fatalf("pattern = %+v", slide.Pattern)
			}
			if !strings.Contains(string(slide.Pattern.Values), `"recommended":true`) {
				t.Fatalf("pattern lost selection: %s", slide.Pattern.Values)
			}
		})
	}
}

// go-slide-creator-3hcw6: a recommendation that combines two options marks
// both, by flag or by the slide-level list, and the band names both when the
// author wrote no recommendation; one recommended option renders as before.
func TestDecisionCombinedRecommendation(t *testing.T) {
	options := func(flagged bool) []any {
		return []any{
			map[string]any{"label": "Renegotiate now", "detail": "Locks the price.", "recommended": flagged},
			map[string]any{"label": "Start re-platforming", "detail": "Removes the dependency.", "recommended": flagged},
			option("Wait a year", "Keeps the options open."),
		}
	}
	for name, body := range map[string]map[string]any{
		"flags":      {"title": "The ask", "options": options(true)},
		"list":       {"title": "The ask", "options": options(false), "recommended": []any{"renegotiate now", float64(1)}},
		"choices":    {"title": "The ask", "choices": options(true)},
		"name alone": {"title": "The ask", "options": options(false), "recommended": []any{"Renegotiate now", "Start re-platforming"}},
	} {
		t.Run(name, func(t *testing.T) {
			if n := DecisionRecommendedCount(body); n != 2 {
				t.Fatalf("recommended count = %d, want 2", n)
			}
			slide, links, err := CompileDecision(Input{Body: body})
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Count(string(slide.Pattern.Values), `"recommended":true`); got != 2 {
				t.Errorf("%d steps marked recommended, want 2: %s", got, slide.Pattern.Values)
			}
			if slide.Pattern.Callout == nil || slide.Pattern.Callout.Text != "Recommended: Renegotiate now and Start re-platforming" {
				t.Errorf("band = %+v, want it to name both options", slide.Pattern.Callout)
			}
			if got := semanticFor(links, "slides[0].pattern.callout.text"); got != "slides[0].options" {
				t.Errorf("band maps to %q, want slides[0].options", got)
			}
		})
	}

	t.Run("an authored recommendation is kept", func(t *testing.T) {
		body := map[string]any{"title": "The ask", "options": options(true), "recommendation": "Do both, in that order."}
		slide, _, err := CompileDecision(Input{Body: body})
		if err != nil {
			t.Fatal(err)
		}
		if slide.Pattern.Callout == nil || slide.Pattern.Callout.Text != "Do both, in that order." {
			t.Errorf("band = %+v", slide.Pattern.Callout)
		}
	})

	t.Run("one recommended option has no invented band", func(t *testing.T) {
		body := map[string]any{"title": "The ask", "options": options(false), "recommended": "Wait a year"}
		slide, _, err := CompileDecision(Input{Body: body})
		if err != nil {
			t.Fatal(err)
		}
		if slide.Pattern.Callout != nil {
			t.Errorf("band = %+v, want none", slide.Pattern.Callout)
		}
		if got := strings.Count(string(slide.Pattern.Values), `"recommended":true`); got != 1 {
			t.Errorf("%d steps marked recommended, want 1: %s", got, slide.Pattern.Values)
		}
	})
}

func semanticFor(links []SourceLink, rawPath string) string {
	for _, l := range links {
		if l.RawPath == rawPath {
			return l.SemanticPath
		}
	}
	return ""
}
