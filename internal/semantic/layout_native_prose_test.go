package semantic

import "testing"

// prose_2col binds to a two-body layout: each column is its heading in bold
// over running paragraphs with no bullet glyph (x6csu).
func TestImplicitProse2ColBindsToTwoBodies(t *testing.T) {
	cat := ImplicitKindCatalog(implicitFixture())
	body := map[string]any{"title": "Where we stand", "columns": []any{
		map[string]any{"heading": "Where we are", "paragraphs": []any{"Three waves are delivered.", "Cutovers stayed inside the window."}},
		map[string]any{"heading": "What is left", "paragraphs": []any{"The regulated waves need a longer rehearsal."}},
	}}
	input, result := compileOne(t, KindProse2Col, body)
	if BindKindLayouts(result, input, cat) != 1 {
		t.Fatalf("not bound: %+v", routeFinding(result))
	}
	s := input.Slides[0]
	if s.LayoutID != "slideLayout3" || s.Pattern != nil || len(s.Content) != 3 {
		t.Fatalf("slide = layout %q pattern %v content %d", s.LayoutID, s.Pattern, len(s.Content))
	}
	c := s.Content[1]
	if c.PlaceholderID != "body" || c.Type != "bullet_groups" || c.BulletGroupsValue == nil || len(c.BulletGroupsValue.Groups) != 1 {
		t.Fatalf("first column = %+v", c)
	}
	g := c.BulletGroupsValue.Groups[0]
	if g.Header != "Where we are" || g.Body != "Three waves are delivered.\nCutovers stayed inside the window." || len(g.Bullets) != 0 {
		t.Fatalf("group = %+v", g)
	}
}
