package main

import (
	"strings"
	"testing"
)

func bareSpec() map[string]any {
	return map[string]any{
		"meta":   map[string]any{"title": "Bare"},
		"slides": []any{map[string]any{"kind": "title", "title": "Hello"}},
	}
}

func TestBareDeckSpecIsWrappedWithANote(t *testing.T) {
	s := strictArgsTestServer(t)
	for _, tool := range []string{"validate_deck_spec", "explain_deck_spec", "render_deck_spec"} {
		args := bareSpec()
		args["template"] = "midnight-blue"
		res := callToolViaServer(t, s, tool, args)
		text := resultText(res)
		if res.IsError || strings.Contains(text, "UNKNOWN_PARAMETER") {
			t.Fatalf("%s rejected a bare DeckSpec: %s", tool, text)
		}
		if !strings.Contains(text, "wrapped into the spec argument") {
			t.Errorf("%s: no wrap note in %s", tool, text)
		}
	}
}

func TestBareDeckSpecWithSpecIsUntouched(t *testing.T) {
	args := bareSpec()
	args["spec"] = map[string]any{}
	if _, notes := wrapBareDeckSpec("validate_deck_spec", args); len(notes) != 0 {
		t.Errorf("spec present: wrapped anyway: %v", notes)
	}
}

func TestListSlideKindsMapsLegacyNames(t *testing.T) {
	s := strictArgsTestServer(t)
	res := callToolViaServer(t, s, "list_slide_kinds", map[string]any{"kinds": []any{"content", "section_divider", "two-column", "chart", "comparison"}})
	text := resultText(res)
	if res.IsError {
		t.Fatalf("legacy names rejected: %s", text)
	}
	for _, want := range []string{"plain_list", "section", "prose_2col", "chart_insight", "comparison", "is not a DeckSpec kind"} {
		if !strings.Contains(text, want) {
			t.Errorf("response lacks %q", want)
		}
	}
	res = callToolViaServer(t, s, "list_slide_kinds", map[string]any{"kinds": []any{"no_such_kind"}})
	if !res.IsError {
		t.Errorf("a name that is neither a kind nor a legacy name must still be rejected")
	}
}

func TestListTemplatesNameIsAFilter(t *testing.T) {
	s := strictArgsTestServer(t)
	res := callToolViaServer(t, s, "list_templates", map[string]any{"name": "midnight", "read_only": true})
	text := resultText(res)
	if res.IsError || !strings.Contains(text, "midnight-blue") || strings.Contains(text, "warm-coral") {
		t.Fatalf("name did not filter: err=%v %.300s", res.IsError, text)
	}
}

func TestUnknownArgsGetPreciseHints(t *testing.T) {
	s := strictArgsTestServer(t)
	cases := []struct{ tool, arg, want string }{
		{"render_deck_spec", "allow_validation_errors", "output_validation"},
		{"explain_deck_spec", "strict", "validate_deck_spec or render_deck_spec"},
	}
	for _, c := range cases {
		res := callToolViaServer(t, s, c.tool, map[string]any{"spec": bareSpec(), c.arg: true})
		text := resultText(res)
		if !res.IsError || !strings.Contains(text, "UNKNOWN_PARAMETER") || !strings.Contains(text, c.want) {
			t.Errorf("%s{%s}: want hint %q, got %.400s", c.tool, c.arg, c.want, text)
		}
	}
}

func TestScoreDeckPptxPathResolvesRenderedDeck(t *testing.T) {
	mc := newTestMC(t, withoutCache())
	mc.deckHandles = newDeckHandleStore()
	id := mc.deckHandles.Save(&deckHandle{})
	stored, _ := mc.deckHandles.Load(id)
	stored.RenderedPptx = "/tmp/out/deck.pptx"
	args, notes := scorePptxPathToDeckID(mc, map[string]any{"pptx_path": "/tmp/out/deck.pptx"})
	if args["deck_id"] != id || len(notes) != 1 {
		t.Fatalf("args=%v notes=%v", args, notes)
	}
	if _, n := scorePptxPathToDeckID(mc, map[string]any{"pptx_path": "/elsewhere.pptx"}); len(n) != 0 {
		t.Errorf("unknown path rewritten")
	}
}
