package main

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

func TestMixedDraftKeepsUnknownCollectionContent(t *testing.T) {
	const draft = `{
		"meta":{"title":"Pilot expansion","template":"studio-rail"},
		"slides":[
			{"kind":"title","title":"Pilot expansion","subtitle":"Board decision deck"},
			{"kind":"kpi_snapshot","title":"The pilot cut cycle time by three days",
			"items":[{"label":"Before","value":"10 days"},{"label":"During pilot","value":"7 days"},{"label":"Reduction","value":"30%"}],
			"source":"Operations pilot log"},
			{"kind":"chart_insight","title":"Weekly completed cases rose through the pilot","chart_output":"native",
			"chart":{"type":"bar","categories":["W1","W2","W3","W4"],"series":[{"name":"Completed cases","data":[42,48,51,63]}]},
			"source":"Operations pilot log"},
			{"kind":"decision","title":"Jordan Lee will lead the two-site expansion","decision":"Approve expansion to two sites",
			"actions":[{"owner":"Jordan Lee","action":"Run next pilot","due":"15 March"}]}
		]}`
	mc := newTestMC(t, withDeckHandles())
	got := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": draft}))
	missing := map[string]bool{"/slides/1/items": true, "/slides/2/chart/categories": true, "/slides/2/chart/series": true}
	for _, f := range got.Findings {
		if f.Path == nil || !missing[*f.Path] || f.Code != "INPUT.SEMANTIC_UNKNOWN_FIELD" {
			continue
		}
		delete(missing, *f.Path)
		if f.PatchVerified || (f.NextToolCall != nil && f.NextToolCall.ArgsTemplate["patch"] != nil) {
			t.Errorf("finding for %s should leave its populated collection for review: %+v", *f.Path, f.NextToolCall)
		}
	}
	if len(missing) != 0 {
		t.Errorf("missing unknown-field diagnostics for %v", missing)
	}
}

func TestUnknownFieldCollectionPatchChoices(t *testing.T) {
	const doc = `{"slides":[{"list":[1],"object":{"text":"authored"},"empty_list":[],"empty_object":{},"scalar":"x","taken":"existing"}]}`
	for _, tc := range []struct {
		name, field, suggestedKey, wantOp string
	}{
		{name: "keep nonempty list", field: "list"},
		{name: "keep nonempty object if destination exists", field: "object", suggestedKey: "taken"},
		{name: "move nonempty object to available key", field: "object", suggestedKey: "available", wantOp: "move"},
		{name: "remove empty list", field: "empty_list", wantOp: "remove"},
		{name: "remove empty object", field: "empty_object", wantOp: "remove"},
		{name: "remove scalar", field: "scalar", wantOp: "remove"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := "slides[0]." + tc.field
			params := map[string]any{"did_you_mean": tc.suggestedKey}
			ops := semanticPatchOps([]byte(doc), path, diagnostics.CodeSemanticUnknownField, params)
			if tc.wantOp == "" {
				if len(ops) != 0 {
					t.Fatalf("expected manual repair, got %v", ops)
				}
				return
			}
			if len(ops) != 1 {
				t.Fatalf("expected one %s operation, got %v", tc.wantOp, ops)
			}
			op, _ := ops[0].(map[string]any)
			if op["op"] != tc.wantOp {
				t.Errorf("expected %s operation, got %v", tc.wantOp, op)
			}
		})
	}
}
