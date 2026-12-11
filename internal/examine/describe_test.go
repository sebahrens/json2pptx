package examine

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

// The onboard-template workflow tells agents to describe_finding every code
// examine_template reports, TPL.LAYOUT.MISSING_ROLE above all. Every code the
// coverage pass can emit must resolve, bare, legacy and namespaced.
func TestEmittedCodesAreDescribable(t *testing.T) {
	_, diags := buildCanonicalCoverage(nil)
	if len(diags) == 0 {
		t.Fatal("an empty template must report missing canonical families")
	}
	for _, d := range diags {
		for _, code := range []string{d.Code, "TPL." + d.Code} {
			meta, ok := diagnostics.Describe(code)
			if !ok {
				t.Errorf("describe_finding cannot resolve %q emitted by examine_template", code)
				continue
			}
			if len(meta.RemediationSteps) == 0 {
				t.Errorf("%q has no remediation steps", code)
			}
		}
	}
	if _, ok := diagnostics.Describe("TPL.LAYOUT.MISSING_ROLE"); !ok {
		t.Error("TPL.LAYOUT.MISSING_ROLE must be describable")
	}
}
