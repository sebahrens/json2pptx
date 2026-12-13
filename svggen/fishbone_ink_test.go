package svggen

import (
	"regexp"
	"strings"
	"testing"
)

// The effect label and category tabs take the ink diagramInkOn computed for
// their fill, not the page text colour (go-slide-creator-5peeu).
func TestFishboneEffectLabelUsesComputedInk(t *testing.T) {
	req := &RequestEnvelope{
		Type: "fishbone",
		Data: map[string]any{
			"effect": "Delivery delays",
			"categories": []any{
				map[string]any{"name": "People", "causes": []any{"Turnover"}},
				map[string]any{"name": "Process", "causes": []any{"Handoffs"}},
			},
		},
		Output: OutputSpec{Width: 900, Height: 600},
	}
	doc := mustRender(t, req)
	svg := string(doc.Content)
	re := regexp.MustCompile(`<text[^>]*>(?:<tspan[^>]*>)?[^<]*Delivery`)
	m := re.FindString(svg)
	if m == "" {
		t.Fatalf("effect label not found in SVG")
	}
	if !strings.Contains(m, "fill:#fff") {
		t.Fatalf("effect label is not white on the accent pentagon: %s", m)
	}
}
