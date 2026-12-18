package slides

import (
	"strings"
	"testing"
)

func TestCompilePlainListBindsBodyWithLeadAndSupport(t *testing.T) {
	body := map[string]any{"title": "T", "items": []any{
		map[string]any{"lead": "A", "support": "a"}, "B", "C"}}
	slide, _, err := CompilePlainList(Input{Body: body})
	if err != nil {
		t.Fatal(err)
	}
	if slide.Pattern == nil || slide.Pattern.Name != "exec-summary" {
		t.Fatalf("three supported items should draw the designed exec-summary rows, got %+v", slide)
	}
	var many []any
	for i := 0; i < 7; i++ {
		many = append(many, map[string]any{"lead": "L", "support": strings.Repeat("long support ", 12)})
	}
	slide, _, err = CompilePlainList(Input{Body: map[string]any{"title": "T", "items": many}})
	if err != nil {
		t.Fatal(err)
	}
	if slide.SlideType != "content" || len(slide.Content) != 1 || slide.Content[0].PlaceholderID != "body" {
		t.Fatalf("want one body content item, got %+v", slide)
	}
	g := slide.Content[0].BulletGroupsValue
	if g == nil || !g.Stacked {
		t.Fatalf("lead and support must sit on their own lines (Stacked), got %+v", g)
	}
	if len(g.Groups) != 7 || g.Groups[0].Header != "L" || g.Groups[0].Body != strings.TrimSpace(strings.Repeat("long support ", 12)) {
		t.Fatalf("lead/support not carried: %+v", g)
	}
	plain, _, _ := CompilePlainList(Input{Body: map[string]any{"title": "T", "items": []any{"x", "y", "z"}}})
	if plain.Content[0].BulletsValue == nil || len(*plain.Content[0].BulletsValue) != 3 {
		t.Fatalf("unsupported items should be plain bullets: %+v", plain.Content[0])
	}
}

// Six to eight short lead-and-support items draw as a card grid instead of the
// bullet-group list (go-slide-creator-hlzxw).
func TestPlainListSixToEightShortItemsDrawAsCards(t *testing.T) {
	for _, n := range []int{6, 7, 8} {
		var items []any
		for i := 0; i < n; i++ {
			items = append(items, map[string]any{"lead": "Lead " + string(rune('A'+i)), "support": "A short supporting line."})
		}
		body := map[string]any{"title": "T", "items": items}
		if got := PlainListPattern(body); got != "card-grid" {
			t.Fatalf("%d items: pattern %q, want card-grid", n, got)
		}
		slide, _, err := CompilePlainList(Input{Body: body})
		if err != nil {
			t.Fatal(err)
		}
		if slide.Pattern == nil || slide.Pattern.Name != "card-grid" {
			t.Fatalf("%d items: want a card-grid slide, got %+v", n, slide)
		}
	}
}
