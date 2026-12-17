package main

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

func TestDecisionApprovalGuidesToNextSteps(t *testing.T) {
	mc := newTestMC(t, withDeckHandles())
	const approval = "Approve expansion to two sites"
	const title = "Jordan Lee will lead the two-site expansion"
	actions := []any{map[string]any{"action": "Run next pilot", "owner": "Jordan Lee", "due": "15 March"}}
	spec := twoSlideDeck(map[string]any{
		"kind": "decision", "title": title, "decision": approval, "actions": actions,
	})
	state := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{
		"spec": spec, "template": "studio-rail", "strict": "warn",
	}))
	found := false
	for _, f := range state.Findings {
		if strings.Contains(f.Message, "did you mean") || strings.Contains(f.Message, "has one option") {
			t.Errorf("misleading approval guidance: %s", f.Message)
		}
		if f.Path == nil || (!strings.HasPrefix(*f.Path, "/slides/1/actions") && *f.Path != "/slides/1/decision") {
			continue
		}
		if f.PatchVerified || (f.NextToolCall != nil && f.NextToolCall.ArgsTemplate["patch"] != nil) {
			t.Errorf("approval finding proposes a patch: %+v", f.NextToolCall)
		}
		if strings.Contains(f.Message, "next_steps") {
			found = true
			if f.Blocking == nil || !*f.Blocking {
				t.Error("expected a blocking diagnostic for discarded approval and actions")
			}
			wantAll(t, "approval routing", f.Message, "decisions array", "action text", "owners", "due dates")
		}
	}
	if !found {
		t.Fatalf("missing next_steps guidance: %+v", state.Findings)
	}

	corrected := twoSlideDeck(map[string]any{
		"kind": "next_steps", "title": title, "decisions": []any{approval}, "actions": actions,
	})
	render := renderDeckSpecCall(t, mc, map[string]any{"spec": corrected, "template": "studio-rail"})
	if !render.Success || render.SlideCount != 2 {
		t.Fatalf("expected a two-slide render: success=%v slides=%d error=%s", render.Success, render.SlideCount, render.Error)
	}
	xml := testutil.ReadZipEntryString(t, render.PptxPath, "ppt/slides/slide2.xml")
	wantAll(t, "approval and assignment in slide XML", xml, approval, "Run next pilot", "Jordan Lee · 15 March")
}

func TestDecisionApprovalRoutingLeavesChoicesIntact(t *testing.T) {
	mc := newTestMC(t)
	spec := twoSlideDeck(map[string]any{
		"kind": "decision", "title": "Choose the scope of the pilot",
		"recommendation": "Expand to two sites",
		"options": []any{
			map[string]any{"label": "Expand to two sites", "detail": "Test the process in a second setting before rollout."},
			map[string]any{"label": "Keep the current pilot", "detail": "Collect another month of evidence from the first site."},
		},
	})
	state := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{
		"spec": spec, "template": "studio-rail", "strict": "warn",
	}))
	for _, f := range state.Findings {
		if strings.Contains(f.Message, "Use kind \"next_steps\"") ||
			(strings.HasSuffix(f.Code, "SEMANTIC_PATTERN_DEGRADED") && f.Path != nil && *f.Path == "/slides/1/options") {
			t.Errorf("unexpected routing for two genuine options: %+v", f)
		}
	}
}
