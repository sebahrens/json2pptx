package textfit

import "testing"

// TestCalculate_ShortTextKeepsItsSizeInAOneLineBox covers
// go-slide-creator-7hskf: a 16pt kicker in a 0.49in box (purdue-56) holds one
// line at the OOXML default 0.05in top/bottom insets, and the master's
// space-before does not move the first paragraph, so the text is not shrunk.
func TestCalculate_ShortTextKeepsItsSizeInAOneLineBox(t *testing.T) {
	for _, spaceBefore := range []float64{0, 4, 10} {
		res, err := Calculate(Params{WidthEMU: 7763458, HeightEMU: 449263, FontSizeHPt: 1600, Paragraphs: []string{"FY2026"}, ExtraSpacingPt: spaceBefore, PlaceholderInsets: true})
		if err != nil {
			t.Fatal(err)
		}
		if res.FontScale != 0 || res.Overflow {
			t.Errorf("space-before %.0fpt: scale=%d overflow=%v, want no shrink", spaceBefore, res.FontScale, res.Overflow)
		}
	}
}

// TestCalculate_SpaceBeforeStillCountsBetweenParagraphs keeps the other half
// of the model: the second paragraph's space-before is real height.
func TestCalculate_SpaceBeforeStillCountsBetweenParagraphs(t *testing.T) {
	// 2 lines of 20pt = 48pt + 3.6*2 insets; fits at 100% with no spacing,
	// not with a 30pt gap before the second paragraph.
	p := Params{WidthEMU: 4000000, HeightEMU: 800000, FontSizeHPt: 2000, Paragraphs: []string{"One", "Two"}, PlaceholderInsets: true}
	res, err := Calculate(p)
	if err != nil {
		t.Fatal(err)
	}
	if res.FontScale != 0 {
		t.Fatalf("no spacing: scale=%d, want no shrink", res.FontScale)
	}
	p.ExtraSpacingPt = 30
	res, err = Calculate(p)
	if err != nil {
		t.Fatal(err)
	}
	if res.FontScale == 0 && !res.Overflow {
		t.Fatal("a 30pt space before the second paragraph must still cost height")
	}
}

// TestCalculate_BoxShorterThanItsInsetsOverflows covers go-slide-creator-wf9da:
// a 4pt-tall placeholder (showeet-dashboards-37 slides 25, 27) holds no line,
// so the fit says so instead of returning an empty result the renderer then
// shrinks to about 2pt.
func TestCalculate_BoxShorterThanItsInsetsOverflows(t *testing.T) {
	p := Params{WidthEMU: 5358384, HeightEMU: 53655, FontSizeHPt: 1800, Paragraphs: []string{"Old Oak is close to full"}}
	res, err := Calculate(p)
	if err != nil {
		t.Fatal(err)
	}
	if res.Overflow {
		t.Fatal("the legacy model keeps its empty result")
	}
	p.PlaceholderInsets = true
	res, err = Calculate(p)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Overflow || res.FontScale == 0 {
		t.Fatalf("a 4pt box must report overflow at the minimum scale, got %+v", res)
	}
}
