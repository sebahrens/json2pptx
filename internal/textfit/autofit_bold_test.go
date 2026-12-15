package textfit

import "testing"

// A bold paragraph is measured in the bold face: the regular face holds a line
// the bold one wraps, and a box measured as full-but-fitting was refitted alone
// by the renderer, so peer cards differed in size (go-slide-creator-lbr7u).
func TestAutofitFitsMeasuresBoldWider(t *testing.T) {
	const text = "Approve the four-release plan and the go/no-go gates"
	opts := AutofitOptions{FontName: "Liberation Sans", LineSpacing: 1.2}
	avail := 2 * 24 * 1.2 // two lines at 24pt
	found := false
	for w := int64(2_000_000); w < 7_000_000; w += 10_000 {
		regular := AutofitFits([]AutofitParagraph{{Text: text, FontPt: 24}}, w, avail, opts)
		bold := AutofitFits([]AutofitParagraph{{Text: text, FontPt: 24, Bold: true}}, w, avail, opts)
		if bold && !regular {
			t.Fatalf("width %d: bold fits but regular does not", w)
		}
		if regular && !bold {
			found = true
		}
	}
	if !found {
		t.Error("no width where regular text fits two lines and bold does not: bold is not measured wider")
	}
}
