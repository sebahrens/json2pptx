package semantic

import "testing"

func TestCountComposed(t *testing.T) {
	spec := &DeckSpec{Slides: []SlideSpec{
		{Kind: KindTitle, Body: map[string]any{"title": "Deck"}},
		{Kind: KindRegions, Body: map[string]any{"title": "Regions"}},
		{Kind: KindChartInsight, Body: map[string]any{"insights": []any{"a point"}}},
		// Authored beside, and the default with no placement: since W25BESIDE
		// an exhibit's takeaway is drawn beside it unless the author opts
		// out, so both count as composed.
		{Kind: KindTable, Body: map[string]any{"takeaway": "So what", "takeaway_placement": "beside", "headers": []any{"a", "b"}}},
		{Kind: KindTable, Body: map[string]any{"takeaway": "So what", "headers": []any{"a", "b"}}},
		// Opted out to the band: one exhibit under one title, not composed.
		{Kind: KindTable, Body: map[string]any{"takeaway": "So what", "takeaway_placement": "band", "headers": []any{"a", "b"}}},
		{Kind: KindLayoutPage, Body: map[string]any{"slots": map[string]any{
			"body": "Words", "body_2": map[string]any{"type": "bar", "data": map[string]any{}}}}},
		{Kind: KindLayoutPage, Body: map[string]any{"slots": map[string]any{"body": []any{"only text"}}}},
		{Kind: KindRawJSON2pptx, Body: map[string]any{"slide": map[string]any{"pattern": map[string]any{"name": "text-sidebar"}}}},
	}}
	rep := CountComposed(spec)
	if rep.Slides != 9 || rep.Composed != 6 {
		t.Fatalf("slides %d composed %d, want 9 and 6: %+v", rep.Slides, rep.Composed, rep.Detail)
	}
	want := []string{ComposedRegions, ComposedChartPanel, ComposedBesideCallout, ComposedBesideCallout, ComposedExhibitText, ComposedExhibitText}
	for i, w := range want {
		if rep.Detail[i].Reason != w {
			t.Errorf("detail[%d] = %+v, want reason %s", i, rep.Detail[i], w)
		}
	}
}

func TestCountComposedStructure(t *testing.T) {
	spec := &DeckSpec{Structure: &DeckStructure{
		Cover:    &SlideSpec{Kind: KindTitle},
		Sections: []DeckSection{{Slides: []SlideSpec{{Kind: KindRegions}}}},
		Closing:  &SlideSpec{Kind: KindNextSteps},
	}}
	if rep := CountComposed(spec); rep.Slides != 3 || rep.Composed != 1 || rep.Share < 0.33 || rep.Share > 0.34 {
		t.Errorf("got %+v", rep)
	}
	if rep := CountComposed(nil); rep.Slides != 0 {
		t.Errorf("nil spec: %+v", rep)
	}
}
