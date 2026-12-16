package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/semantic"
)

// denseSummarySpec is an executive summary of five long points: at the
// projected floor its rows do not fit one midnight-blue slide.
func denseSummarySpec() *semantic.DeckSpec {
	points := []any{}
	for _, p := range [][2]string{
		{"Pricing lifted the margin by four points across the installed base of enterprise accounts", "Annual list price rose 6 percent in March, and discounting fell in every region except the Nordics, where two large renewals were closed below the floor price to protect the multi-year relationship."},
		{"Renewals held at 94 percent in every region despite the March price increase", "Gross retention was 94 percent against 93 percent last year, and the cohort that paid the new price renewed at 93 percent, so the increase did not cost volume in any segment we track."},
		{"Services now carry a third of group revenue and are growing faster than licences", "Services revenue grew 44 percent to 118 million euros, driven by managed operations contracts that bundle monitoring, patching and quarterly business reviews for the largest accounts."},
		{"The cost base held flat because hiring was paused in the second quarter", "Headcount ended the year 2 percent below plan and contractor spend fell 18 percent, which funded the pricing and services investments without raising the operating expense ratio."},
		{"Cash conversion improved to 88 percent after the billing cycle moved to annual in advance", "Free cash flow was 142 million euros, up from 97 million, and receivables over 90 days fell to 4 percent of the book, the lowest level since the platform migration finished."},
	} {
		points = append(points, map[string]any{"lead": p[0], "support": p[1]})
	}
	return &semantic.DeckSpec{
		Meta: semantic.DeckMeta{Title: "Dense", Template: "midnight-blue"},
		Slides: []semantic.SlideSpec{{Kind: semantic.KindExecutiveSummary, Body: map[string]any{
			"title":       "Group revenue grew 31 percent while the cost base held flat across every region",
			"points":      points,
			"bottom_line": "Hold the cost base and reinvest the margin gain in services capacity next year.",
		}}},
	}
}

func compileDense(t *testing.T, mode string) *PresentationInput {
	t.Helper()
	spec := denseSummarySpec()
	spec.Meta.ViewingMode = mode
	input, _, err := semantic.Compile(spec, semantic.CompileOptions{Strict: semantic.StrictnessWarn})
	if err != nil {
		t.Fatal(err)
	}
	return input
}

// go-slide-creator-eclv2: a dense executive summary that no split can divide
// (five points) is drawn as two columns on ONE slide on a projected deck, both
// columns at or above the readable floor, instead of being refused.
func TestDenseSummaryDrawsTwoColumnsBeforeSpilling(t *testing.T) {
	input := compileDense(t, "")
	res, cleanup, err := RunPresentation(context.Background(), input, RenderOptions{
		OutputDir: t.TempDir(), TemplatesDir: "../../templates", StrictFit: "warn", OutputValidation: "strict",
	})
	if cleanup != nil {
		defer cleanup()
	}
	if err != nil {
		t.Fatalf("a dense summary must draw in two columns, not refuse: %v", err)
	}
	if res.GenResult.SlideCount != 1 {
		t.Fatalf("slides = %d, want the summary on one slide", res.GenResult.SlideCount)
	}
	text := slideXMLText(t, res.OutputPath)
	for _, want := range []string{"Pricing lifted the margin", "Cash conversion improved", "Hold the cost base"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q was lost", want)
		}
	}
	if !strings.Contains(strings.Join(res.GridDiagWarnings, "\n"), "two columns") {
		t.Errorf("the render does not say it drew two columns: %v", res.GridDiagWarnings)
	}
}

// A read-mode deck keeps its slide as it is (its floors are lower, and it never
// spills here), and a slide of another kind is never redrawn.
func TestTwoColumnIsForProjectedSummariesOnly(t *testing.T) {
	loss := &patterns.ValidationError{Code: patterns.ErrCodeTextBelowReadableMin}
	read := compileDense(t, "read")
	if twoColumnBeforeSpill(read, 0, loss, nil) {
		t.Error("a read-mode deck was redrawn")
	}
	other := compileDense(t, "")
	other.Slides[0].SemanticKind = "process"
	if twoColumnBeforeSpill(other, 0, loss, nil) {
		t.Error("a slide of another kind was redrawn")
	}
	notText := &patterns.ValidationError{Code: patterns.ErrCodeTableRowsTruncated}
	if twoColumnBeforeSpill(compileDense(t, ""), 0, notText, nil) {
		t.Error("a refusal that is not about text was answered with two columns")
	}
}

// Two columns that do not hold go back to the slide as authored, once: the
// next refusal is the one the slide always had, and is answered as today.
func TestTwoColumnsThatDoNotHoldAreRestored(t *testing.T) {
	input := compileDense(t, "")
	loss := &patterns.ValidationError{Code: patterns.ErrCodeTextBelowReadableMin}
	if !twoColumnBeforeSpill(input, 0, loss, nil) {
		t.Fatal("the dense summary was not redrawn")
	}
	if input.Slides[0].Pattern != nil || input.Slides[0].TwoColumnFrom == nil {
		t.Fatalf("not a two-column slide: pattern %v", input.Slides[0].Pattern)
	}
	if !twoColumnBeforeSpill(input, 0, loss, nil) {
		t.Fatal("the failed columns were not restored")
	}
	s := input.Slides[0]
	if s.Pattern == nil || s.Pattern.Name != "exec-summary" || s.TwoColumnFrom != nil || !s.TwoColumnTried {
		t.Fatalf("restored slide = %+v", s)
	}
	raw, _ := json.Marshal(s.Pattern.Values)
	if !strings.Contains(string(raw), "Cash conversion improved") {
		t.Error("the restored pattern lost a point")
	}
	if twoColumnBeforeSpill(input, 0, loss, nil) {
		t.Error("a slide that went back was tried twice")
	}
}
