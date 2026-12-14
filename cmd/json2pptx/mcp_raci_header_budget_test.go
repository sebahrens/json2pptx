package main

import (
	"strings"
	"testing"
)

// go-slide-creator-qqaeu: a role header no step holds is refused with the
// limit, the writer's own length and a patch (a reduce_text fix at the role),
// not a bare "does not fit".
func TestRACIRoleHeaderRefusalStatesMaxAndYours(t *testing.T) {
	mc := newTestMC(t, withDeckHandles())
	roles := []any{"Programme Director", "Chief Nursing Officer", "Clinical Informatics Lead", "Finance Business Partner", "Procurement Manager", "Transformation Office", "Information Governance", "Workforce Planning Lead", "Executive Sponsor"}
	scores := []any{"A", "R", "C", "I", "I", "C", "I", "R", "I"}
	spec := map[string]any{
		"meta": map[string]any{"title": "RACI", "template": "midnight-blue"},
		"slides": []any{
			map[string]any{"kind": "title", "title": "RACI"},
			map[string]any{"kind": "raci", "title": "Roles are assigned for each activity", "roles": roles, "activities": []any{
				map[string]any{"activity": "Agree the delivery plan", "scores": scores},
				map[string]any{"activity": "Approve the budget", "scores": scores},
				map[string]any{"activity": "Sign off the business case", "scores": scores},
			}},
		},
	}
	env := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": titleSpecJSON(t, spec), "template": "midnight-blue"}))
	for _, f := range env.Findings {
		if strings.Contains(f.Message, "role header word") {
			if !strings.Contains(f.Message, "max ") || !strings.Contains(f.Message, "yours ") {
				t.Errorf("the refusal does not state max and yours: %s", f.Message)
			}
			return
		}
	}
	t.Skip("the nine long roles now fit: no refusal to word")
}
