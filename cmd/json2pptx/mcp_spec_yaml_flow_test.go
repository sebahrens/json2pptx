package main

import (
	"strings"
	"testing"
)

// go-slide-creator-9yfhq: text whose first key is unquoted is YAML flow style,
// so a slip in it gets the YAML error with a position, not "invalid JSON at
// line 1, column 2".
func TestYAMLFlowSpecWithASlipGetsTheYAMLError(t *testing.T) {
	mc := newTestMC(t)
	slip := `{meta: {title: "Depot: review"}, slides: [{kind: title, title: Costs fell 12%: here is why}]}`
	if got := stringSpecFilename(slip); got != "spec.yaml" {
		t.Fatalf("an unquoted first key routed to %s", got)
	}
	for _, flow := range []string{"{ meta: {}}", "{\n  slides: []}", "{'meta': {}}"} {
		if got := stringSpecFilename(flow); got != "spec.yaml" {
			t.Errorf("%q routed to %s", flow, got)
		}
	}
	// JSON with a slip, quoted first key, still goes to the JSON parser.
	for _, js := range []string{`{"meta": {"title": "He said "hi""}}`, `{"meta": {"title": "a" "b"}}`} {
		if got := stringSpecFilename(js); got != "spec.json" {
			t.Errorf("%q routed to %s", js, got)
		}
	}
	res := mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": slip})
	text := textContent(res)
	if strings.Contains(text, "invalid JSON") || !strings.Contains(text, "invalid YAML: yaml: line 1:") {
		t.Errorf("a YAML slip was reported as JSON: %s", text)
	}
}
