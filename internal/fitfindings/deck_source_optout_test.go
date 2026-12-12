package fitfindings

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/semantic"
)

// go-slide-creator-pju49: a slide that clears its source (source "" or null)
// does not take the deck default and is not asked for one; others still do.
func TestDeckSourceOptOut(t *testing.T) {
	table := func(extra map[string]any) semantic.SlideSpec {
		body := map[string]any{
			"title":   "Revenue grew 28 percent",
			"headers": []any{"Segment", "FY26"},
			"rows":    []any{[]any{"Enterprise", "$41.2M"}, []any{"SMB", "$8.9M"}},
		}
		for k, v := range extra {
			body[k] = v
		}
		return semantic.SlideSpec{Kind: semantic.KindTable, Body: body}
	}
	spec := &semantic.DeckSpec{Meta: semantic.DeckMeta{Title: "Deck", Source: "Market data, 2026"}, Slides: []semantic.SlideSpec{
		table(nil), table(map[string]any{"source": ""}), table(map[string]any{"source": nil}), table(map[string]any{"source": "Own ledger"}),
	}}
	input, result, err := semantic.Compile(spec, semantic.CompileOptions{})
	if err != nil {
		t.Fatalf("%v: %+v", err, result.Diagnostics)
	}
	ApplyDeckSourceDefault(input)
	want := []string{"Market data, 2026", "", "", "Own ledger"}
	if len(input.Slides) != len(want) {
		t.Fatalf("slides = %d, want %d", len(input.Slides), len(want))
	}
	for i := range want {
		if got := input.Slides[i].Source; got != want[i] {
			t.Errorf("slide %d source = %q, want %q", i, got, want[i])
		}
	}
	for _, f := range CollectDataWithoutSourceFindings(input) {
		t.Errorf("unexpected finding %s: %s", f.Path, f.Message)
	}
}
