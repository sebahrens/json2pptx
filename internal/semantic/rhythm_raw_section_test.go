package semantic

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

// A raw_json2pptx slide on a section-divider layout is a divider: the deck is
// not told to add one (go-slide-creator-b0a9r).
func TestRhythmSectioningCountsRawSectionSlides(t *testing.T) {
	sectioning := string(diagnostics.CodeSemanticRhythmSectioning)
	deck := func(raw map[string]any) *DeckSpec {
		body := append([]SlideSpec{{Kind: KindTitle, Body: map[string]any{"title": "Deck"}}}, bodySlides(13)...)
		body = append(body, SlideSpec{Kind: KindRawJSON2pptx, Body: map[string]any{"slide": raw}})
		return &DeckSpec{Meta: DeckMeta{Title: "Deck"}, Slides: body}
	}
	for name, raw := range map[string]map[string]any{
		"layout name": {"layout_id": "Section Divider", "content": []any{}},
		"slide type":  {"slide_type": "section", "content": []any{}},
	} {
		if ws := Normalize(deck(raw)).RhythmWarnings(); rhythmCodes(ws)[sectioning] {
			t.Errorf("%s: a raw section slide must count as a divider, got %+v", name, ws)
		}
	}
	if ws := Normalize(deck(map[string]any{"layout_id": "Content", "content": []any{}})).RhythmWarnings(); !rhythmCodes(ws)[sectioning] {
		t.Errorf("a raw content slide is not a divider, got %+v", ws)
	}
}
