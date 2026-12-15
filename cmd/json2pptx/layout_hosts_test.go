package main

import (
	"strings"
	"testing"
)

// validate_deck_spec and render_deck_spec name, per slide, the layout that
// holds it or say it is drawn and what to try, and the two agree: validate
// renders the deck the way render does (go-slide-creator-esqnl).
func TestValidateNamesEachSlidesHostLayout(t *testing.T) {
	spec := map[string]any{
		"meta": map[string]any{"title": "Depots", "template": "atlas-multimaster"},
		"slides": []any{
			map[string]any{"kind": "title", "title": "Depot review", "subtitle": "Board pack"},
			map[string]any{"kind": "table", "title": "Three depots, three costs", "headers": []any{"Depot", "EUR m"},
				"rows": []any{[]any{"Lyon", "1.08"}, []any{"Zurich", "0.97"}, []any{"Turin", "0.85"}}, "takeaway": "Turin is cheapest", "takeaway_placement": "band"},
			map[string]any{"kind": "table", "title": "The same three, with a callout", "headers": []any{"Depot", "EUR m"},
				"rows": []any{[]any{"Lyon", "1.08"}, []any{"Zurich", "0.97"}}, "takeaway": "Lyon is dearest"},
		},
	}
	mc := newTestMC(t, withDeckHandles())
	env := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": spec}))
	if len(env.Layouts) != 2 {
		t.Fatalf("layouts = %q, want one line per slide after the cover", env.Layouts)
	}
	if !strings.HasPrefix(env.Layouts[0], "2 table: ") || strings.Contains(env.Layouts[0], "drawn") {
		t.Errorf("a table with its takeaway in the band should sit on a layout's own table box: %q", env.Layouts[0])
	}
	if want := "takeaway_placement: band"; !strings.HasPrefix(env.Layouts[1], "3 table: drawn on ") || !strings.Contains(env.Layouts[1], want) {
		t.Errorf("a table with a callout beside it stays drawn and says what hosts it: %q, want %q", env.Layouts[1], want)
	}
}
