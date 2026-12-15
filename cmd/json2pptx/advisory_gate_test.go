package main

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/pipeline"
	"github.com/sebahrens/json2pptx/internal/visualqa/deterministic"
)

// The 0-100 gate is advice (go-slide-creator-kkjeo): QUALITY_GATE is a warning
// that keeps its score and never blocks.
func TestQualityGateIsAWarningNotABlock(t *testing.T) {
	gate := &deterministic.QualityGate{Passed: false, Reasons: []string{"score 55 < min_score 70"}}
	got := qualityGateDiagnostics(gate, nil)
	if len(got) != 1 {
		t.Fatalf("want one QUALITY_GATE diagnostic, got %+v", got)
	}
	d := got[0]
	if d.Severity != string(diagnostics.SeverityWarning) {
		t.Errorf("QUALITY_GATE severity = %q, want warning", d.Severity)
	}
	if diagnosticBlocks(d) || hasBlockingDiagnostic(got) {
		t.Errorf("QUALITY_GATE blocks: %+v", d)
	}
}

func TestPublicationStatusIgnoresAnAggregateGateFailure(t *testing.T) {
	const hash = "current"
	q := &QualityScore{
		QualityGate: failedGate("score 55 < min_score 70"),
		Evidence: &pipeline.QualityEvidence{
			ArtifactSHA256: hash, SchemaValid: true, Generated: true,
			FitChecked: true, StructuralValid: true, TotalSlides: 1,
		},
	}
	q.Evidence.Finalize()
	status := semanticPublicationStatus(nil, q, hash)
	if !status.DeterministicReady || len(status.DeterministicBlockingReasons) != 0 {
		t.Errorf("an aggregate gate failure withheld deterministic_ready: %+v", status)
	}
	// A real refusal still blocks, gate or no gate.
	refuse := []semanticDiagnostic{{Code: "text_overflow", Severity: "error", Action: "refuse"}}
	if s := semanticPublicationStatus(refuse, q, hash); s.DeterministicReady {
		t.Errorf("a refusal no longer blocks: %+v", s)
	}
}

// A raw render with no findings is ready whatever its 0-100 score says.
func TestRawCompletionGateAggregatesAreAdvisory(t *testing.T) {
	status := rawCompletionStatus(nil, 3, nil, "warn", "hash", true)
	if !status.DeterministicReady {
		t.Errorf("clean raw completion not ready: %+v", status)
	}
}
