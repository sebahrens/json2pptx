package main

import (
	"strings"
	"testing"
)

// A sparse-slide remedy names the adjacent thin slide it can share a slide
// with, or the optional fields its kind left empty (go-slide-creator-2wl9u).
func TestSparseDeckHintNamesNeighbourOrEmptyFields(t *testing.T) {
	rc := newRemedyContext("deck.json", []byte(`{"meta":{"title":"D"},"slides":[
		{"kind":"title","title":"D"},
		{"kind":"plain_list","title":"One","items":["a","b"]},
		{"kind":"plain_list","title":"Two","items":["c","d"]}]}`), "")
	hint := rc.sparseDeckHint(1)
	if !strings.Contains(hint, "Slide 3 (plain_list)") || !strings.Contains(hint, "regions") {
		t.Fatalf("hint = %q, want the thin next slide and the arrangement that holds both", hint)
	}
	rc = newRemedyContext("deck.json", []byte(`{"meta":{"title":"D"},"slides":[
		{"kind":"title","title":"D"},
		{"kind":"stat","title":"One","value":"7","label":"days"}]}`), "")
	hint = rc.sparseDeckHint(1)
	if hint == "" || strings.Contains(strings.ToLower(hint), "add detail") {
		t.Fatalf("hint = %q, want the kind's empty optional fields, never 'add detail'", hint)
	}
}
