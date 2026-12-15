package semantic

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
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
	if d := routeFinding(result); d != nil {
		t.Errorf("a clean bind raises no route finding, got %+v", d)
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

	// A subtitle the cover layout has no slot for is folded into the slide's
	// eyebrow line: the photo layout still takes the slide and the words
	// survive (go-slide-creator-d759o).
	cover["subtitle"] = "Board update"
	input, result = compileOne(t, KindTitle, cover)
	if BindKindLayouts(result, input, cat) != 1 {
		t.Fatalf("a subtitle with no slot sent the cover back to the pattern: %v", contentSlots(&input.Slides[0]))
	}
	slide = input.Slides[0]
	if _, has := contentSlots(&slide)["subtitle"]; has || slide.Eyebrow != "Board update" || contentSlots(&slide)["image"] != "image:cover.png" {
		t.Errorf("slide = eyebrow %q slots %v", slide.Eyebrow, contentSlots(&slide))
	}
	if d := routeFinding(result); d != nil {
		t.Errorf("a clean bind raises no route finding, got %+v", d)
	}

	// A subtitle AND an eyebrow: the eyebrow line is taken, so the subtitle
	// has nowhere to go. The slide keeps its pattern and the finding is a
	// warning that names the field to drop.
	cover["eyebrow"] = "Steering committee"
	input, result = compileOne(t, KindTitle, cover)
	if BindKindLayouts(result, input, cat) != 0 {
		t.Fatal("a subtitle with no home was dropped")
	}
	d := routeFinding(result)
	if d == nil || d.Severity != diagnostics.SeverityWarning || d.Details["layout_id"] == nil || !strings.Contains(d.Message, "drop subtitle") {
		t.Errorf("route finding = %+v", d)
	}
}

// An image case with bullets, metrics and a caption still lands on the
// picture-and-body layout: the bullets and metrics go into the body slot, the
// caption after the lead text (go-slide-creator-d759o).
func TestImageCaseFoldsExtrasIntoTheBodySlot(t *testing.T) {
	cat := KindLayoutCatalog(bigCatalog(t))
	input, result := compileOne(t, KindImageCase, map[string]any{
		"title": "Milton Keynes lags", "image": "mk.png", "body": "Cost per line is the highest.",
		"bullets": []any{"Manual picking"}, "caption": "Milton Keynes DC",
		"metrics": []any{map[string]any{"value": "EUR 1.21", "label": "cost per line"}},
	})
	if BindKindLayouts(result, input, cat) != 1 {
		t.Fatalf("image case did not bind: %+v", routeFinding(result))
	}
	slide := input.Slides[0]
	var body *deckinput.ContentInput
	for i := range slide.Content {
		if slide.Content[i].PlaceholderID == "body" {
			body = &slide.Content[i]
		}
	}
	if body == nil || body.BodyAndBulletsValue == nil {
		t.Fatalf("body slot = %+v", slide.Content)
	}
	got := body.BodyAndBulletsValue
	if got.Body != "Cost per line is the highest.\nMilton Keynes DC" || len(got.Bullets) != 2 || got.Bullets[0] != "Manual picking" || got.Bullets[1] != "EUR 1.21 cost per line" {
		t.Errorf("body = %q bullets = %q", got.Body, got.Bullets)
	}
	// The bind is otherwise clean: the one finding is the warning that the
	// metrics became text lines (go-slide-creator-04z57).
	if d := routeFinding(result); d == nil || d.Severity != diagnostics.SeverityWarning || d.Path != "slides[0].metrics" {
		t.Fatalf("want one metrics-merged warning, got %+v", d)
	}
	// The folded body element traces back to a field the author wrote.
	bodyIdx := slices.IndexFunc(slide.Content, func(c deckinput.ContentInput) bool { return c.PlaceholderID == "body" })
	if sem, _, mapped := result.SourceMap.ResolveSemantic(fmt.Sprintf("/slides/0/content/%d/body_and_bullets_value", bodyIdx)); !mapped || !strings.HasPrefix(sem, "slides[0]") {
		t.Errorf("body element is not traceable: %q %v", sem, mapped)
	}

	// Callouts on the picture are drawn by the pattern: no slot for them.
	input, result = compileOne(t, KindImageCase, map[string]any{
		"title": "Where the dock is", "image": "mk.png", "body": "The dock sits left.", "callouts": []any{map[string]any{"label": "Dock", "x": 0.2, "y": 0.3}},
	})
	if BindKindLayouts(result, input, cat) != 0 {
		t.Error("callouts have no slot and must keep the pattern")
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
	if d := routeFinding(result); d != nil {
		t.Errorf("a clean bind raises no route finding, got %+v", d)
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

// A closing slide's asks are drawn as the numbered rows even where the template
// has no content layout to bind them to: the plain compile is three lines under
// a heading, a blocking SLIDE_NEARLY_EMPTY (go-slide-creator-uov2r).
func TestClosingAsksAreDrawnWhenNoContentLayoutExists(t *testing.T) {
	input, result := compileOne(t, KindClosing, map[string]any{"title": "Thank you", "subtitle": "Questions welcome", "bullets": []any{"Approve budget", "Confirm sponsor"}})
	if BindKindLayouts(result, input, nil) != 1 || input.Slides[0].Pattern == nil {
		t.Fatalf("closing asks not drawn as rows: %+v", input.Slides[0])
	}
	if got := input.Slides[0].Takeaway; got != "Questions welcome" {
		t.Errorf("takeaway = %q, want the subtitle as the band", got)
	}
}
