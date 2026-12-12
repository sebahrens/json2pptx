package semantic

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

// go-slide-creator-et3e3: the finding names the cell, its length and the limit.
func TestOptionMatrixFindingNamesTheCell(t *testing.T) {
	long := "Service stays below the contracted level in every quarter of the year"
	body := map[string]any{
		"title": "Options", "scale": "text", "takeaway": "Hub wins.",
		"criteria": []any{"Cost", "Service", "Risk", "Speed"}, "recommended": "Hub",
		"options": []any{
			map[string]any{"name": "Hub", "scores": []any{"Lowest", long, "Low", "Fast"}},
			map[string]any{"name": "Spoke", "scores": []any{"Mid", "Fine", "Mid", "Slow"}},
		},
	}
	spec := &DeckSpec{Meta: DeckMeta{Title: "Deck", Template: "midnight-blue"}, Slides: []SlideSpec{{Kind: KindOptionMatrix, Body: body}}}
	var found bool
	for _, d := range Validate(spec, StrictnessWarn) {
		if d.Code != diagnostics.CodeSemanticPatternDegraded {
			continue
		}
		found = true
		if d.Path != "slides[0].options[0].scores[1]" {
			t.Errorf("path = %q, want the cell", d.Path)
		}
		for _, want := range []string{`"Hub"`, `"Service"`, "40", "native table"} {
			if !strings.Contains(d.Message, want) {
				t.Errorf("message %q lacks %q", d.Message, want)
			}
		}
		if d.Fix == nil || d.Fix.Params["to"] != "native-table" || d.Fix.Params["max_chars"] != 40 {
			t.Errorf("fix = %+v, want to=native-table and max_chars=40", d.Fix)
		}
	}
	if !found {
		t.Fatal("no SEMANTIC_PATTERN_DEGRADED finding")
	}
}
