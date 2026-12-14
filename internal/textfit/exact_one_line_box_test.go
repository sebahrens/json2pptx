package textfit

import "testing"

// TestCalculate_ExactlyOneLineBoxKeepsNativeSize covers go-slide-creator-mbm0x:
// sc037-37 slideLayout2 draws an 18pt body in a 276999 EMU (0.30in) box, one
// line high without its default insets. A line that fits the width is drawn at
// 18pt by PowerPoint; a line that wraps, or a box shorter than one line, is not
// let through by the same rule.
func TestCalculate_ExactlyOneLineBoxKeepsNativeSize(t *testing.T) {
	base := Params{WidthEMU: 2689000, HeightEMU: 276999, FontSizeHPt: 1800, Paragraphs: []string{"Regional"}, PlaceholderInsets: true}
	res, err := Calculate(base)
	if err != nil {
		t.Fatal(err)
	}
	if res.FontScale != 0 || res.Overflow {
		t.Errorf("one line at 18pt in a one-line box: scale=%d overflow=%v, want native size", res.FontScale, res.Overflow)
	}
	wraps := base
	wraps.Paragraphs = []string{"Regional service teams improved punctuality across every line"}
	if res, err = Calculate(wraps); err != nil {
		t.Fatal(err)
	} else if res.FontScale == 0 && !res.Overflow {
		t.Error("a text that wraps to two lines in a one-line box must still shrink or overflow")
	}
	short := base
	short.HeightEMU = 200000
	if res, err = Calculate(short); err != nil {
		t.Fatal(err)
	} else if res.FontScale == 0 && !res.Overflow {
		t.Error("a box shorter than one line must still shrink or overflow")
	}
}
