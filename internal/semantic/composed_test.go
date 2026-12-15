package semantic

import "testing"

func TestCountComposed(t *testing.T) {
	spec := &DeckSpec{Slides: []SlideSpec{
		{Kind: KindTitle, Body: map[string]any{"title": "Deck"}},
		{Kind: KindRegions, Body: map[string]any{"title": "Regions"}},
		{Kind: KindChartInsight, Body: map[string]any{"insights": []any{"a point"}}},
		{Kind: KindTable, Body: map[string]any{"takeaway": "So what", "takeaway_placement": "beside", "headers": []any{"a", "b"}}},
		{Kind: KindTable, Body: map[string]any{"takeaway": "So what", "takeaway_placement": "band", "headers": []any{"a", "b"}}},
		{Kind: KindLayoutPage, Body: map[string]any{"slots": map[string]any{
			"body": "Words", "body_2": map[string]any{"type": "bar", "data": map[string]any{}}}}},
		{Kind: KindLayoutPage, Body: map[string]any{"slots": map[string]any{"body": []any{"only text"}}}},
		{Kind: KindRawJSON2pptx, Body: map[string]any{"slide": map[string]any{"pattern": map[string]any{"name": "text-sidebar"}}}},
	}}
	rep := CountComposed(spec)
	if rep.Slides != 8 || rep.Composed != 5 {
		t.Fatalf("slides %d composed %d, want 8 and 5: %+v", rep.Slides, rep.Composed, rep.Detail)
	}
	want := []string{ComposedRegions, ComposedChartPanel, ComposedBesideCallout, ComposedExhibitText, ComposedExhibitText}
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
