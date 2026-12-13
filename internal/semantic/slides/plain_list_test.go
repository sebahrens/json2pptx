package slides

import "testing"

func TestCompilePlainListBindsBodyWithLeadAndSupport(t *testing.T) {
	body := map[string]any{"title": "T", "items": []any{
		map[string]any{"lead": "A", "support": "a"}, "B", "C"}}
	slide, _, err := CompilePlainList(Input{Body: body})
	if err != nil {
		t.Fatal(err)
	}
	if slide.SlideType != "content" || len(slide.Content) != 1 || slide.Content[0].PlaceholderID != "body" {
		t.Fatalf("want one body content item, got %+v", slide)
	}
	g := slide.Content[0].BulletGroupsValue
	if g == nil || len(g.Groups) != 3 || g.Groups[0].Header != "A" || g.Groups[0].Body != "a" {
		t.Fatalf("lead/support not carried: %+v", g)
	}
	plain, _, _ := CompilePlainList(Input{Body: map[string]any{"title": "T", "items": []any{"x", "y", "z"}}})
	if plain.Content[0].BulletsValue == nil || len(*plain.Content[0].BulletsValue) != 3 {
		t.Fatalf("unsupported items should be plain bullets: %+v", plain.Content[0])
	}
}
