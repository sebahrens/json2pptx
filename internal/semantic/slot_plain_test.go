package semantic

import "testing"

// A slot list takes plain: true in its object forms (go-slide-creator-woreu);
// the bare list stays as it was.
func TestSlotListPlainSwitch(t *testing.T) {
	input, _ := compileOne(t, KindLayoutPage, map[string]any{"layout": "L", "title": "T", "slots": map[string]any{
		"body":   map[string]any{"bullets": []any{"a", "b"}, "plain": true},
		"body_2": map[string]any{"lead": "L", "bullets": []any{"c", "d"}, "plain": true},
		"body_3": []any{"e", "f"},
	}})
	got := map[string]bool{}
	for _, c := range input.Slides[0].Content {
		switch {
		case c.BulletsValue != nil:
			got[c.PlaceholderID] = c.PlainList
		case c.BodyAndBulletsValue != nil:
			got[c.PlaceholderID] = c.BodyAndBulletsValue.Plain
		}
	}
	want := map[string]bool{"body": true, "body_2": true, "body_3": false}
	for id, w := range want {
		if g, ok := got[id]; !ok || g != w {
			t.Errorf("slot %s plain = %v (present %v), want %v", id, g, ok, w)
		}
	}
}
