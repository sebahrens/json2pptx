package main

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/semantic"
)

// i2djn: validate's layouts list and render's explanation name the same layout
// for a slide, not "blank-title" on one and the bound host on the other.
func TestValidateAndRenderNameTheSameLayoutPerSlide(t *testing.T) {
	body := map[string]any{"kind": "executive_summary"}
	for k, v := range semantic.KindExample(semantic.KindExecutiveSummary) {
		body[k] = v
	}
	spec := map[string]any{
		"meta":   map[string]any{"title": "Layout names", "template": "harbor-artwork"},
		"slides": []any{body},
	}
	mc := newTestMC(t, withDeckHandles())
	var validated deckSpecEnvelopeResponse
	structuredInto(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": spec}).StructuredContent, &validated)
	rendered := renderDeckSpecCall(t, mc, map[string]any{"spec": spec})
	if rendered.Explanation == nil || len(rendered.Explanation.Slides) != 1 || len(validated.Layouts) != 1 {
		t.Fatalf("explanation %+v, layouts %v", rendered.Explanation, validated.Layouts)
	}
	got := rendered.Explanation.Slides[0].Layout
	if got == "blank-title" || !(strings.Contains(validated.Layouts[0], "on "+got) || strings.Contains(validated.Layouts[0], ": "+got)) {
		t.Errorf("render names %q, validate says %q", got, validated.Layouts[0])
	}
}
