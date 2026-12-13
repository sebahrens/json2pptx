package textfit

import "testing"

// TestCalculate_OneLineTextIgnoresLeadingAboveTheLineHeight covers
// go-slide-creator-7hskf: gbif-45 "Title 3" caption, a 0.55in box under a 180%
// template leading. A lone 24pt line is no taller than 29pt; the 180% leading
// is air between lines it does not have, so the text keeps its size.
func TestCalculate_OneLineTextIgnoresLeadingAboveTheLineHeight(t *testing.T) {
	p := Params{WidthEMU: 10763999, HeightEMU: 503536, FontSizeHPt: 2400, Paragraphs: []string{"Depot Nord, 2026"}, LineSpacing: 1.8, PlaceholderInsets: true}
	res, err := Calculate(p)
	if err != nil {
		t.Fatal(err)
	}
	if res.FontScale != 0 || res.Overflow {
		t.Fatalf("one line under 180%% leading: %+v, want no shrink", res)
	}
	// The legacy model (titles, pattern budgets) keeps counting the leading.
	p.PlaceholderInsets = false
	res, err = Calculate(p)
	if err != nil {
		t.Fatal(err)
	}
	if res.FontScale == 0 && !res.Overflow {
		t.Fatalf("legacy model must keep counting leading, got %+v", res)
	}
}

// TestCalculate_WrappedTextKeepsItsLeading keeps the other half: two lines
// under 180% leading are separated by it, and that is real height.
func TestCalculate_WrappedTextKeepsItsLeading(t *testing.T) {
	p := Params{WidthEMU: 2400000, HeightEMU: 800000, FontSizeHPt: 2000, Paragraphs: []string{"A caption that wraps in two"}, LineSpacing: 1.2, PlaceholderInsets: true}
	res, err := Calculate(p)
	if err != nil {
		t.Fatal(err)
	}
	if res.FontScale != 0 || res.Overflow {
		t.Fatalf("two lines at 120%% should fit this box at 100%%: %+v", res)
	}
	p.LineSpacing = 1.8
	res, err = Calculate(p)
	if err != nil {
		t.Fatal(err)
	}
	if res.FontScale == 0 && !res.Overflow {
		t.Fatalf("two lines under 180%% leading must cost height, got %+v", res)
	}
}
