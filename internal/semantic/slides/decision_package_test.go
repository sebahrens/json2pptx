package slides

import (
	"encoding/json"
	"strings"
	"testing"
)

// A package of approvals is drawn with equal status; a real choice among
// alternatives keeps its recommended option (go-slide-creator-uc919).
func TestDecisionPackageHasNoWinner(t *testing.T) {
	approvals := []any{
		map[string]any{"label": "Approve the FY27 remediation budget", "detail": "EUR 2.1M over eighteen months, released in three tranches against milestones.", "recommended": true},
		map[string]any{"label": "Appoint the steering committee", "detail": "Chaired by the CRO, meeting monthly, reporting quarterly to the board risk committee."},
		map[string]any{"label": "Delegate authority to the CFO", "detail": "To release tranches two and three once assurance has signed off the milestones."},
	}
	cases := []struct {
		name    string
		body    map[string]any
		title   string
		pkg     bool
		badge   bool
		bandHas string
	}{
		{"three resolutions asked together", map[string]any{"options": approvals, "recommendation": "The board is asked to approve all three resolutions together."}, "Three resolutions are requested today", true, false, "all three resolutions"},
		{"approval verbs alone", map[string]any{"options": []any{
			map[string]any{"label": "Approve the budget", "detail": "EUR 2.1M over eighteen months, released in three tranches against milestones."},
			map[string]any{"label": "Appoint the committee", "detail": "Chaired by the CRO, meeting monthly, reporting quarterly to the board committee."},
			map[string]any{"label": "Delegate release authority", "detail": "To the CFO, once assurance has signed off the milestones for each tranche."},
		}}, "Governance needs three decisions", true, false, ""},
		{"alternatives keep the winner", map[string]any{"recommendation": "Fund the pod.", "options": []any{
			map[string]any{"label": "Hold current coverage", "detail": "No new cost, and SMB churn keeps climbing through the year."},
			map[string]any{"label": "Fund an SMB success pod", "detail": "Four people from Q3; protects net retention in the segment.", "recommended": true},
			map[string]any{"label": "Outsource SMB support", "detail": "Cheapest per seat, but the escalation path gets longer."},
		}}, "Which option closes the SMB retention gap?", false, true, "Fund the pod"},
		{"approve-verb alternatives with a marked winner stay alternatives", map[string]any{"options": []any{
			map[string]any{"label": "Approve option A", "detail": "Build in-house over two years with a team of twelve engineers and a vendor."},
			map[string]any{"label": "Approve option B", "detail": "Buy the platform and integrate it over nine months with a smaller internal team.", "recommended": true},
			map[string]any{"label": "Approve option C", "detail": "Partner with a provider who runs it for us under a managed service contract."},
		}}, "Choose how to build the platform", false, true, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := DecisionIsPackage(c.body, c.title); got != c.pkg {
				t.Fatalf("DecisionIsPackage = %v, want %v", got, c.pkg)
			}
			slide, _, err := CompileDecision(Input{Title: c.title, Body: c.body})
			if err != nil {
				t.Fatal(err)
			}
			if slide.Pattern == nil {
				t.Fatalf("no pattern compiled")
			}
			raw := string(slide.Pattern.Values)
			if badge := strings.Contains(raw, `"recommended":true`); badge != c.badge {
				t.Errorf("winner mark = %v, want %v in %s", badge, c.badge, raw)
			}
			var band string
			if slide.Pattern.Callout != nil {
				band = slide.Pattern.Callout.Text
			}
			if c.bandHas != "" && !strings.Contains(band, c.bandHas) {
				t.Errorf("band %q does not carry %q", band, c.bandHas)
			}
			if strings.HasPrefix(band, "Recommended:") && c.pkg {
				t.Errorf("a package's band names a winner: %q", band)
			}
			_ = json.Valid(slide.Pattern.Values)
		})
	}
}
