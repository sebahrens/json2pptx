package svggen

import (
	"strings"
	"testing"
)

// go-slide-creator-mvziq: the fishbone's effect head takes the emphasis
// colour the engine names (the template's primary fill), not accent1.
func TestFishboneEffectUsesEmphasisColour(t *testing.T) {
	doc, err := Render(&RequestEnvelope{Type: "fishbone", Data: map[string]any{
		"effect": "Delivery delays", "categories": []any{map[string]any{"name": "People", "causes": []any{"Capacity"}}},
	}, Output: OutputSpec{Width: 800, Height: 450}, Style: StyleSpec{HighlightColor: "#123456"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.ToLower(string(doc.Content)); !strings.Contains(got, "#123456") {
		t.Errorf("effect head is not drawn in the emphasis colour")
	}
}
