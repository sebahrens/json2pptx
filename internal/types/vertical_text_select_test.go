package types

import "testing"

// TestVerticalTextLayoutIsNeverAutoSelectable pins go-slide-creator-km48k: a
// layout that rotates its text is reached only by naming it.
func TestVerticalTextLayoutIsNeverAutoSelectable(t *testing.T) {
	for name, l := range map[string]LayoutMetadata{
		"bodyPr":    {VerticalText: true},
		"vertTx":    {SlideLayoutType: "vertTx"},
		"vertTitle": {SlideLayoutType: "vertTitleAndTx"},
	} {
		if l.AutoSelectable() {
			t.Errorf("%s: vertical-text layout is auto-selectable", name)
		}
	}
	if l := (LayoutMetadata{SlideLayoutType: "obj"}); !l.AutoSelectable() {
		t.Error("an ordinary layout must stay auto-selectable")
	}
}
