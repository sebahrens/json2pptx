package deterministic

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
)

func TestScoreFromFindings_NoFindings(t *testing.T) {
	ds := ScoreFromFindings(nil, 3)
	if ds.OverallScore != 100 {
		t.Errorf("overall = %d, want 100", ds.OverallScore)
	}
	if ds.Summary.ProblemSlidesCount != 0 {
		t.Errorf("problem slides = %d, want 0", ds.Summary.ProblemSlidesCount)
	}
	if ds.Summary.SlideCount != 3 {
		t.Errorf("slide count = %d, want 3", ds.Summary.SlideCount)
	}
	if len(ds.PerSlide) != 3 {
		t.Errorf("per_slide len = %d, want 3", len(ds.PerSlide))
	}
	for _, ss := range ds.PerSlide {
		if ss.Score != 100 {
			t.Errorf("slide %d score = %d, want 100", ss.Index, ss.Score)
		}
	}
}

func TestScoreFromFindings_WithFindings(t *testing.T) {
	findings := []patterns.FitFinding{
		{
			ValidationError: patterns.ValidationError{
				Path:    "/slides/0/content/body",
				Code:    "text_overflow",
				Message: "text overflows placeholder",
			},
			Action: "shrink_or_split",
		},
		{
			ValidationError: patterns.ValidationError{
				Path:    "/slides/0/shape_grid/rows/0/cells/0",
				Code:    "footer_collision",
				Message: "shape collides with footer",
			},
			Action: "review",
		},
		{
			ValidationError: patterns.ValidationError{
				Path:    "/slides/1/content/title",
				Code:    "title_wraps",
				Message: "title wraps to second line",
			},
			Action: "review",
		},
		{
			ValidationError: patterns.ValidationError{
				Path:    "/slides/0/content/body",
				Code:    "contrast_autofixed",
				Message: "auto-fixed low-contrast text",
			},
			Action: "info",
		},
	}

	ds := ScoreFromFindings(findings, 3)

	// Slide 0: shrink_or_split(-15) + footer_collision(-25, a composition
	// fault: go-slide-creator-rvdsy) + info(0) = 60
	if ds.PerSlide[0].Score != 60 {
		t.Errorf("slide 0 score = %d, want 60", ds.PerSlide[0].Score)
	}
	// Slide 1: review(-5) = 95
	if ds.PerSlide[1].Score != 95 {
		t.Errorf("slide 1 score = %d, want 95", ds.PerSlide[1].Score)
	}
	// Slide 2: no findings = 100
	if ds.PerSlide[2].Score != 100 {
		t.Errorf("slide 2 score = %d, want 100", ds.PerSlide[2].Score)
	}
	// Overall: (60 + 95 + 100) / 3 = 85
	if ds.OverallScore != 85 {
		t.Errorf("overall = %d, want 85", ds.OverallScore)
	}
	// Slide 1's only finding is title_wraps, which is exempt from the
	// problem-slide count: a 44pt headline running to two lines is ordinary
	// design, not a defect (go-slide-creator-q7ar). Slide 0 still counts.
	if ds.Summary.ProblemSlidesCount != 1 {
		t.Errorf("problem slides = %d, want 1", ds.Summary.ProblemSlidesCount)
	}

	// Check top_codes.
	if len(ds.Summary.TopCodes) == 0 {
		t.Fatal("top_codes is empty")
	}
}

func TestSubstantiveReviewFindingsFailPoorDeckGate(t *testing.T) {
	findings := []patterns.FitFinding{}
	for _, item := range []struct {
		slide int
		code  string
	}{
		{0, patterns.ErrCodeBodyTooLong},
		{1, patterns.ErrCodeBodyTooLong},
		{2, patterns.ErrCodeSlideNearlyEmpty},
		{3, patterns.ErrCodeSlideNearlyEmpty},
		{4, patterns.ErrCodeTextBelowReadableMin},
		{5, patterns.ErrCodeLowContrastHighlight},
	} {
		findings = append(findings, patterns.FitFinding{
			ValidationError: patterns.ValidationError{Path: fmt.Sprintf("/slides/%d/content", item.slide), Code: item.code},
			Action:          "review",
		})
	}
	ds := ScoreFromFindings(findings, 6)
	if ds.OverallScore >= 70 {
		t.Fatalf("visibly poor deck scored %d, want below 70", ds.OverallScore)
	}
	gate := EvaluateQualityGate(ds, findings, DefaultQualityGateCriteria())
	if gate.Passed {
		t.Fatalf("poor deck passed quality gate: %+v", gate)
	}
	// One damaged slide in a longer deck must not disappear into the mean.
	one := ScoreFromFindings(findings[:1], 6)
	if one.OverallScore < DefaultQualityGateMinScore {
		t.Fatalf("test needs a score above the numeric threshold, got %d", one.OverallScore)
	}
	if isolatedGate := EvaluateQualityGate(one, findings[:1], DefaultQualityGateCriteria()); isolatedGate.Passed {
		t.Fatalf("single substantive finding was diluted by clean slides: %+v", isolatedGate)
	}
	for _, tc := range []struct {
		name    string
		finding patterns.FitFinding
		want    int
	}{
		{name: "substantive review", finding: findings[0], want: 20},
		{name: "optional review", finding: patterns.FitFinding{ValidationError: patterns.ValidationError{Code: patterns.ErrCodeTitleWraps}, Action: "review"}, want: 5},
		{name: "informational code remains informational", finding: patterns.FitFinding{ValidationError: patterns.ValidationError{Code: patterns.ErrCodeBodyTooLong}, Action: "info"}, want: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := findingWeight(tc.finding); got != tc.want {
				t.Errorf("weight = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestPredictedReadabilityPenalizesButDoesNotBlockGate(t *testing.T) {
	base := patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Path: "/slides/0/pattern/rows/0/cells/0/shape/text",
			Code: patterns.ErrCodeTextBelowReadableMin,
			Fix: &patterns.FixSuggestion{Kind: "reduce_cell_text", Params: map[string]any{
				"actual_pt": 10.2, "min_pt": 12, "measurement_source": "predicted",
			}},
		},
		Action: "review",
	}
	if got := findingWeight(base); got != 20 {
		t.Fatalf("predicted small text weight = %d, want 20", got)
	}
	if IsSubstantiveReview(base) {
		t.Fatal("predicted autofit must not be a fixed gate blocker")
	}
	for _, source := range []string{"authored", "generated"} {
		t.Run(source, func(t *testing.T) {
			finding := base
			finding.Fix = &patterns.FixSuggestion{Kind: "reduce_cell_text", Params: map[string]any{
				"actual_pt": 8.0, "min_pt": 12, "measurement_source": source,
			}}
			if !IsSubstantiveReview(finding) {
				t.Fatal("confirmed small text did not block the gate")
			}
			score := ScoreFromFindings([]patterns.FitFinding{finding}, 6)
			if gate := EvaluateQualityGate(score, []patterns.FitFinding{finding}, DefaultQualityGateCriteria()); gate.Passed {
				t.Fatalf("confirmed 8pt text passed a diluted gate: %+v", gate)
			}
		})
	}
}

func TestScoreFromFindings_RefuseClamps(t *testing.T) {
	// 5 refuse findings = 5*25 = 125 deducted, clamped to 0. Each sits on its
	// own content item: the same finding at one path is one finding.
	var findings []patterns.FitFinding
	for i := 0; i < 5; i++ {
		findings = append(findings, patterns.FitFinding{
			ValidationError: patterns.ValidationError{
				Path:    fmt.Sprintf("/slides/0/content/%d", i),
				Code:    "text_overflow",
				Message: "overflow",
			},
			Action: "refuse",
		})
	}

	ds := ScoreFromFindings(findings, 1)
	if ds.PerSlide[0].Score != 0 {
		t.Errorf("slide 0 score = %d, want 0", ds.PerSlide[0].Score)
	}
	if ds.OverallScore != 0 {
		t.Errorf("overall = %d, want 0", ds.OverallScore)
	}
}

func TestScoreFromFindings_ZeroSlides(t *testing.T) {
	ds := ScoreFromFindings(nil, 0)
	if ds.OverallScore != 100 {
		t.Errorf("overall = %d, want 100", ds.OverallScore)
	}
	if len(ds.PerSlide) != 0 {
		t.Errorf("per_slide len = %d, want 0", len(ds.PerSlide))
	}
}

// go-slide-creator-7xyy: this label now comes from the one shared mapping in
// internal/diagnostics, which reads "review" as info — every envelope already
// did, and this copy reading it as a warning is what made the same code come
// back at two severities depending on which tool the agent asked. The SCORE is
// unaffected: it weights SeverityWeight[action], not this label.
func TestScoreFinding_Severity(t *testing.T) {
	tests := []struct {
		action  string
		wantSev string
	}{
		{"refuse", "error"},
		{"shrink_or_split", "warning"},
		{"review", "info"},
		{"info", "info"},
		{"unknown", "info"},
	}
	for _, tt := range tests {
		got := actionToSeverity(tt.action)
		if got != tt.wantSev {
			t.Errorf("actionToSeverity(%q) = %q, want %q", tt.action, got, tt.wantSev)
		}
	}
}

// TestDeckScore_ContractShape verifies the JSON field names are stable.
func TestDeckScore_ContractShape(t *testing.T) {
	ds := &DeckScore{
		OverallScore: 85,
		PerSlide: []SlideScore{{
			Index: 0, Score: 85,
			Findings: []ScoreFinding{{
				Code: "text_overflow", Severity: "warning", Message: "overflow",
			}},
		}},
		Summary: DeckSummary{
			TopCodes:           []CodeCount{{Code: "text_overflow", Count: 1}},
			SlideCount:         1,
			ProblemSlidesCount: 1,
		},
		ModeUsed: "deterministic",
	}

	b, err := json.Marshal(ds)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatalf("DeckScore JSON is not an object: %v", err)
	}

	for _, field := range []string{"overall_score", "per_slide", "summary", "mode_used"} {
		if _, ok := raw[field]; !ok {
			t.Errorf("DeckScore JSON missing stable field %q", field)
		}
	}
}

// TestScoreFromFindings_FindingsNeverNullInJSON guards against silently
// returning `"findings": null` for slides with no findings. The score command
// must use empty arrays so consumers can distinguish "no findings found" from
// "field missing / scoring skipped".
func TestScoreFromFindings_FindingsNeverNullInJSON(t *testing.T) {
	ds := ScoreFromFindings(nil, 3)

	b, err := json.Marshal(ds)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var parsed struct {
		PerSlide []struct {
			Findings json.RawMessage `json:"findings"`
		} `json:"per_slide"`
	}
	if err := json.Unmarshal(b, &parsed); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(parsed.PerSlide) != 3 {
		t.Fatalf("per_slide len = %d, want 3", len(parsed.PerSlide))
	}
	for i, ss := range parsed.PerSlide {
		if string(ss.Findings) == "null" {
			t.Errorf("slide %d: findings marshaled as null; want []", i)
		}
		if string(ss.Findings) != "[]" {
			t.Errorf("slide %d: findings = %s, want []", i, string(ss.Findings))
		}
	}
}

// TestScoreFromFindingsForIndices_FindingsNeverNullInJSON mirrors the guard
// above for the per-slide-indices code path.
func TestScoreFromFindingsForIndices_FindingsNeverNullInJSON(t *testing.T) {
	ds := ScoreFromFindingsForIndices(nil, 5, []int{1, 3})

	b, err := json.Marshal(ds)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var parsed struct {
		PerSlide []struct {
			Findings json.RawMessage `json:"findings"`
		} `json:"per_slide"`
	}
	if err := json.Unmarshal(b, &parsed); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(parsed.PerSlide) != 2 {
		t.Fatalf("per_slide len = %d, want 2", len(parsed.PerSlide))
	}
	for i, ss := range parsed.PerSlide {
		if string(ss.Findings) != "[]" {
			t.Errorf("subset slide %d: findings = %s, want []", i, string(ss.Findings))
		}
	}
}

// TestEvaluateQualityGate covers the four-criterion ship-quality gate: score
// floor, P0/P1 caps, takeaway-on-charts, and accent_overload veto. Each case
// flips exactly one criterion so the test fails loudly if the gate logic
// silently changes its severity vocabulary or finding-code matching.
func TestEvaluateQualityGate(t *testing.T) {
	criteria := DefaultQualityGateCriteria()

	tests := []struct {
		name     string
		score    int
		findings []patterns.FitFinding
		passed   bool
		// reasonContains is a substring expected in the first reason on
		// failure; "" allowed when passed=true.
		reasonContains string
	}{
		{
			name:     "clean deck passes",
			score:    90,
			findings: nil,
			passed:   true,
		},
		{
			name:           "score below floor fails",
			score:          79,
			findings:       nil,
			passed:         false,
			reasonContains: "score 79 < min_score 80",
		},
		{
			name:  "p0 finding fails",
			score: 100,
			findings: []patterns.FitFinding{
				{ValidationError: patterns.ValidationError{Path: "/slides/0/content/body", Code: "text_overflow"}, Action: "refuse"},
			},
			passed:         false,
			reasonContains: "P0 (refuse)",
		},
		{
			name:  "p1 finding fails (zero tolerance)",
			score: 100,
			findings: []patterns.FitFinding{
				{ValidationError: patterns.ValidationError{Path: "/slides/0/content/body", Code: "text_overflow"}, Action: "shrink_or_split"},
			},
			passed:         false,
			reasonContains: "P1 (shrink_or_split)",
		},
		{
			name:  "takeaway_missing fails",
			score: 100,
			findings: []patterns.FitFinding{
				{ValidationError: patterns.ValidationError{Path: "/slides/0", Code: patterns.ErrCodeTakeawayMissing}, Action: "review"},
			},
			passed:         false,
			reasonContains: "missing takeaway",
		},
		{
			name:  "accent_overload fails",
			score: 100,
			findings: []patterns.FitFinding{
				{ValidationError: patterns.ValidationError{Path: "/slides/0/shape_grid", Code: patterns.ErrCodeAccentOverload}, Action: "review"},
			},
			passed:         false,
			reasonContains: "accent_overload",
		},
		{
			name:  "review-action findings alone are fine",
			score: 90,
			findings: []patterns.FitFinding{
				{ValidationError: patterns.ValidationError{Path: "/slides/0/content/title", Code: "title_wraps"}, Action: "review"},
			},
			passed: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ds := &DeckScore{OverallScore: tc.score}
			gate := EvaluateQualityGate(ds, tc.findings, criteria)
			if gate == nil {
				t.Fatal("EvaluateQualityGate returned nil")
			}
			if gate.Passed != tc.passed {
				t.Errorf("Passed = %v, want %v (reasons=%v)", gate.Passed, tc.passed, gate.Reasons)
			}
			if !tc.passed {
				if len(gate.Reasons) == 0 {
					t.Fatalf("expected at least one reason on failure")
				}
				found := false
				for _, r := range gate.Reasons {
					if tc.reasonContains != "" && contains(r, tc.reasonContains) {
						found = true
						break
					}
				}
				if tc.reasonContains != "" && !found {
					t.Errorf("no reason contained %q; got %v", tc.reasonContains, gate.Reasons)
				}
			}
			if gate.Criteria.MinScore != criteria.MinScore {
				t.Errorf("Criteria.MinScore = %d, want %d (criteria not echoed)", gate.Criteria.MinScore, criteria.MinScore)
			}
		})
	}
}

func TestQualityGateActionReasonsNameDistinctFindingCodes(t *testing.T) {
	criteria := DefaultQualityGateCriteria()
	findings := []patterns.FitFinding{
		{ValidationError: patterns.ValidationError{Code: "title_wraps"}, Action: "shrink_or_split"},
		{ValidationError: patterns.ValidationError{Code: "body_too_long"}, Action: "shrink_or_split"},
		{ValidationError: patterns.ValidationError{Code: "title_wraps"}, Action: "shrink_or_split"},
		{ValidationError: patterns.ValidationError{Code: "placeholder_overflow"}, Action: "refuse"},
		{ValidationError: patterns.ValidationError{Code: "info_only"}, Action: "info"},
	}
	gate := EvaluateQualityGate(&DeckScore{OverallScore: 100}, findings, criteria)
	if gate.Passed || len(gate.Reasons) != 2 {
		t.Fatalf("gate = %+v, want P0 and P1 reasons", gate)
	}
	if want := "1 P0 (refuse) finding(s) exceeds max_p0_findings 0 (codes: placeholder_overflow)"; gate.Reasons[0] != want {
		t.Errorf("P0 reason = %q, want %q", gate.Reasons[0], want)
	}
	if want := "3 P1 (shrink_or_split) finding(s) exceeds max_p1_findings 0 (codes: body_too_long, title_wraps)"; gate.Reasons[1] != want {
		t.Errorf("P1 reason = %q, want %q", gate.Reasons[1], want)
	}
	withoutCode := EvaluateQualityGate(&DeckScore{OverallScore: 100}, []patterns.FitFinding{{Action: "shrink_or_split"}}, criteria)
	if want := "1 P1 (shrink_or_split) finding(s) exceeds max_p1_findings 0"; len(withoutCode.Reasons) != 1 || withoutCode.Reasons[0] != want {
		t.Errorf("code-free P1 reason = %v, want %q", withoutCode.Reasons, want)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// TestEvaluateQualityGate_NilDeck guards the nil-safe path — score_deck never
// passes nil today, but the function is exported and callable from tests.
func TestEvaluateQualityGate_NilDeck(t *testing.T) {
	gate := EvaluateQualityGate(nil, nil, DefaultQualityGateCriteria())
	if gate == nil {
		t.Fatal("expected non-nil gate even for nil deck score")
	}
	if gate.Passed {
		t.Errorf("nil deck should not pass the gate")
	}
}

// TestQualityGate_ReasonOrderDeterministic ensures the reason list is
// reproducibly ordered (score → P0 → P1 → takeaway → accent_overload) so
// agents can pattern-match on the leading reason and the response_fingerprint
// stays stable across runs of an identical input.
func TestQualityGate_ReasonOrderDeterministic(t *testing.T) {
	findings := []patterns.FitFinding{
		{ValidationError: patterns.ValidationError{Path: "/slides/0/shape_grid", Code: patterns.ErrCodeAccentOverload}, Action: "review"},
		{ValidationError: patterns.ValidationError{Path: "/slides/0", Code: patterns.ErrCodeTakeawayMissing}, Action: "review"},
		{ValidationError: patterns.ValidationError{Path: "/slides/0/content/body", Code: "text_overflow"}, Action: "refuse"},
		{ValidationError: patterns.ValidationError{Path: "/slides/0/content/body", Code: "text_overflow"}, Action: "shrink_or_split"},
	}
	ds := &DeckScore{OverallScore: 50}
	gate := EvaluateQualityGate(ds, findings, DefaultQualityGateCriteria())
	if gate.Passed {
		t.Fatal("expected gate to fail")
	}
	wantOrder := []string{"score ", "P0 (refuse)", "P1 (shrink_or_split)", "missing takeaway", "accent_overload"}
	if len(gate.Reasons) != len(wantOrder) {
		t.Fatalf("reasons len = %d, want %d; got %v", len(gate.Reasons), len(wantOrder), gate.Reasons)
	}
	for i, want := range wantOrder {
		if !contains(gate.Reasons[i], want) {
			t.Errorf("reasons[%d] = %q, want substring %q", i, gate.Reasons[i], want)
		}
	}
}

// TestQualityGateStorylineCriteria pins go-slide-creator-kuurd's gate
// criteria: topic titles trip max_topic_title_pct only as a share (one misread
// title does not block), and the deck-structure findings trip
// require_storyline.
func TestQualityGateStorylineCriteria(t *testing.T) {
	topic := func(slide int) patterns.FitFinding {
		return patterns.FitFinding{ValidationError: patterns.ValidationError{Path: fmt.Sprintf("/slides/%d/content/0", slide), Code: patterns.ErrCodeTitleNotAction}, Action: "review"}
	}
	deck := func(n int) *DeckScore { return &DeckScore{OverallScore: 95, PerSlide: make([]SlideScore, n)} }

	// Default: topic titles are advice and never block, however many there are
	// (go-slide-creator-qoirm: decision 1, infos and advice never block).
	if g := EvaluateQualityGate(deck(8), []patterns.FitFinding{topic(1), topic(2), topic(3), topic(4), topic(5)}, DefaultQualityGateCriteria()); !g.Passed {
		t.Errorf("topic titles blocked the default gate: %v", g.Reasons)
	}
	opt := DefaultQualityGateCriteria()
	opt.MaxTopicTitlePct = 25
	if g := EvaluateQualityGate(deck(8), []patterns.FitFinding{topic(1)}, opt); !g.Passed {
		t.Errorf("one topic title of eight failed the gate: %v", g.Reasons)
	}
	if g := EvaluateQualityGate(deck(8), []patterns.FitFinding{topic(1), topic(2)}, opt); !g.Passed {
		t.Errorf("two topic titles of eight (25%%) failed the gate: %v", g.Reasons)
	}
	g := EvaluateQualityGate(deck(8), []patterns.FitFinding{topic(1), topic(2), topic(3)}, opt)
	if g.Passed || !contains(strings.Join(g.Reasons, "; "), "max_topic_title_pct") {
		t.Errorf("three topic titles of eight passed: %v", g.Reasons)
	}

	storyline := []patterns.FitFinding{
		{ValidationError: patterns.ValidationError{Path: "/slides/1", Code: patterns.ErrCodeNoExecutiveSummary}, Action: "review"},
		{ValidationError: patterns.ValidationError{Path: "/slides/7/content/0", Code: patterns.ErrCodeClosingWithoutNextSteps}, Action: "review"},
	}
	g = EvaluateQualityGate(deck(8), storyline, DefaultQualityGateCriteria())
	if g.Passed || !contains(strings.Join(g.Reasons, "; "), "require_storyline: CLOSING_WITHOUT_NEXT_STEPS, NO_EXECUTIVE_SUMMARY") {
		t.Errorf("storyline gaps passed: %v", g.Reasons)
	}
	relaxed := DefaultQualityGateCriteria()
	relaxed.RequireStoryline = false
	if g := EvaluateQualityGate(deck(8), storyline, relaxed); !g.Passed {
		t.Errorf("require_storyline=false still failed: %v", g.Reasons)
	}

	// Unsourced data costs points but is not a gate criterion.
	unsourced := []patterns.FitFinding{{ValidationError: patterns.ValidationError{Path: "/slides/2/source", Code: patterns.ErrCodeDataWithoutSource}, Action: "review"}}
	ds := ScoreFromFindings(unsourced, 8)
	if ds.PerSlide[2].Score != 95 {
		t.Errorf("DATA_WITHOUT_SOURCE slide score = %d, want 95", ds.PerSlide[2].Score)
	}
	if g := EvaluateQualityGate(ds, unsourced, DefaultQualityGateCriteria()); !g.Passed {
		t.Errorf("an unsourced data slide failed the gate: %v", g.Reasons)
	}
}

// A score under the floor names the findings that cost the points, with their
// slide and code, so an agent can act on the deduction (go-slide-creator-1mvzr).
func TestScoreGateReasonNamesTheDeduction(t *testing.T) {
	findings := []patterns.FitFinding{
		{ValidationError: patterns.ValidationError{Path: "/slides/3/shape_grid", Code: "pattern_overcrowded"}, Action: "review"},
		{ValidationError: patterns.ValidationError{Path: "/slides/3/shape_grid", Code: patterns.ErrCodeTitleNotAction}, Action: "review"},
	}
	ds := ScoreFromFindings(findings, 4)
	ds.OverallScore = 77
	gate := EvaluateQualityGate(ds, findings, DefaultQualityGateCriteria())
	if len(gate.Reasons) == 0 || !strings.HasPrefix(gate.Reasons[0], "score 77 < min_score 80") {
		t.Fatalf("reasons = %v, want the score reason first", gate.Reasons)
	}
	for _, want := range []string{"slide 4 (index 3)", "pattern_overcrowded -"} {
		if !strings.Contains(gate.Reasons[0], want) {
			t.Errorf("reason %q does not name %q", gate.Reasons[0], want)
		}
	}
	if got := ds.PerSlide[3].Findings[0].Points; got <= 0 {
		t.Errorf("per_slide finding points = %d, want the weight it cost", got)
	}
}
