package api

import (
	"encoding/json"
	"strings"
	"testing"
)

func summaryOf(t *testing.T, payload map[string]any) map[string]any {
	t.Helper()
	text, err := compactMCPTextSummary(payload)
	if err != nil {
		t.Fatal(err)
	}
	if len(text) > maxMCPTextSummaryBytes {
		t.Fatalf("synopsis has %d bytes", len(text))
	}
	var out map[string]any
	if err := json.Unmarshal(text, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// A warning or error keeps its whole message in the text block (the half after
// a cut is the remedy); an info is cut at a sentence boundary, never mid-phrase.
func TestTextSummaryNeverCutsActionableMessageMidInstance(t *testing.T) {
	warning := "a 7-slide deck uses only 2 non-structural visual families; use at least 3 compatible families so evidence, analysis, and structure do not all read the same: replace one list with a table or a diagram."
	info := "layout drawn from base layout 15 with a long explanation. " + strings.Repeat("The visual identity may differ from the template brand and nothing here asks for an edit ", 3)
	got := summaryOf(t, map[string]any{
		"ok": true,
		"diagnostics": []map[string]any{
			{"code": "INFO_A", "severity": "info", "message": info},
			{"code": "WARN_A", "severity": "warning", "message": warning},
		},
	})
	findings, _ := got["diagnostics"].([]any)
	if len(findings) != 2 {
		t.Fatalf("findings = %v", got["diagnostics"])
	}
	first := findings[0].(map[string]any)
	if first["code"] != "WARN_A" || first["message"] != warning {
		t.Errorf("the warning must come first and whole, got %v", first)
	}
	second := findings[1].(map[string]any)["message"].(string)
	if strings.Contains(second, "…") || !strings.HasSuffix(second, ".") || len(second) > summaryInfoBytes+1 {
		t.Errorf("info not cut at a sentence boundary: %q", second)
	}
}

func TestTextSummaryCarriesDiagnosticsSummaryScoreAndWholeGateReason(t *testing.T) {
	reason := "score 77 < min_score 80 (lost on: slide 3 (index 2) CONTENT_OVER_CHROME -25: cap the pattern at max_height_pct 88 so it ends above the artwork)"
	got := summaryOf(t, map[string]any{
		"ok":                  true,
		"diagnostics_summary": map[string]any{"actionable": 3, "informational": 41},
		"blocking_reasons":    []string{reason},
		"quality_summary": map[string]any{
			"score":        77,
			"quality_gate": map[string]any{"passed": false, "reasons": []string{reason}},
		},
	})
	if ds, _ := got["diagnostics_summary"].(map[string]any); ds["actionable"] != float64(3) || ds["informational"] != float64(41) {
		t.Errorf("diagnostics_summary = %v", got["diagnostics_summary"])
	}
	if got["score"] != float64(77) || got["gate_passed"] != false {
		t.Errorf("score/gate = %v %v", got["score"], got["gate_passed"])
	}
	for _, key := range []string{"blocking_reasons", "gate_reasons"} {
		reasons, _ := got[key].([]any)
		if len(reasons) != 1 || reasons[0] != reason {
			t.Errorf("%s cut or missing: %v", key, got[key])
		}
	}
}

func TestTextSummaryNamesCostliestScoreFindings(t *testing.T) {
	got := summaryOf(t, map[string]any{
		"overall_score": 60,
		"per_slide": []map[string]any{
			{"index": 0, "findings": []map[string]any{{"code": "A", "points": 5}}},
			{"index": 3, "findings": []map[string]any{{"code": "B", "points": 25}, {"code": "C", "points": 15}}},
		},
	})
	costly, _ := got["costliest"].([]any)
	if len(costly) != 3 || costly[0].(map[string]any)["code"] != "B" || costly[0].(map[string]any)["slide"] != float64(4) {
		t.Errorf("costliest = %v", got["costliest"])
	}
}
