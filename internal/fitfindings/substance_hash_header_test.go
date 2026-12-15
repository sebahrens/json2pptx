package fitfindings

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/patterns"
)

// A "#" column header numbers the rows; it is not a masked number
// (go-slide-creator-x3w0c). Masked figures stay exemplar copy.
func TestIsPlaceholderCopyAllowsHashHeader(t *testing.T) {
	if isPlaceholderCopy("#") {
		t.Error("a lone # header flagged as exemplar copy")
	}
	for _, masked := range []string{"XX%", "$X.XM", "##"} {
		if !isPlaceholderCopy(masked) {
			t.Errorf("%q should still be exemplar copy", masked)
		}
	}
}

// allow_placeholder_text turns the refusal of sample copy into a review
// finding for a template's sample deck (go-slide-creator-en10b).
func TestWeakContentAllowedByDeckFlag(t *testing.T) {
	lorem := "Lorem ipsum dolor sit amet"
	input := &deckinput.PresentationInput{Slides: []deckinput.SlideInput{{
		Content: []deckinput.ContentInput{{PlaceholderID: "title", Type: "text", TextValue: &lorem}},
	}}}
	got := collectPlaceholderContentFindings(input)
	if len(got) != 1 || got[0].Action != "refuse" {
		t.Fatalf("lorem ipsum should be refused by default, got %+v", got)
	}
	input.AllowPlaceholderText = true
	if findings := CollectSubstanceFindings(input); len(findings) == 0 || findings[0].Code != patterns.ErrCodeWeakContent || findings[0].Action != "review" {
		t.Fatalf("with allow_placeholder_text the finding stays but only for review, got %+v", findings)
	}
}
