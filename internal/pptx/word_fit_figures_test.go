package pptx

import "testing"

// A short figure of two words that is wider than its shape wraps at the space
// ("9.5 / h"); one that fits, and prose, are not reported.
func TestWrappedFigures(t *testing.T) {
	shape := func(text string, sizeHPt int, cx int64) string {
		tb := insetBody(text, sizeHPt, ShapeTextInsets())
		xml, err := GenerateShape(ShapeOptions{ID: 7, Geometry: GeomRect, Bounds: RectEmu{CX: cx, CY: 914400}, Text: tb})
		if err != nil {
			t.Fatal(err)
		}
		return string(xml)
	}
	if got := WrappedFigures(shape("9.5 h", 3200, 400000), ""); len(got) != 1 || got[0].Text != "9.5 h" {
		t.Errorf("narrow figure: got %+v", got)
	}
	if got := WrappedFigures(shape("9.5 h", 3200, 3000000), ""); len(got) != 0 {
		t.Errorf("figure that fits reported: %+v", got)
	}
	if got := WrappedFigures(shape("a sentence with no figure", 3200, 700000), ""); len(got) != 0 {
		t.Errorf("prose reported: %+v", got)
	}
}
