package main

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
)

func TestToolAnnotationsMatchClassification(t *testing.T) {
	withToolProfile(t, activeToolProfile())
	s := newJSON2PPTXMCPServer(newTestMC(t), toolProfileAll)
	_, tools := listToolsOverWire(t, s)
	if len(tools) < 40 {
		t.Fatalf("expected the full catalog, got %d tools", len(tools))
	}

	classifications := toolClassifications()
	for _, tool := range tools {
		c, ok := classifications[tool.Name]
		if !ok {
			t.Errorf("%s has no classification, so its annotations cannot be derived", tool.Name)
			continue
		}
		a := tool.Annotations
		if a.Title == "" {
			t.Errorf("%s has no title annotation", tool.Name)
		}
		wantReadOnly := !c.MutatesState && (!c.WritesFiles || c.CacheWritesOnly)
		if got := boolValue(a.ReadOnlyHint); got != wantReadOnly {
			t.Errorf("%s readOnlyHint = %v, want %v (mutates=%v writes=%v cache_only=%v)",
				tool.Name, got, wantReadOnly, c.MutatesState, c.WritesFiles, c.CacheWritesOnly)
		}
		if got := boolValue(a.DestructiveHint); got != c.Destructive {
			t.Errorf("%s destructiveHint = %v, want %v", tool.Name, got, c.Destructive)
		}
		if got := boolValue(a.IdempotentHint); got != !c.NonIdempotent {
			t.Errorf("%s idempotentHint = %v, want %v", tool.Name, got, !c.NonIdempotent)
		}
		if got := boolValue(a.OpenWorldHint); got != c.APIKeyDependency {
			t.Errorf("%s openWorldHint = %v, want %v (api_key=%v)", tool.Name, got, c.APIKeyDependency, c.APIKeyDependency)
		}
	}
}

// Discovery and pure validation calls are safe to run without changing a deck.
func TestDiscoveryToolsAreReadOnly(t *testing.T) {
	withToolProfile(t, activeToolProfile())
	s := newJSON2PPTXMCPServer(newTestMC(t), toolProfileAll)
	_, tools := listToolsOverWire(t, s)
	byName := map[string]mcp.Tool{}
	for _, tool := range tools {
		byName[tool.Name] = tool
	}

	for _, name := range []string{
		"get_started", "get_capabilities", "list_templates", "list_patterns",
		"show_pattern", "describe_finding", "list_slide_kinds", "validate_input",
		"validate_presentation_output", "score_deck",
		"analyze_deck_rhythm", "recommend_visual", "preview_presentation_plan",
		"plan_deck", "expand_pattern",
	} {
		tool, ok := byName[name]
		if !ok {
			t.Errorf("%s is not registered", name)
			continue
		}
		if !boolValue(tool.Annotations.ReadOnlyHint) {
			t.Errorf("%s is not advertised read-only; a host that gates destructive tools will prompt for it", name)
		}
		if boolValue(tool.Annotations.DestructiveHint) {
			t.Errorf("%s is advertised destructive", name)
		}
	}
}

// The annotations must survive serialization to the client.
func TestToolAnnotationsSerialize(t *testing.T) {
	withToolProfile(t, activeToolProfile())
	s := newJSON2PPTXMCPServer(newTestMC(t), toolProfileCore)
	raw, _ := listToolsOverWire(t, s)
	var env struct {
		Result struct {
			Tools []map[string]any `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatal(err)
	}
	for _, tool := range env.Result.Tools {
		ann, ok := tool["annotations"].(map[string]any)
		if !ok {
			t.Fatalf("%v carries no annotations object", tool["name"])
		}
		if _, ok := ann["title"].(string); !ok {
			t.Errorf("%v has no title in the serialized annotations", tool["name"])
		}
	}
}

func boolValue(p *bool) bool {
	return p != nil && *p
}

// Tool clients see these hints in every profile and may use them to decide
// whether to repeat a call after losing its response.
func TestDeckSpecWriteAnnotationsAcrossProfiles(t *testing.T) {
	for _, profile := range []string{toolProfileDeckSpec, toolProfileCore, toolProfileAll} {
		t.Run(profile, func(t *testing.T) {
			withToolProfile(t, profile)
			_, tools := listToolsOverWire(t, newJSON2PPTXMCPServer(newTestMC(t), profile))
			byName := make(map[string]mcp.Tool)
			for _, tool := range tools {
				byName[tool.Name] = tool
			}
			for _, name := range []string{"validate_deck_spec", "render_deck_spec", "explain_deck_spec", "submit_visual_review"} {
				a := byName[name].Annotations
				if a.ReadOnlyHint == nil || *a.ReadOnlyHint || !boolValue(a.DestructiveHint) {
					t.Errorf("%s can replace stored data: %+v", name, a)
				}
				if a.IdempotentHint == nil || *a.IdempotentHint != (name == "submit_visual_review") {
					t.Errorf("%s advertises the wrong retry behavior: %+v", name, a)
				}
			}
			a := byName["get_started"].Annotations
			if !boolValue(a.ReadOnlyHint) || !boolValue(a.IdempotentHint) || boolValue(a.DestructiveHint) {
				t.Errorf("get_started discovery should be read-only and safe to retry: %+v", a)
			}
		})
	}
}

func TestDeckSpecValidateReplayAndDryRun(t *testing.T) {
	mc := newTestMC(t, withDeckHandles())
	validate := func(args map[string]any) deckSpecEnvelopeResponse {
		t.Helper()
		return deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, args))
	}
	// A missing deck title blocks validation but still leaves an editable draft.
	baseline := validate(map[string]any{"spec": `{"slides":[{"kind":"title","title":"Draft"}]}`})
	if baseline.OK || !baseline.Stored || baseline.DeckID == "" || baseline.Revision != 1 {
		t.Fatalf("invalid draft response = %+v", baseline)
	}
	args := map[string]any{"deck_id": baseline.DeckID, "patch": []any{
		map[string]any{"op": "add", "path": "/slides/-", "value": map[string]any{"kind": "section", "title": "Inserted"}},
	}}
	for revision := 2; revision <= 3; revision++ {
		got := validate(args)
		if got.OK || !got.Stored || got.DeckID != baseline.DeckID || got.Revision != revision {
			t.Fatalf("add replay at revision %d = %+v", revision, got)
		}
	}
	args["dry_run"] = true
	if got := validate(args); got.Stored {
		t.Fatalf("dry run stored the proposed edit: %+v", got)
	}
	delete(args, "dry_run")
	args["fork"] = true
	if got := validate(args); !got.Stored || got.DeckID == "" || got.DeckID == baseline.DeckID || got.Revision != 1 {
		t.Fatalf("fork did not get a distinct handle: %+v", got)
	}
	stored := validate(map[string]any{"deck_id": baseline.DeckID, "read": "spec"})
	var spec struct{ Slides []json.RawMessage }
	if err := json.Unmarshal(stored.Spec, &spec); err != nil {
		t.Fatal(err)
	}
	if stored.Revision != 3 || len(spec.Slides) != 3 {
		t.Errorf("dry run or fork altered the original: revision=%d, slides=%d", stored.Revision, len(spec.Slides))
	}
}

func TestVisualReviewReplayKeepsManifestEvidence(t *testing.T) {
	pptx, hash, images := renderReviewFixture(t)
	stubRenderCache(t, images)
	path := pptx + ".authoring.json"
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	input := submitVisualReviewInput{PPTXPath: pptx, PPTXRevision: hash, Slides: allSlides(images, "approved")}
	for i := 0; i < 2; i++ {
		out, err := submitVisualReview(input)
		if err != nil || !out.ManifestUpdated {
			t.Fatalf("submit %d did not persist verified review: %+v, %v", i, out, err)
		}
		after, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if changed := !bytes.Equal(before, after); changed != (i == 0) {
			t.Errorf("manifest changed after submit %d = %v", i, changed)
		}
		before = after
	}
}
