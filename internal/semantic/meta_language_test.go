package semantic

import "testing"

// meta.language reaches the compiled deck's top-level language
// (go-slide-creator-0ul3r).
func TestMetaLanguageCompilesToTheDeckLanguage(t *testing.T) {
	spec := &DeckSpec{Meta: DeckMeta{Title: "Deck", Language: "de-CH"}, Slides: []SlideSpec{{Kind: KindTeam, Body: teamBody(3)}}}
	input, _, err := Compile(spec, CompileOptions{Strict: StrictnessOff, DefaultTemplate: "midnight-blue"})
	if err != nil {
		t.Fatal(err)
	}
	if input.Language != "de-CH" {
		t.Errorf("compiled language = %q, want de-CH", input.Language)
	}
	input, _, _ = Compile(&DeckSpec{Meta: DeckMeta{Title: "Deck"}, Slides: spec.Slides}, CompileOptions{Strict: StrictnessOff, DefaultTemplate: "midnight-blue"})
	if input.Language != "" {
		t.Errorf("a deck with no language compiled to %q", input.Language)
	}
}
