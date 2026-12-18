package main

import (
	"strings"
	"testing"
)

// quote and big_statement draw on the layout the author names when it has the
// slots for them (go-slide-creator-8lvt3): the three GLM runs that wrote
// layout: "Quote Card" reported the template's quote layouts unreachable.
func TestQuoteAndBigStatementHonourANamedLayout(t *testing.T) {
	mc := newTestMC(t, withDeckHandles())
	spec := `{
  "meta": {"title": "Layouts", "template": "atlas-multimaster"},
  "slides": [
    {"kind": "title", "title": "Layouts"},
    {"kind": "quote", "title": "What the teams say", "quote": "Standardise first, then automate. We do not automate four variants of one process.", "attribution": "Finance transformation office", "layout": "Quote Card"},
    {"kind": "big_statement", "title": "One of five principles", "statement": "Standardise first, then automate.", "layout": "Quote Card"},
    {"kind": "big_statement", "title": "One of five principles", "statement": "Standardise first, then automate."}
  ]
}`
	env := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": spec, "template": "atlas-multimaster"}))
	if len(env.Layouts) != 3 {
		t.Fatalf("layouts = %v", env.Layouts)
	}
	for i := 0; i <= 1; i++ {
		if !strings.Contains(env.Layouts[i], "Quote Card") || strings.Contains(env.Layouts[i], "Blank + Title") {
			t.Errorf("entry %d asked for Quote Card, drawn as %q", i, env.Layouts[i])
		}
	}
	if strings.Contains(env.Layouts[2], "Quote Card") {
		t.Errorf("a big_statement without layout keeps its own pattern, got %q", env.Layouts[2])
	}
}
