package slides

import (
	"slices"
	"testing"
)

func TestSlotValueKind(t *testing.T) {
	cases := []struct {
		v    any
		want string
	}{
		{"text", SlotText},
		{[]any{"a", "b"}, SlotBullets},
		{map[string]any{"path": "a.png", "alt": "a"}, SlotImage},
		{map[string]any{"url": "https://x/y.png", "alt": "a"}, SlotImage},
		{map[string]any{"type": "bar", "data": map[string]any{}}, SlotChart},
		{map[string]any{"headers": []any{"a"}, "rows": []any{}}, SlotTable},
		{3.0, SlotText},
		{true, ""},
		{map[string]any{"colour": "red"}, ""},
	}
	for _, tc := range cases {
		if got := SlotValueKind(tc.v); got != tc.want {
			t.Errorf("SlotValueKind(%v) = %q, want %q", tc.v, got, tc.want)
		}
	}
}

func TestSlotNamesOrderTitleSubtitleBodyThenByNumber(t *testing.T) {
	slots := map[string]any{"body_3": "c", "image": "i", "body_2": "b", "body": "a", "subtitle": "s", "title": "t"}
	got := SlotNames(slots)
	want := []string{"title", "subtitle", "body", "body_2", "body_3", "image"}
	if !slices.Equal(got, want) {
		t.Errorf("SlotNames = %v, want %v", got, want)
	}
}
