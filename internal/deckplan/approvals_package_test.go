package deckplan

import (
	"strings"
	"testing"
)

func askGuidance(p *DeckSpecPlan) string {
	for _, s := range p.Slots {
		if s.Slot == "ask" {
			return s.Guidance
		}
	}
	return ""
}

// A brief that asks for a package of approvals drafts a decision slot whose
// guidance says no option is recommended over another; a brief that weighs
// alternatives keeps the recommended-option guidance (go-slide-creator-uc919).
func TestApprovalsPackageGuidance(t *testing.T) {
	pkg := BuildDeckSpecPlan(Params{
		Brief:       "Board paper on the ERM uplift. The board is asked to approve all three resolutions: the FY27 budget (EUR 2.1M), the steering committee chaired by the CRO, and delegated release authority for the CFO.",
		SlideBudget: 10,
	})
	if g := askGuidance(pkg); !strings.Contains(g, "none recommended over another") {
		t.Errorf("approvals package guidance = %q, want the no-winner wording", g)
	}

	choice := BuildDeckSpecPlan(Params{
		Brief:       "SMB retention. Three options: hold coverage, fund a success pod, or outsource support, evaluated against cost and retention. Recommend funding the pod; approve EUR 0.8m.",
		SlideBudget: 10,
	})
	if g := askGuidance(choice); g != "" && strings.Contains(g, "none recommended over another") {
		t.Errorf("a choice among options got the package guidance: %q", g)
	}
}
