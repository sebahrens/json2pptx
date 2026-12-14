package main

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/semantic"
)

// go-slide-creator-gpsyz: a finding the author holds no lever for is neither
// listed nor charged.
func TestNoLeverFindingsAreNotCharged(t *testing.T) {
	ir := &semantic.DeckIR{Slides: []semantic.SlideIR{{Kind: semantic.KindProcess}}}
	flat := patterns.FitFinding{ValidationError: patterns.ValidationError{Path: "/slides/0", Code: patterns.ErrCodeTypeHierarchyFlat}}
	other := patterns.FitFinding{ValidationError: patterns.ValidationError{Path: "/slides/0", Code: patterns.ErrCodeBodyTooLong}}
	got := withoutNoLeverFindings(ir, []patterns.FitFinding{flat, other})
	if len(got) != 1 || got[0].Code != patterns.ErrCodeBodyTooLong {
		t.Fatalf("got %v", got)
	}
}

// An approving review overrules judgement-call blockers only.
func TestApprovedReviewClearsOnlyJudgementBlockers(t *testing.T) {
	reasons := []string{
		"TYPE_HIERARCHY_FLAT at /slides/2",
		"VERTICAL_IMBALANCE at /slides/3",
		"QUALITY_GATE: score 63 < min_score 80 (lost on: slide 3 (index 2) TYPE_HIERARCHY_FLAT -5: x; deck TITLE_ORPHAN -5)",
		"QUALITY_GATE: 2 P0 (refuse) finding(s) exceeds max_p0_findings 0",
		"QUALITY_GATE: score 50 < min_score 80 (lost on: slide 1 (index 0) BODY_TOO_LONG -20: y)",
		"CONTENT_DROPPED at /slides/1",
		exemplarContentReason,
	}
	got := hardGateReasons(reasons)
	want := []string{reasons[3], reasons[4], reasons[5], reasons[6]}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("got[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}
