package main

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

func TestNextStepsRepairPreservesRenderedActions(t *testing.T) {
	for _, field := range []string{"description", "text"} {
		t.Run(field, func(t *testing.T) {
			mc := newTestMC(t, withDeckHandles())
			spec := twoSlideDeck(map[string]any{
				"kind": "next_steps", "title": "Council approval required",
				"steps": []any{
					map[string]any{"label": "Approve", field: "Approve the handover policy"},
					map[string]any{"label": "Publish", field: "Service lead publishes the rota after approval"},
					map[string]any{"step": "Review feedback", "who": "Council clerk", "due": "Friday"},
					map[string]any{"text": "Record the decision"},
				},
			})
			state := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": spec, "template": "harbor-artwork"}))
			if field == "description" {
				var args map[string]any
				for _, f := range state.Findings {
					if f.Path != nil && strings.HasSuffix(*f.Path, "/description") && f.NextToolCall != nil && f.NextToolCall.Tool == "validate_deck_spec" {
						args = f.NextToolCall.ArgsTemplate
						break
					}
				}
				if args == nil {
					t.Fatalf("missing repair for description: %+v", state.Findings)
				}
				state = deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, args))
			}
			render := renderDeckSpecCall(t, mc, map[string]any{"deck_id": state.DeckID})
			if !render.Success || render.SlideCount != 2 {
				t.Fatalf("expected a two-slide render: success=%v slides=%d error=%s", render.Success, render.SlideCount, render.Error)
			}
			xml := testutil.ReadZipEntryString(t, render.PptxPath, "ppt/slides/slide2.xml")
			wantAll(t, "rendered action text", xml, ">Approve the handover policy<",
				"Publish — Service lead publishes the rota after approval", "Review feedback", "Council clerk", "Friday", "Record the decision")
		})
	}
}
