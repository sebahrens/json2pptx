package slides

import (
	"testing"
)

// A quote bound to a template's quote layout with one text box keeps the pull
// quote's treatment (go-slide-creator-f3kp9).
func TestBoundQuoteKeepsPullQuoteTreatment(t *testing.T) {
	l := KindLayout{
		LayoutID: "quote", Implicit: true,
		Slots: map[string]int{"title": 0, "quote": 0},
		Boxes: map[string]SlotBox{"quote": {WidthEMU: 9052560, HeightEMU: 3108960, Font: "Arial", Pt: 28}},
	}
	body := map[string]any{"quote": "We halved cycle time.", "attribution": "J. Lin", "role": "COO"}
	out := BindOnLayout("quote", Input{Title: "Cycle time halved", Body: body}, KindLayouts{"quote": {l}}, "")
	if out.Slide == nil {
		t.Fatalf("not bound: %+v", out)
	}
	item := out.Slide.Content[1]
	if want := "\u201cWe halved cycle time.\u201d\n\u2014 J. Lin, COO"; item.TextValue == nil || *item.TextValue != want {
		t.Fatalf("text = %v, want %q", item.TextValue, want)
	}
	if !item.PullQuote || item.FontSize == nil || *item.FontSize != 36 {
		t.Errorf("pull_quote=%v size=%v, want true, 36", item.PullQuote, item.FontSize)
	}
}

func TestTypographicQuotesKeepsAuthoredMarks(t *testing.T) {
	for _, in := range []string{"\u201cx\u201d", "\"x\"", "\u00abx\u00bb"} {
		if got := typographicQuotes(in); got != in {
			t.Errorf("typographicQuotes(%q) = %q", in, got)
		}
	}
}
