package slides

import "testing"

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
		many = append(many, map[string]any{"lead": "L", "support": "s"})
	}
	slide, _, err = CompilePlainList(Input{Body: map[string]any{"title": "T", "items": many}})
	if err != nil {
		t.Fatal(err)
	}
	if slide.SlideType != "content" || len(slide.Content) != 1 || slide.Content[0].PlaceholderID != "body" {
		t.Fatalf("want one body content item, got %+v", slide)
	}
	g := slide.Content[0].BulletGroupsValue
	if g == nil || len(g.Groups) != 7 || g.Groups[0].Header != "L" || g.Groups[0].Body != "s" {
		t.Fatalf("lead/support not carried: %+v", g)
	}
	plain, _, _ := CompilePlainList(Input{Body: map[string]any{"title": "T", "items": []any{"x", "y", "z"}}})
	if plain.Content[0].BulletsValue == nil || len(*plain.Content[0].BulletsValue) != 3 {
		t.Fatalf("unsupported items should be plain bullets: %+v", plain.Content[0])
	}
}
