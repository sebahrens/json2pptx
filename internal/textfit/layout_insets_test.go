package textfit

import "testing"

// TestCalculate_UsesTheInsetsTheLayoutDeclares covers go-slide-creator-29tf7:
// a 14pt line in a 0.24in box fits when the layout declares tIns=bIns=0 (16.8
// of 17.3pt) and does not under the 3.6pt default; wider insets narrow the
// measure, so the same text wraps and no longer fits.
func TestCalculate_UsesTheInsetsTheLayoutDeclares(t *testing.T) {
	base := Params{WidthEMU: 8200000, HeightEMU: 219456, FontSizeHPt: 1400, Paragraphs: []string{"12 May 2027"}, PlaceholderInsets: true}
	res, err := Calculate(base)
	if err != nil {
		t.Fatal(err)
	}
	if res.FontScale != 0 || res.Overflow {
		// The 3.6pt default insets leave 10pt, but the box is a line high and
		// PowerPoint draws the one line at its size (go-slide-creator-mbm0x).
		t.Fatalf("a one-line box holds its own line at the native size: scale=%d overflow=%v", res.FontScale, res.Overflow)
	}
	two := base
	two.Paragraphs = []string{"12 May 2027", "13 May 2027"}
	if res, err = Calculate(two); err != nil {
		t.Fatal(err)
	} else if res.FontScale == 0 && !res.Overflow {
		t.Fatal("two lines in a one-line box must shrink or overflow")
	}
	zero := base
	zero.InsetsEMU = &[4]int64{0, 0, 0, 0}
	if res, err = Calculate(zero); err != nil {
		t.Fatal(err)
	} else if res.FontScale != 0 || res.Overflow {
		t.Errorf("zero insets: scale=%d overflow=%v, want the line to fit unshrunk", res.FontScale, res.Overflow)
	}
	wide := zero
	wide.WidthEMU = 700000
	wide.InsetsEMU = &[4]int64{300000, 0, 300000, 0}
	if res, err = Calculate(wide); err != nil {
		t.Fatal(err)
	} else if res.FontScale == 0 && !res.Overflow {
		t.Error("0.33in of side insets in a 0.77in box leave no room for the line: it must not fit")
	}
}
