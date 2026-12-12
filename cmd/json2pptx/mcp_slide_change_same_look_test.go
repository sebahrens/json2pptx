package main

import "testing"

// go-slide-creator-x3w0c: a replaced slide whose rendered slide is identical
// is listed as same_look, not dropped, and it is not a thumbnail to pull.
func TestSlideChangeSameLookIsListedButNotVisual(t *testing.T) {
	before := &deckState{Slides: []slideState{{Key: "a", ID: "a", Kind: "comparison", Visual: "v1", Rendered: "r1"}}}
	after := &deckState{Slides: []slideState{{Key: "a", ID: "a", Kind: "pillars", Visual: "v2", Rendered: "r1"}}}
	got := classifySlideChanges(before, after, nil)
	if len(got) != 1 || got[0].Change != slideChangeSameLook || got[0].visual() {
		t.Fatalf("changes = %+v, want one same_look row that needs no thumbnail", got)
	}
	after.Slides[0].Rendered = "r2"
	if got := classifySlideChanges(before, after, nil); len(got) != 1 || got[0].Change != slideChangeEdited {
		t.Errorf("a slide that renders differently is edited: %+v", got)
	}
}
