package slides

import (
	"slices"
	"testing"
)

// go-slide-creator-woreu: a slot's text takes inline emphasis, and a list
// inside a slot list is the sub-bullets of the item before it.
func TestSlotContentRichText(t *testing.T) {
	c, _, ok := slotContent("body", "**Bold** word and *more*")
	if !ok || *c.TextValue != "<b>Bold</b> word and <i>more</i>" {
		t.Errorf("text slot = %v, %v", c.TextValue, ok)
	}

	nested := []any{"**A** point", []any{"sub one", "sub two"}, "B point"}
	if SlotValueKind(nested) != SlotBullets {
		t.Fatalf("a nested list is not a bullet slot")
	}
	c, field, ok := slotContent("body", nested)
	want := []string{"<b>A</b> point", "  sub one", "  sub two", "B point"}
	if !ok || field != "bullets_value" || !slices.Equal(*c.BulletsValue, want) {
		t.Errorf("bullets slot = %v (%s, %v), want %v", c.BulletsValue, field, ok, want)
	}

	lead := map[string]any{"lead": "**Lead**", "bullets": []any{"a", []any{"a1"}, "b"}}
	c, _, ok = slotContent("body", lead)
	if !ok || c.BodyAndBulletsValue.Body != "<b>Lead</b>" || !slices.Equal(c.BodyAndBulletsValue.Bullets, []string{"a", "  a1", "b"}) {
		t.Errorf("lead+bullets slot = %+v, %v", c.BodyAndBulletsValue, ok)
	}

	if SlotValueKind([]any{"a", []any{map[string]any{"x": 1}}}) != "" {
		t.Errorf("a list holding an object is a bullet slot")
	}
	// A title slot keeps its asterisks: the title box takes the author's text.
	if c, _, _ := slotContent("title", "5 * 3 and **x**"); *c.TextValue != "5 * 3 and **x**" {
		t.Errorf("title slot rewritten: %q", *c.TextValue)
	}
}
