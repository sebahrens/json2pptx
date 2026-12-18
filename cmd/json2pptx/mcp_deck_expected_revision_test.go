package main

import (
	"context"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

func TestDeckSpecExpectedRevisionRejectsShiftedIndex(t *testing.T) {
	mc := newTestMC(t, withDeckHandles())
	validate := func(args map[string]any) deckSpecEnvelopeResponse {
		t.Helper()
		return deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, args))
	}
	first := validate(map[string]any{"spec": `{"meta":{"title":"Review"},"slides":[{"kind":"title","title":"Review"},{"id":"closing","kind":"closing","title":"Approve the plan"}]}`})
	insert := []any{map[string]any{"op": "add", "path": "/slides/1", "value": map[string]any{"kind": "section", "title": "Background"}}}
	second := validate(map[string]any{"deck_id": first.DeckID, "expected_revision": first.Revision, "patch": insert})
	if !second.Stored || second.Revision != first.Revision+1 {
		t.Fatalf("insert did not advance the revision: %+v", second)
	}
	edit := []any{map[string]any{"op": "replace", "path": "/slides/1/title", "value": "Stale change"}}
	stale := map[string]any{"deck_id": first.DeckID, "expected_revision": first.Revision, "patch": edit}
	for _, tool := range []string{"validate", "render", "explain"} {
		handler := mc.handleValidateDeckSpec
		switch tool {
		case "render":
			handler = mc.handleRenderDeckSpec
		case "explain":
			handler = mc.handleExplainDeckSpec
		}
		res, err := handler(context.Background(), makeRequest(stale))
		if err != nil || !res.IsError {
			t.Fatalf("%s accepted a stale edit: %+v, %v", tool, res, err)
		}
		var env diagnostics.FindingEnvelope
		structuredInto(t, res.StructuredContent, &env)
		f := env.Findings[0]
		if !strings.HasSuffix(f.Code, "STALE_REVISION") || findingPath(f) != "expected_revision" {
			t.Fatalf("%s finding = %+v", tool, f)
		}
		if current, _ := numericValue(f.Evidence["current_revision"]); current != float64(second.Revision) {
			t.Fatalf("%s did not report current revision %d: %+v", tool, second.Revision, f)
		}
		next := f.NextToolCall
		if next == nil || next.Tool != "validate_deck_spec" || next.ArgsTemplate["deck_id"] != first.DeckID {
			t.Fatalf("%s offered no bound read: %+v", tool, next)
		}
		got := validate(next.ArgsTemplate)
		if got.Revision != second.Revision || strings.Contains(string(got.Spec), "Stale change") || !strings.Contains(string(got.Spec), "Background") {
			t.Fatalf("%s changed the stored spec: %+v", tool, got)
		}
	}
	// Rebasing against the read revision and stable id applies to the closer
	// even though the insert shifted its numeric index.
	edit[0].(map[string]any)["path"] = "/slides/closing/title"
	stale["expected_revision"] = second.Revision
	third := validate(stale)
	if third.Revision != second.Revision+1 {
		t.Fatalf("rebased edit did not advance: %+v", third)
	}
	live, _ := mc.deckHandles.Load(first.DeckID)
	if !strings.Contains(string(live.Spec), `"id":"closing","kind":"closing","title":"Stale change"`) {
		t.Errorf("rebased edit did not target the closer: %s", live.Spec)
	}
}

func TestDeckSpecExpectedRevisionRejectsRestoredBytes(t *testing.T) {
	store := newDeckHandleStore()
	first := newDeckHandleFor([]byte(handleTestSpec), "", "")
	id := store.Save(first)
	changed := newDeckHandleFor([]byte(strings.Replace(handleTestSpec, "Where we stand", "Costs", 1)), "", "")
	if !store.Update(id, first, changed) {
		t.Fatal("could not edit the fixture")
	}
	if !store.Update(id, changed, newDeckHandleFor(first.Spec, "", "")) {
		t.Fatal("could not restore the fixture")
	}
	if store.Update(id, first, changed) {
		t.Fatal("commit accepted an obsolete revision with matching spec bytes")
	}
}

func TestDeckSpecSuggestedPatchPinsRevisionAndSlideID(t *testing.T) {
	mc := newTestMC(t, withDeckHandles())
	spec := `{"meta":{"title":"Review"},"slides":[{"kind":"title","title":"Review"},{"kind":"section","title":"Costs"},{"id":"closer","kind":"closing","title":"Questions","zzqx":""}]}`
	first := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": spec, "template": "midnight-blue"}))
	for _, finding := range first.Findings {
		if !strings.HasSuffix(finding.Code, "SEMANTIC_UNKNOWN_FIELD") {
			continue
		}
		call := finding.NextToolCall
		if call == nil || call.Tool != "validate_deck_spec" {
			t.Fatalf("missing patch call: %+v", call)
		}
		rev, ok := numericValue(call.ArgsTemplate["expected_revision"])
		ops, _ := call.ArgsTemplate["patch"].([]any)
		if !ok || rev != float64(first.Revision) || len(ops) != 1 {
			t.Fatalf("patch did not pin revision %d: %+v", first.Revision, call)
		}
		if path := ops[0].(map[string]any)["path"]; path != "/slides/closer/zzqx" {
			t.Errorf("suggestion used %v, want stable closer id", path)
		}
		return
	}
	t.Fatalf("missing expected unknown-field finding: %+v", first.Findings)
}
