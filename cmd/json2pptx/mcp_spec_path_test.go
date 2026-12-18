package main

import "testing"

// A spec argument that names a file is not a DeckSpec (go-slide-creator-39384).
func TestLooksLikeFilePath(t *testing.T) {
	for s, want := range map[string]bool{
		"/tmp/x/spec.json": true, "@spec.json": true, "./deck.yaml": true, "deck.yml": true,
		"meta:\n  title: T": false, `{"meta":{}}`: false, "title: T": false, "": false,
	} {
		if got := looksLikeFilePath(s); got != want {
			t.Errorf("looksLikeFilePath(%q) = %v, want %v", s, got, want)
		}
	}
}
