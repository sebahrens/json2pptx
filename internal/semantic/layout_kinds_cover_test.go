package semantic

import (
	"encoding/json"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/semantic/slides"
)

// Title and closing slides bound to template layouts (go-slide-creator-w5h5k,
// go-slide-creator-8lrlz).

func TestTitleBindsToCoverLayoutOnlyWithAPicture(t *testing.T) {
	cat := KindLayoutCatalog(bigCatalog(t))
	if len(cat["title"]) != 1 {
		t.Fatalf("title layouts = %+v, want the cover layout", cat["title"])
	}
	cover := map[string]any{"title": "FY27 plan", "image": map[string]any{"path": "cover.png", "alt": "HQ"}}

	input, result := compileOne(t, KindTitle, cover)
	if got := contentSlots(&input.Slides[0]); got["image"] != "image:cover.png" {
		t.Fatalf("the pattern route must still place the picture: %v", got)
	}
	if n := BindKindLayouts(result, input, cat); n != 1 {
		t.Fatalf("bound %d slides, want 1", n)
	}
	slide := input.Slides[0]
	got := contentSlots(&slide)
	if slide.SlideType != "title" || slide.LayoutID != cat["title"][0].LayoutID || got["title"] != "FY27 plan" || got["image"] != "image:cover.png" {
		t.Errorf("slide = layout %q type %q slots %v", slide.LayoutID, slide.SlideType, got)
	}
	if d := routeFinding(result); d == nil || d.Details["route"] != "layout" || d.Severity != diagnostics.SeverityInfo {
		t.Errorf("route finding = %+v", d)
	}

	// No picture: the cover layout would leave an empty frame, so the slide
	// keeps the template's plain title layout.
	input, result = compileOne(t, KindTitle, map[string]any{"title": "FY27 plan", "subtitle": "Board"})
	before, _ := json.Marshal(input)
	if BindKindLayouts(result, input, cat) != 0 {
		t.Fatal("a title without a picture bound to the cover layout")
	}
	after, _ := json.Marshal(input)
	if string(before) != string(after) {
		t.Error("the fallback must keep the pattern output unchanged")
	}
	if d := routeFinding(result); d == nil || d.Details["route"] != "pattern" || d.Details["reason"] == "" {
		t.Errorf("route finding = %+v", d)
	}

	// A subtitle the cover layout has no slot for would be dropped.
	cover["subtitle"] = "Board update"
	input, result = compileOne(t, KindTitle, cover)
	if BindKindLayouts(result, input, cat) != 0 {
		t.Errorf("a subtitle with no slot was dropped: %v", contentSlots(&input.Slides[0]))
	}
}

func TestClosingPicksTheLayoutThatFitsItsPicture(t *testing.T) {
	cat := KindLayoutCatalog(bigCatalog(t))
	if len(cat["closing"]) != 2 {
		t.Fatalf("closing layouts = %+v", cat["closing"])
	}
	input, result := compileOne(t, KindClosing, map[string]any{"title": "Thank you", "subtitle": "Questions?"})
	if !input.Slides[0].OptionalPictureSlots {
		t.Error("a closing slide never asks for a picture: its layout's photo slot is optional")
	}
	if BindKindLayouts(result, input, cat) != 1 {
		t.Fatal("a plain closing must bind to the plain closing layout")
	}
	plain := input.Slides[0]
	got := contentSlots(&plain)
	if _, hasPic := got["image"]; hasPic || got["subtitle"] != "Questions?" || plain.SlideType != "title" {
		t.Errorf("plain closing = layout %q %v", plain.LayoutID, got)
	}

	input, result = compileOne(t, KindClosing, map[string]any{"title": "Thank you", "subtitle": "Questions?", "image": "team.png"})
	if BindKindLayouts(result, input, cat) != 1 {
		t.Fatal("a closing with a picture must bind to the photo layout")
	}
	withPic := input.Slides[0]
	if withPic.LayoutID == plain.LayoutID || contentSlots(&withPic)["image"] != "image:team.png" {
		t.Errorf("closing with picture = layout %q %v (plain layout %q)", withPic.LayoutID, contentSlots(&withPic), plain.LayoutID)
	}
	if d := routeFinding(result); d == nil || d.Details["route"] != "layout" || d.Details["layout_id"] != withPic.LayoutID {
		t.Errorf("route finding = %+v", d)
	}
}

func TestClosingFallsBackWhenNoSlotFits(t *testing.T) {
	cat := KindLayoutCatalog(bigCatalog(t))
	// Bullets have no slot on either closing layout.
	input, result := compileOne(t, KindClosing, map[string]any{"title": "Next", "bullets": []any{"Sign", "Ship"}})
	before, _ := json.Marshal(input)
	if BindKindLayouts(result, input, cat) != 0 {
		t.Fatal("bullets bound to a layout with no bullets slot")
	}
	after, _ := json.Marshal(input)
	if string(before) != string(after) {
		t.Error("the fallback changed the compile")
	}
	if d := routeFinding(result); d == nil || d.Details["route"] != "pattern" {
		t.Errorf("route finding = %+v", d)
	}

	// A layout that declares bullets takes them.
	bound := slides.KindLayouts{"closing": {{LayoutID: "closing-list", Slots: map[string]int{"title": 0, "bullets": 0}}}}
	input, result = compileOne(t, KindClosing, map[string]any{"title": "Next", "points": []any{"Sign", "Ship"}})
	if BindKindLayouts(result, input, bound) != 1 || input.Slides[0].LayoutID != "closing-list" {
		t.Fatalf("closing with bullets: %+v", input.Slides[0])
	}
	if got := input.Slides[0].Content; len(got) != 2 || got[1].PlaceholderID != "bullets" {
		t.Errorf("content = %+v", got)
	}
}

func TestHintKindAliasesForTitleAndClosing(t *testing.T) {
	for hint, want := range map[string]string{"title": "title", "Cover": "title", "closing": "closing", "conclusion": "closing"} {
		if got := slides.HintKind(hint); got != want {
			t.Errorf("HintKind(%q) = %q, want %q", hint, got, want)
		}
	}
}
