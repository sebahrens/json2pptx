package slides

import (
	"encoding/json"
	"strings"
	"testing"
)

// Inline markdown emphasis in a text region's body and bullets is emphasis,
// not literal asterisks (go-slide-creator-q2s6d): the compiled cell carries
// inline tags and no surviving "**".
func TestRegionsTextEmphasisIsNotRenderedLiterally(t *testing.T) {
	text := map[string]any{
		"kind": RegionText, "body": "Body with *ital* and **strong**",
		"bullets": []any{"A **bold** word", "plain"},
	}
	other := map[string]any{"kind": RegionText, "bullets": []any{"x", "y"}}
	slide, _, err := CompileRegions(Input{Body: policyBody(ArrangeColumns, text, other)})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(slide.ShapeGrid)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.NewReplacer(`\u003c`, "<", `\u003e`, ">").Replace(string(raw))
	if strings.Contains(got, "**") || strings.Contains(got, `*ital*`) {
		t.Errorf("literal emphasis markers survive in the compiled text: %s", got)
	}
	if !strings.Contains(got, "<b>bold</b>") || !strings.Contains(got, "<b>strong</b>") || !strings.Contains(got, "<i>ital</i>") {
		t.Errorf("emphasis is not carried as inline tags: %s", got)
	}
}
